package config

import (
	"fmt"
	"strings"
)

// Serialize converts the LuaConfig back into hyprland.lua source text.
//
// Each structural section is regenerated fresh in a fixed, canonical layout
// (the same approach the classic .conf Serialize() already takes) rather
// than trying to preserve the original file's exact formatting/comments.
// The one exception is RawLua, which is emitted verbatim so hand-written
// Lua (local variables, loops, comments, etc.) survives a save unchanged.
func (c *LuaConfig) Serialize() string {
	if c.ParseFallback {
		return c.RawLua
	}

	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	line := func(s string) { b.WriteString(s + "\n") }
	blank := func() { b.WriteString("\n") }

	line("-- Hyprland Lua config - managed by Hyprland Settings")
	blank()

	if len(c.Monitors) > 0 {
		line("---- MONITORS ----")
		for _, m := range c.Monitors {
			w("hl.monitor({ %s })", m.renderFields())
		}
		blank()
	}

	if len(c.EnvVars) > 0 {
		line("---- ENVIRONMENT ----")
		for _, e := range c.EnvVars {
			w("hl.env(%s, %s)", quoteLua(e.Name), quoteLua(e.Value))
		}
		blank()
	}

	if len(c.Permissions) > 0 {
		line("---- PERMISSIONS ----")
		for _, p := range c.Permissions {
			w("hl.permission(%s, %s, %s)", quoteLua(p.Pattern), quoteLua(p.Perm), quoteLua(p.Action))
		}
		blank()
	}

	if c.ConfigBlock.Kind == LTable && len(c.ConfigBlock.Keys) > 0 {
		line("---- LOOK AND FEEL / CONFIG ----")
		w("hl.config({ %s })", c.ConfigBlock.renderFields())
		blank()
	}

	if len(c.Curves) > 0 {
		line("---- CURVES ----")
		for _, curve := range c.Curves {
			name := ""
			if n, ok := curve.Get("name"); ok {
				name = n.S
			}
			rest := newTableValue()
			for _, k := range curve.Keys {
				if k == "name" {
					continue
				}
				rest.Set(k, *curve.Map[k])
			}
			w("hl.curve(%s, { %s })", quoteLua(name), rest.renderFields())
		}
		blank()
	}

	if len(c.Animations) > 0 {
		line("---- ANIMATIONS ----")
		for _, a := range c.Animations {
			w("hl.animation({ %s })", a.renderFields())
		}
		blank()
	}

	if len(c.Gestures) > 0 {
		line("---- GESTURES ----")
		for _, g := range c.Gestures {
			w("hl.gesture({ %s })", g.renderFields())
		}
		blank()
	}

	if len(c.Devices) > 0 {
		line("---- DEVICES ----")
		for _, d := range c.Devices {
			w("hl.device({ %s })", d.renderFields())
		}
		blank()
	}

	if len(c.WorkspaceRules) > 0 {
		line("---- WORKSPACE RULES ----")
		for _, wr := range c.WorkspaceRules {
			w("hl.workspace_rule({ %s })", wr.renderFields())
		}
		blank()
	}

	if len(c.Binds) > 0 {
		line("---- KEYBINDINGS ----")
		for _, bnd := range c.Binds {
			b.WriteString(renderBindCall(bnd))
			b.WriteString("\n")
		}
		blank()
	}

	if len(c.WindowRules) > 0 {
		line("---- WINDOW RULES ----")
		for _, r := range c.WindowRules {
			b.WriteString(renderRuleCall("window_rule", r))
			b.WriteString("\n")
		}
		blank()
	}

	if len(c.LayerRules) > 0 {
		line("---- LAYER RULES ----")
		for _, r := range c.LayerRules {
			b.WriteString(renderRuleCall("layer_rule", r))
			b.WriteString("\n")
		}
		blank()
	}

	if strings.TrimSpace(c.RawLua) != "" {
		line("---- ADVANCED / CUSTOM LUA ----")
		line("-- Preserved verbatim from the original file: comments, local")
		line("-- variables, loops, and anything else not shown in the tabs above.")
		b.WriteString(c.RawLua)
		if !strings.HasSuffix(c.RawLua, "\n") {
			blank()
		}
	}

	return b.String()
}

func renderBindCall(b LuaBindEntry) string {
	dispatcher := "hl.dsp.exec_cmd(\"\")"
	if b.Dispatcher != "" {
		parts := make([]string, len(b.DispatcherArgs))
		for i, a := range b.DispatcherArgs {
			parts[i] = a.render()
		}
		dispatcher = "hl.dsp." + b.Dispatcher + "(" + strings.Join(parts, ", ") + ")"
	}
	call := fmt.Sprintf("hl.bind(%s, %s", quoteLua(b.KeyCombo), dispatcher)
	if b.Opts.Kind == LTable {
		call += ", { " + b.Opts.renderFields() + " }"
	}
	call += ")"
	if !b.Enabled {
		return "local __hb = " + call + "\n__hb:set_enabled(false)"
	}
	return call
}

func renderRuleCall(fn string, r LuaRuleEntry) string {
	call := fmt.Sprintf("hl.%s({ %s })", fn, r.Table.renderFields())
	if !r.Enabled {
		return "local __hr = " + call + "\n__hr:set_enabled(false)"
	}
	return call
}

func quoteLua(s string) string {
	return LuaValue{Kind: LString, S: s}.render()
}
