package config

import (
	"fmt"
	"strings"

	lua "github.com/yuin/gopher-lua"
	"github.com/yuin/gopher-lua/ast"
	"github.com/yuin/gopher-lua/parse"
)

// ParseLuaFile reads a hyprland.lua file and turns it into a LuaConfig.
//
// Only simple, direct top-level calls to recognized hl.* functions are
// modeled structurally (and therefore editable field-by-field in the UI).
// Anything else - comments, local variable declarations, loops, and other
// control flow - is preserved verbatim in RawLua and re-emitted unchanged on
// Save. If the file can't be executed at all (e.g. it uses Lua features
// this sandbox doesn't support), the whole file is kept as an editable raw
// blob instead of failing to load.
func ParseLuaFile(path string) (*LuaConfig, error) {
	src, err := readFile(path)
	if err != nil {
		return nil, err
	}

	cfg := NewLua()
	cfg.Path = path

	structural, astErr := classifyLuaTopLevel(src)
	if astErr != nil {
		cfg.ParseFallback = true
		cfg.ParseError = astErr.Error()
		cfg.RawLua = src
		return cfg, nil
	}

	cap := &capture{structural: structural}
	L := lua.NewState()
	defer L.Close()
	lua.OpenBase(L)
	lua.OpenString(L)
	lua.OpenTable(L)
	lua.OpenMath(L)
	buildEnv(L, cap)

	if err := L.DoString(src); err != nil {
		cfg.ParseFallback = true
		cfg.ParseError = err.Error()
		cfg.RawLua = src
		return cfg, nil
	}

	cfg.RawLua = extractRawLua(src, structural)
	populateFromEntries(cfg, cap.entries)
	return cfg, nil
}

// classifyLuaTopLevel parses (but does not execute) the source to find the
// line ranges of top-level statements that are a direct call to a
// recognized hl.* function, optionally captured into a single local
// variable (e.g. `local h = hl.bind(...)`).
//
// gopher-lua's grammar only records the *start* line of plain call/local
// assignment statements (LastLine() is left at zero), so the end of each
// statement is found by balancing brackets in the raw source instead of
// trusting AST end-position info.
func classifyLuaTopLevel(src string) ([]lineRange, error) {
	stmts, err := parse.Parse(strings.NewReader(src), "hyprland.lua")
	if err != nil {
		return nil, fmt.Errorf("could not parse Lua: %w", err)
	}
	lines := strings.Split(src, "\n")

	var ranges []lineRange
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *ast.FuncCallStmt:
			if isRecognizedHLCall(s.Expr) {
				ranges = append(ranges, lineRange{s.Line(), findStatementEnd(lines, s.Line())})
			}
		case *ast.LocalAssignStmt:
			if len(s.Names) == 1 && len(s.Exprs) == 1 && isRecognizedHLCall(s.Exprs[0]) {
				ranges = append(ranges, lineRange{s.Line(), findStatementEnd(lines, s.Line())})
			}
		}
	}
	return ranges, nil
}

// findStatementEnd scans forward from a statement's start line, tracking
// bracket depth (while skipping over string contents and line comments),
// and returns the line on which the outermost call's closing bracket
// balances back out to zero.
func findStatementEnd(lines []string, startLine int) int {
	depth := 0
	started := false
	var inString byte
	for ln := startLine; ln <= len(lines); ln++ {
		text := lines[ln-1]
		for i := 0; i < len(text); i++ {
			c := text[i]
			if inString != 0 {
				if c == '\\' {
					i++
					continue
				}
				if c == inString {
					inString = 0
				}
				continue
			}
			if c == '-' && i+1 < len(text) && text[i+1] == '-' {
				break
			}
			if c == '"' || c == '\'' {
				inString = c
				continue
			}
			switch c {
			case '(', '{', '[':
				depth++
				started = true
			case ')', '}', ']':
				depth--
			}
		}
		if started && depth <= 0 {
			return ln
		}
	}
	return len(lines)
}

func isRecognizedHLCall(e ast.Expr) bool {
	fc, ok := e.(*ast.FuncCallExpr)
	if !ok || fc.Method != "" || fc.Receiver != nil {
		return false
	}
	ag, ok := fc.Func.(*ast.AttrGetExpr)
	if !ok {
		return false
	}
	obj, ok := ag.Object.(*ast.IdentExpr)
	if !ok || obj.Value != "hl" {
		return false
	}
	key, ok := ag.Key.(*ast.StringExpr)
	if !ok {
		return false
	}
	return luaRecognizedKinds[key.Value]
}

