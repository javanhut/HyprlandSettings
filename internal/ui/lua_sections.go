package ui

import (
	"fmt"
	"strings"

	"hyprland-settings/internal/config"
)

// luaSections builds the editable section list for the hyprland.lua
// format. Structural sections (config block, monitors, binds, ...) are
// generated from what the parser understood; a final "Advanced Lua"
// section holds everything else verbatim (comments, local variables,
// loops) since that isn't something the parser can model field-by-field.
func luaSections(cfg *config.LuaConfig) []section {
	if cfg.ParseFallback {
		return []section{
			{
				title:       "Raw Lua",
				description: fmt.Sprintf("Could not parse this file structurally (%s). Editing raw Lua text; Save writes it back unchanged.", cfg.ParseError),
				load:        func() string { return cfg.RawLua },
				apply:       func(t string) error { cfg.RawLua = t; return nil },
			},
		}
	}

	return []section{
		{
			title:       "Look & Feel (hl.config)",
			description: "Every hl.config({...}) call merged into dotted path = value lines, e.g. general.gaps_in, decoration.shadow.enabled.",
			load:        func() string { return strings.Join(config.FlattenDotted(cfg.ConfigBlock), "\n") },
			apply: func(t string) error {
				v, err := config.UnflattenDotted(strings.Split(t, "\n"))
				if err != nil {
					return err
				}
				cfg.ConfigBlock = v
				return nil
			},
		},
		{
			title:       "Monitors",
			description: "One hl.monitor({...}) per line, fields as key = value.",
			load:        func() string { return joinFields(cfg.Monitors) },
			apply:       func(t string) error { return setFields(t, &cfg.Monitors) },
		},
		{
			title:       "Environment",
			description: "NAME,VALUE lines (hl.env).",
			load:        func() string { return loadLuaEnv(cfg.EnvVars) },
			apply:       func(t string) error { return applyLuaEnv(t, &cfg.EnvVars) },
		},
		{
			title:       "Permissions",
			description: "pattern, perm, action lines (hl.permission).",
			load:        func() string { return loadPermissions(cfg.Permissions) },
			apply:       func(t string) error { return applyPermissions(t, &cfg.Permissions) },
		},
		{
			title:       "Gestures",
			description: "One hl.gesture({...}) per line.",
			load:        func() string { return joinFields(cfg.Gestures) },
			apply:       func(t string) error { return setFields(t, &cfg.Gestures) },
		},
		{
			title:       "Devices",
			description: "One hl.device({...}) per line.",
			load:        func() string { return joinFields(cfg.Devices) },
			apply:       func(t string) error { return setFields(t, &cfg.Devices) },
		},
		{
			title:       "Curves",
			description: "One hl.curve(name, {...}) per line; name is the 'name' field.",
			load:        func() string { return joinFields(cfg.Curves) },
			apply:       func(t string) error { return setFields(t, &cfg.Curves) },
		},
		{
			title:       "Animations",
			description: "One hl.animation({...}) per line.",
			load:        func() string { return joinFields(cfg.Animations) },
			apply:       func(t string) error { return setFields(t, &cfg.Animations) },
		},
		{
			title:       "Workspace Rules",
			description: "One hl.workspace_rule({...}) per line.",
			load:        func() string { return joinFields(cfg.WorkspaceRules) },
			apply:       func(t string) error { return setFields(t, &cfg.WorkspaceRules) },
		},
		{
			title:       "Keybindings",
			description: `KEYCOMBO -> dispatcher.path(args) {opts}, e.g. "SUPER + Q" -> exec_cmd("kitty"). Append "-- disabled" to disable a bind.`,
			load:        func() string { return loadLuaBinds(cfg.Binds) },
			apply:       func(t string) error { return applyLuaBinds(t, &cfg.Binds) },
		},
		{
			title:       "Window Rules",
			description: `One hl.window_rule({...}) per line, including its "name" and "match" fields. Append "-- disabled" to disable a rule.`,
			load:        func() string { return loadRules(cfg.WindowRules) },
			apply:       func(t string) error { return applyRules(t, &cfg.WindowRules) },
		},
		{
			title:       "Layer Rules",
			description: `One hl.layer_rule({...}) per line. Append "-- disabled" to disable a rule.`,
			load:        func() string { return loadRules(cfg.LayerRules) },
			apply:       func(t string) error { return applyRules(t, &cfg.LayerRules) },
		},
		{
			title:       "Advanced Lua",
			description: "Everything not shown above: comments, local variables, loops, requires, etc. Preserved and re-emitted verbatim on Save.",
			load:        func() string { return cfg.RawLua },
			apply:       func(t string) error { cfg.RawLua = t; return nil },
		},
	}
}

