package config

import (
	"fmt"
	"strings"

	lua "github.com/yuin/gopher-lua"
)

// This file is the exported surface the ui package uses to build editable
// text for Lua-format sections without needing to know about gopher-lua or
// the internal capture machinery.

// Render turns a LuaValue back into Lua source text.
func (v LuaValue) Render() string { return v.render() }

// RenderFields renders a table's "key = value, key2 = value2" body without
// surrounding braces - used for the one-line-per-entry sections in the UI.
func (v LuaValue) RenderFields() string { return v.renderFields() }

// EvalLuaExpr parses a single Lua expression (e.g. a table literal, string,
// or number) into a LuaValue.
func EvalLuaExpr(expr string) (LuaValue, error) { return evalLuaExpr(expr) }

// EvalLuaFields parses "key = value, key2 = value2" text (as edited by the
// user, without braces) into a table LuaValue.
func EvalLuaFields(text string) (LuaValue, error) { return evalLuaFields(text) }

// FlattenDotted renders a table LuaValue as "a.b.c = <literal>" lines.
func FlattenDotted(v LuaValue) []string {
	var out []string
	flattenDotted("", v, &out)
	return out
}

// UnflattenDotted parses "a.b.c = <literal>" lines back into a nested table
// LuaValue.
func UnflattenDotted(lines []string) (LuaValue, error) { return unflattenDotted(lines) }

// QuoteLuaString renders a Go string as a quoted Lua string literal.
func QuoteLuaString(s string) string { return quoteLua(s) }

// ParseBindRHS parses the dispatcher-and-options half of an edited
// keybinding line, e.g. `exec_cmd("kitty")` or
// `window.drag() {mouse = true}`, using the same hl.dsp.<path>(...) call
// semantics the parser understands.
func ParseBindRHS(text string) (dispatcherPath string, args []LuaValue, opts LuaValue, err error) {
	text = strings.TrimSpace(text)
	callText, optsText, err := splitDispatcherCall(text)
	if err != nil {
		return "", nil, LuaValue{}, err
	}

	L := lua.NewState()
	defer L.Close()
	lua.OpenBase(L)
	lua.OpenString(L)
	lua.OpenTable(L)
	lua.OpenMath(L)

	dspMT := L.NewTypeMetatable("dspProxyEval")
	installDspMetatable(L, dspMT)
	L.SetGlobal("dsp", newDspProxy(L, dspMT, nil))

	fn, err := L.LoadString("return (dsp." + callText + ")")
	if err != nil {
		return "", nil, LuaValue{}, fmt.Errorf("invalid dispatcher expression: %w", err)
	}
	L.Push(fn)
	if err := L.PCall(0, 1, nil); err != nil {
		return "", nil, LuaValue{}, fmt.Errorf("invalid dispatcher expression: %w", err)
	}
	ret := L.Get(-1)
	ud, ok := ret.(*lua.LUserData)
	if !ok {
		return "", nil, LuaValue{}, fmt.Errorf("expected a dispatcher call like exec_cmd(\"...\")")
	}
	spec, ok := ud.Value.(*dispatcherSpec)
	if !ok {
		return "", nil, LuaValue{}, fmt.Errorf("expected a dispatcher call like exec_cmd(\"...\")")
	}

	opts = LuaValue{Kind: LNil}
	if optsText != "" {
		opts, err = evalLuaFields(strings.TrimSuffix(strings.TrimPrefix(optsText, "{"), "}"))
		if err != nil {
			return "", nil, LuaValue{}, fmt.Errorf("invalid opts: %w", err)
		}
	}
	return spec.Path, spec.Args, opts, nil
}

// RenderBindRHS is the inverse of ParseBindRHS.
func RenderBindRHS(dispatcherPath string, args []LuaValue, opts LuaValue) string {
	parts := make([]string, len(args))
	for i, a := range args {
		parts[i] = a.render()
	}
	out := dispatcherPath + "(" + strings.Join(parts, ", ") + ")"
	if opts.Kind == LTable {
		out += " {" + opts.renderFields() + "}"
	}
	return out
}

// splitDispatcherCall splits "path(args) {opts}" into the call part and the
// trailing opts part (if any), respecting string literals and nested
// parens/braces.
func splitDispatcherCall(text string) (callText, optsText string, err error) {
	depth := 0
	var inStr byte
	for i := 0; i < len(text); i++ {
		c := text[i]
		if inStr != 0 {
			if c == '\\' {
				i++
				continue
			}
			if c == inStr {
				inStr = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			inStr = c
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return text[:i+1], strings.TrimSpace(text[i+1:]), nil
			}
		}
	}
	return "", "", fmt.Errorf("expected a dispatcher call like exec_cmd(\"...\")")
}