// extractRawLua returns the source text with every recognized top-level
// call's lines removed, leaving comments, local variable declarations,
// loops and everything else the parser doesn't structurally model.
func extractRawLua(src string, ranges []lineRange) string {
	lines := strings.Split(src, "\n")
	cut := make([]bool, len(lines)+2)
	for _, r := range ranges {
		for l := r.start; l <= r.end && l >= 1 && l <= len(lines); l++ {
			cut[l] = true
		}
	}
	var b strings.Builder
	for i, line := range lines {
		if cut[i+1] {
			continue
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n") + "\n"
}

func populateFromEntries(cfg *LuaConfig, entries []*luaEntry) {
	for _, e := range entries {
		switch e.Kind {
		case "config":
			if len(e.Args) > 0 {
				mergeTableInto(&cfg.ConfigBlock, e.Args[0])
			}
		case "monitor":
			if len(e.Args) > 0 {
				cfg.Monitors = append(cfg.Monitors, e.Args[0])
			}
		case "env":
			name, value := "", ""
			if len(e.Args) > 0 {
				name = e.Args[0].S
			}
			if len(e.Args) > 1 {
				value = e.Args[1].S
			}
			cfg.EnvVars = append(cfg.EnvVars, LuaEnvEntry{Name: name, Value: value})
		case "permission":
			p := LuaPermission{}
			if len(e.Args) > 0 {
				p.Pattern = e.Args[0].S
			}
			if len(e.Args) > 1 {
				p.Perm = e.Args[1].S
			}
			if len(e.Args) > 2 {
				p.Action = e.Args[2].S
			}
			cfg.Permissions = append(cfg.Permissions, p)
		case "gesture":
			if len(e.Args) > 0 {
				cfg.Gestures = append(cfg.Gestures, e.Args[0])
			}
		case "device":
			if len(e.Args) > 0 {
				cfg.Devices = append(cfg.Devices, e.Args[0])
			}
		case "curve":
			if len(e.Args) > 1 {
				cfg.Curves = append(cfg.Curves, namedCurveValue(e.Args[0].S, e.Args[1]))
			}
		case "animation":
			if len(e.Args) > 0 {
				cfg.Animations = append(cfg.Animations, e.Args[0])
			}
		case "workspace_rule":
			if len(e.Args) > 0 {
				cfg.WorkspaceRules = append(cfg.WorkspaceRules, e.Args[0])
			}
		case "bind":
			b := LuaBindEntry{Enabled: e.Enabled}
			if len(e.Args) > 0 {
				b.KeyCombo = e.Args[0].S
			}
			if e.Dispatcher != nil {
				b.Dispatcher = e.Dispatcher.Path
				b.DispatcherArgs = e.Dispatcher.Args
			}
			b.Opts = e.Opts
			cfg.Binds = append(cfg.Binds, b)
		case "window_rule":
			if len(e.Args) > 0 {
				cfg.WindowRules = append(cfg.WindowRules, LuaRuleEntry{Table: e.Args[0], Enabled: e.Enabled})
			}
		case "layer_rule":
			if len(e.Args) > 0 {
				cfg.LayerRules = append(cfg.LayerRules, LuaRuleEntry{Table: e.Args[0], Enabled: e.Enabled})
			}
		}
	}
}

// mergeTableInto folds src's top-level keys into dst, preserving first-seen
// key order across multiple hl.config({...}) calls.
func mergeTableInto(dst *LuaValue, src LuaValue) {
	if src.Kind != LTable {
		return
	}
	for _, k := range src.Keys {
		dst.Set(k, *src.Map[k])
	}
}

// namedCurveValue folds a curve's name into its table so it can be
// flattened/rendered the same way as everything else (name = "...", ...).
func namedCurveValue(name string, table LuaValue) LuaValue {
	out := newTableValue()
	out.Set("name", LuaValue{Kind: LString, S: name})
	if table.Kind == LTable {
		for _, k := range table.Keys {
			out.Set(k, *table.Map[k])
		}
	}
	return out
}