func joinFields(items []config.LuaValue) string {
	lines := make([]string, len(items))
	for i, v := range items {
		lines[i] = v.RenderFields()
	}
	return strings.Join(lines, "\n")
}

func setFields(text string, out *[]config.LuaValue) error {
	var vals []config.LuaValue
	for i, line := range parseLines(text, true) {
		v, err := config.EvalLuaFields(line)
		if err != nil {
			return fmt.Errorf("line %d: %w", i+1, err)
		}
		vals = append(vals, v)
	}
	*out = vals
	return nil
}

func loadLuaEnv(items []config.LuaEnvEntry) string {
	lines := make([]string, len(items))
	for i, e := range items {
		lines[i] = e.Name + "," + e.Value
	}
	return strings.Join(lines, "\n")
}

func applyLuaEnv(text string, out *[]config.LuaEnvEntry) error {
	var envs []config.LuaEnvEntry
	for i, raw := range parseLines(text, true) {
		parts := strings.SplitN(raw, ",", 2)
		name := strings.TrimSpace(parts[0])
		if name == "" {
			return fmt.Errorf("line %d: env variable name is required", i+1)
		}
		value := ""
		if len(parts) == 2 {
			value = strings.TrimSpace(parts[1])
		}
		envs = append(envs, config.LuaEnvEntry{Name: name, Value: value})
	}
	*out = envs
	return nil
}

func loadPermissions(items []config.LuaPermission) string {
	lines := make([]string, len(items))
	for i, p := range items {
		lines[i] = p.Pattern + ", " + p.Perm + ", " + p.Action
	}
	return strings.Join(lines, "\n")
}

func applyPermissions(text string, out *[]config.LuaPermission) error {
	var perms []config.LuaPermission
	for i, raw := range parseLines(text, true) {
		parts := splitCSV(raw)
		if len(parts) != 3 {
			return fmt.Errorf("line %d: expected pattern, perm, action", i+1)
		}
		perms = append(perms, config.LuaPermission{Pattern: parts[0], Perm: parts[1], Action: parts[2]})
	}
	*out = perms
	return nil
}

func loadLuaBinds(items []config.LuaBindEntry) string {
	lines := make([]string, len(items))
	for i, b := range items {
		rhs := config.RenderBindRHS(b.Dispatcher, b.DispatcherArgs, b.Opts)
		line := config.QuoteLuaString(b.KeyCombo) + " -> " + rhs
		if !b.Enabled {
			line += "  -- disabled"
		}
		lines[i] = line
	}
	return strings.Join(lines, "\n")
}

func applyLuaBinds(text string, out *[]config.LuaBindEntry) error {
	var binds []config.LuaBindEntry
	for i, raw := range parseLines(text, false) {
		line, enabled := stripDisabledMarker(raw)
		left, right, ok := strings.Cut(line, "->")
		if !ok {
			return fmt.Errorf("line %d: expected KEYCOMBO -> dispatcher.path(args)", i+1)
		}
		keyVal, err := config.EvalLuaExpr(strings.TrimSpace(left))
		if err != nil {
			return fmt.Errorf("line %d: %w", i+1, err)
		}
		path, args, opts, err := config.ParseBindRHS(strings.TrimSpace(right))
		if err != nil {
			return fmt.Errorf("line %d: %w", i+1, err)
		}
		binds = append(binds, config.LuaBindEntry{
			KeyCombo: keyVal.S, Dispatcher: path, DispatcherArgs: args, Opts: opts, Enabled: enabled,
		})
	}
	*out = binds
	return nil
}

func loadRules(items []config.LuaRuleEntry) string {
	lines := make([]string, len(items))
	for i, r := range items {
		line := "{ " + r.Table.RenderFields() + " }"
		if !r.Enabled {
			line += "  -- disabled"
		}
		lines[i] = line
	}
	return strings.Join(lines, "\n")
}

func applyRules(text string, out *[]config.LuaRuleEntry) error {
	var rules []config.LuaRuleEntry
	for i, raw := range parseLines(text, false) {
		line, enabled := stripDisabledMarker(raw)
		v, err := config.EvalLuaExpr(line)
		if err != nil {
			return fmt.Errorf("line %d: %w", i+1, err)
		}
		rules = append(rules, config.LuaRuleEntry{Table: v, Enabled: enabled})
	}
	*out = rules
	return nil
}

func stripDisabledMarker(line string) (rest string, enabled bool) {
	trimmed := strings.TrimSpace(line)
	if cut, ok := strings.CutSuffix(trimmed, "-- disabled"); ok {
		return strings.TrimSpace(cut), false
	}
	return trimmed, true
}
