package config

import (
	"fmt"
	"sort"
	"strings"
)

// Serialize converts the Config back into a hyprland.conf string
func (c *Config) Serialize() string {
	var b strings.Builder

	w := func(format string, args ...interface{}) {
		fmt.Fprintf(&b, format+"\n", args...)
	}
	line := func(s string) { b.WriteString(s + "\n") }
	blank := func() { b.WriteString("\n") }

	line("# Hyprland config - managed by Hyprland Settings")
	blank()

	// Variables
	if len(c.Variables) > 0 {
		line("####################")
		line("### VARIABLES    ###")
		line("####################")
		blank()
		// Ensure $mainMod comes first if present
		if v, ok := c.Variables["$mainMod"]; ok {
			w("$mainMod = %s", v)
		}
		keys := make([]string, 0, len(c.Variables))
		for k := range c.Variables {
			if k == "$mainMod" {
				continue
			}
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			v := c.Variables[k]
			w("%s = %s", k, v)
		}
		blank()
	}

	// exec-once
	if len(c.ExecOnce) > 0 {
		line("#################")
		line("### AUTOSTART ###")
		line("#################")
		blank()
		for _, e := range c.ExecOnce {
			w("exec-once = %s", e)
		}
		blank()
	}

	// exec
	for _, e := range c.Exec {
		w("exec = %s", e)
	}
	if len(c.Exec) > 0 {
		blank()
	}

	// Monitors
	if len(c.Monitors) > 0 {
		line("################")
		line("### MONITORS ###")
		line("################")
		blank()
		for _, m := range c.Monitors {
			if m.Disabled {
				w("monitor=%s,disable", m.Name)
			} else {
				res := m.Resolution
				if m.RefreshRate != "" && m.RefreshRate != "0" {
					res = res + "@" + m.RefreshRate
				}
				w("monitor=%s,%s,%s,%s", m.Name, res, m.Position, m.Scale)
			}
		}
		blank()
	}

	// Environment variables
	if len(c.EnvVars) > 0 {
		line("#############################")
		line("### ENVIRONMENT VARIABLES ###")
		line("#############################")
		blank()
		for _, e := range c.EnvVars {
			w("env = %s,%s", e.Name, e.Value)
		}
		blank()
	}

	// Permissions
	for _, p := range c.Permissions {
		w("permission = %s", p)
	}
	if len(c.Permissions) > 0 {
		blank()
	}

	// Gestures
	for _, g := range c.Gestures {
		w("gesture = %s", g)
	}
	if len(c.Gestures) > 0 {
		blank()
	}

	// General section
	line("#####################")
	line("### LOOK AND FEEL ###")
	line("#####################")
	blank()
	line("general {")
	w("    gaps_in = %d", c.General.GapsIn)
	w("    gaps_out = %d", c.General.GapsOut)
	blank()
	w("    border_size = %d", c.General.BorderSize)
	blank()
	w("    col.active_border = %s", c.General.ActiveBorder)
	w("    col.inactive_border = %s", c.General.InactiveBorder)
	blank()
	w("    resize_on_border = %s", boolStr(c.General.ResizeOnBorder))
	w("    allow_tearing = %s", boolStr(c.General.AllowTearing))
	blank()
	w("    layout = %s", c.General.Layout)
	line("}")
	blank()

	// Decoration section
	line("decoration {")
	w("    rounding = %d", c.Decoration.Rounding)
	w("    rounding_power = %s", fmtFloat(c.Decoration.RoundingPower))
	blank()
	w("    active_opacity = %s", fmtFloat(c.Decoration.ActiveOpacity))
	w("    inactive_opacity = %s", fmtFloat(c.Decoration.InactiveOpacity))
	blank()
	line("    shadow {")
	w("        enabled = %s", boolStr(c.Decoration.Shadow.Enabled))
	w("        range = %d", c.Decoration.Shadow.Range)
	w("        render_power = %d", c.Decoration.Shadow.RenderPower)
	w("        color = %s", c.Decoration.Shadow.Color)
	line("    }")
	blank()
	line("    blur {")
	w("        enabled = %s", boolStr(c.Decoration.Blur.Enabled))
	w("        size = %d", c.Decoration.Blur.Size)
	w("        passes = %d", c.Decoration.Blur.Passes)
	blank()
	w("        vibrancy = %s", fmtFloat(c.Decoration.Blur.Vibrancy))
	line("    }")
	line("}")
	blank()

	// Animations (raw)
	if c.AnimationsRaw != "" {
		b.WriteString(c.AnimationsRaw)
		blank()
	} else {
		line("animations {")
		line("    enabled = yes, please :)")
		blank()
		line("    bezier = easeOutQuint,   0.23, 1,    0.32, 1")
		line("    bezier = easeInOutCubic, 0.65, 0.05, 0.36, 1")
		line("    bezier = linear,         0,    0,    1,    1")
		line("    bezier = almostLinear,   0.5,  0.5,  0.75, 1")
		line("    bezier = quick,          0.15, 0,    0.1,  1")
		blank()
		line("    animation = global,        1,     10,    default")
		line("    animation = border,        1,     5.39,  easeOutQuint")
		line("    animation = windows,       1,     4.79,  easeOutQuint")
		line("    animation = windowsIn,     1,     4.1,   easeOutQuint, popin 87%")
		line("    animation = windowsOut,    1,     1.49,  linear,       popin 87%")
		line("    animation = fade,          1,     3.03,  quick")
		line("    animation = workspaces,    1,     1.94,  almostLinear, fade")
		line("}")
		blank()
	}

	// Dwindle
	line("dwindle {")
	w("    pseudotile = %s", boolStr(c.Dwindle.Pseudotile))
	w("    preserve_split = %s", boolStr(c.Dwindle.PreserveSplit))
	line("}")
	blank()

	// Master
	line("master {")
	w("    new_status = %s", c.Master.NewStatus)
	line("}")
	blank()

	// Misc
	line("misc {")
	w("    force_default_wallpaper = %d", c.Misc.ForceDefaultWallpaper)
	w("    disable_hyprland_logo = %s", boolStr(c.Misc.DisableHyprlandLogo))
	line("}")
	blank()

	// Input section
	line("#############")
	line("### INPUT ###")
	line("#############")
	blank()
	line("input {")
	w("    kb_layout = %s", c.Input.KbLayout)
	w("    kb_variant = %s", c.Input.KbVariant)
	w("    kb_model = %s", c.Input.KbModel)
	w("    kb_options = %s", c.Input.KbOptions)
	w("    kb_rules = %s", c.Input.KbRules)
	blank()
	w("    follow_mouse = %d", c.Input.FollowMouse)
	blank()
	w("    sensitivity = %s", fmtFloat(c.Input.Sensitivity))
	blank()
	line("    touchpad {")
	w("        natural_scroll = %s", boolStr(c.Input.Touchpad.NaturalScroll))
	line("    }")
	line("}")
	blank()

	// Gestures (already written above, skip if written)

	// Plugins (raw)
	if c.PluginsRaw != "" {
		b.WriteString(c.PluginsRaw)
		blank()
	}

	// Devices (raw)
	if c.DevicesRaw != "" {
		b.WriteString(c.DevicesRaw)
		blank()
	}

	// Workspaces
	if len(c.WorkspaceRules) > 0 {
		line("###################")
		line("### WORKSPACES  ###")
		line("###################")
		blank()
		for _, wr := range c.WorkspaceRules {
			if wr.Options != "" {
				w("workspace = %s, %s", wr.ID, wr.Options)
			} else {
				w("workspace = %s", wr.ID)
			}
		}
		blank()
	}

	// Keybindings
	if len(c.Binds) > 0 {
		line("###################")
		line("### KEYBINDINGS ###")
		line("###################")
		blank()
		for _, b2 := range c.Binds {
			if b2.Params != "" {
				w("%s = %s, %s, %s, %s", b2.BindType, b2.Modifiers, b2.Key, b2.Dispatcher, b2.Params)
			} else {
				w("%s = %s, %s, %s,", b2.BindType, b2.Modifiers, b2.Key, b2.Dispatcher)
			}
		}
		blank()
	}

	// Window rules (raw)
	if c.WindowRulesRaw != "" {
		line("##############################")
		line("### WINDOWS AND WORKSPACES ###")
		line("##############################")
		blank()
		b.WriteString(c.WindowRulesRaw)
		blank()
	}

	// Submaps (raw)
	if c.SubmapsRaw != "" {
		b.WriteString(c.SubmapsRaw)
		blank()
	}

	// Unknown lines
	for _, l := range c.UnknownLines {
		line(l)
	}

	// Sources (at the end)
	for _, s := range c.Sources {
		w("source = %s", s)
	}

	return b.String()
}
