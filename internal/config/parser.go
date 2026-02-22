package config

import (
	"bufio"
	"os"
	"strings"
)

// ParseFile reads and parses a hyprland.conf file
func ParseFile(path string) (*Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var lines []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	cfg := New()
	cfg.Path = path
	parseLines(lines, cfg)
	return cfg, nil
}

// parseLines processes all lines and populates cfg
func parseLines(lines []string, cfg *Config) {
	// We'll parse the file by tracking brace depth and current section stack
	type frame struct {
		name string
		body []string
	}

	var sectionStack []frame
	var rawCollectors = map[string]*strings.Builder{
		"animations": nil,
		"plugin":     nil,
		"device":     nil,
		"submap":     nil,
		"windowrule": nil,
	}

	// init builders
	animBuf := &strings.Builder{}
	pluginBuf := &strings.Builder{}
	deviceBuf := &strings.Builder{}
	submapBuf := &strings.Builder{}
	winruleBuf := &strings.Builder{}
	rawCollectors["animations"] = animBuf
	rawCollectors["plugin"] = pluginBuf
	rawCollectors["device"] = deviceBuf
	rawCollectors["submap"] = submapBuf
	rawCollectors["windowrule"] = winruleBuf

	depth := 0
	isRaw := false
	rawName := ""

	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)

		// Track brace depth for raw sections
		if isRaw {
			rawCollectors[rawName].WriteString(rawLine + "\n")
			if strings.Contains(line, "{") {
				depth++
			}
			if strings.Contains(line, "}") {
				depth--
				if depth == 0 {
					isRaw = false
					rawName = ""
				}
			}
			continue
		}

		// Empty or comment
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// Closing brace
		if line == "}" {
			if len(sectionStack) > 0 {
				top := sectionStack[len(sectionStack)-1]
				sectionStack = sectionStack[:len(sectionStack)-1]
				// Process the completed section
				if len(sectionStack) == 0 {
					applySectionToConfig(top.name, top.body, cfg)
				} else {
					// nested section - pass up
					parent := &sectionStack[len(sectionStack)-1]
					parent.body = append(parent.body, top.name+" {")
					parent.body = append(parent.body, top.body...)
					parent.body = append(parent.body, "}")
				}
			}
			continue
		}

		// Opening brace (section start)
		if strings.HasSuffix(line, "{") {
			secName := strings.TrimSpace(strings.TrimSuffix(line, "{"))

			// Check if this is a raw section
			if _, ok := rawCollectors[secName]; ok {
				isRaw = true
				rawName = secName
				depth = 1
				rawCollectors[secName].WriteString(rawLine + "\n")
				continue
			}

			// Check for sections inside sectionStack (nested like decoration > blur)
			if len(sectionStack) == 0 {
				sectionStack = append(sectionStack, frame{name: secName})
			} else {
				sectionStack = append(sectionStack, frame{name: secName})
			}
			continue
		}

		// Key = value
		if idx := strings.Index(line, "="); idx >= 0 {
			key := strings.TrimSpace(line[:idx])
			val := strings.TrimSpace(line[idx+1:])

			if len(sectionStack) > 0 {
				// Inside a section - collect body lines
				sectionStack[len(sectionStack)-1].body = append(
					sectionStack[len(sectionStack)-1].body,
					key+"="+val,
				)
			} else {
				// Top-level directive
				parseToplevel(key, val, cfg)
			}
			continue
		}

		// Something we don't recognize
		if len(sectionStack) == 0 {
			cfg.UnknownLines = append(cfg.UnknownLines, rawLine)
		}
	}

	// Store raw sections
	cfg.AnimationsRaw = animBuf.String()
	cfg.PluginsRaw = pluginBuf.String()
	cfg.DevicesRaw = deviceBuf.String()
	cfg.SubmapsRaw = submapBuf.String()
	cfg.WindowRulesRaw = winruleBuf.String()
}

// parseToplevel handles key=value at the top level of the config
func parseToplevel(key, val string, cfg *Config) {
	if strings.HasPrefix(key, "$") {
		cfg.Variables[key] = val
		return
	}

	switch key {
	case "exec-once":
		cfg.ExecOnce = append(cfg.ExecOnce, val)
	case "exec":
		cfg.Exec = append(cfg.Exec, val)
	case "env":
		parseEnv(val, cfg)
	case "monitor":
		parseMonitor(val, cfg)
	case "workspace":
		parseWorkspace(val, cfg)
	case "source":
		cfg.Sources = append(cfg.Sources, val)
	case "permission":
		cfg.Permissions = append(cfg.Permissions, val)
	case "gesture":
		cfg.Gestures = append(cfg.Gestures, val)
	case "bind", "binde", "bindl", "bindm", "bindel", "bindle", "bindre", "bindir":
		parseBind(key, val, cfg)
	default:
		// preserve unknown top-level lines
		if key != "" {
			cfg.UnknownLines = append(cfg.UnknownLines, key+" = "+val)
		}
	}
}

// parseEnv parses "NAME, VALUE" or "NAME,VALUE"
func parseEnv(val string, cfg *Config) {
	parts := strings.SplitN(val, ",", 2)
	if len(parts) == 2 {
		cfg.EnvVars = append(cfg.EnvVars, EnvVar{
			Name:  strings.TrimSpace(parts[0]),
			Value: strings.TrimSpace(parts[1]),
		})
	} else {
		cfg.EnvVars = append(cfg.EnvVars, EnvVar{
			Name:  strings.TrimSpace(val),
			Value: "",
		})
	}
}

// parseMonitor parses "NAME,RESxHEIGHT@REFRESH,POSITIONxY,SCALE"
func parseMonitor(val string, cfg *Config) {
	parts := strings.Split(val, ",")
	if len(parts) < 2 {
		return
	}
	m := Monitor{Name: strings.TrimSpace(parts[0])}
	if strings.TrimSpace(parts[1]) == "disable" {
		m.Disabled = true
		cfg.Monitors = append(cfg.Monitors, m)
		return
	}
	if len(parts) >= 2 {
		// parse resolution@refresh
		resRefresh := strings.TrimSpace(parts[1])
		if idx := strings.Index(resRefresh, "@"); idx >= 0 {
			m.Resolution = resRefresh[:idx]
			m.RefreshRate = resRefresh[idx+1:]
		} else {
			m.Resolution = resRefresh
			m.RefreshRate = "60"
		}
	}
	if len(parts) >= 3 {
		m.Position = strings.TrimSpace(parts[2])
	}
	if len(parts) >= 4 {
		m.Scale = strings.TrimSpace(parts[3])
	}
	cfg.Monitors = append(cfg.Monitors, m)
}

// parseWorkspace parses "ID, options..."
func parseWorkspace(val string, cfg *Config) {
	parts := strings.SplitN(val, ",", 2)
	wr := WorkspaceRule{ID: strings.TrimSpace(parts[0])}
	if len(parts) == 2 {
		wr.Options = strings.TrimSpace(parts[1])
	}
	cfg.WorkspaceRules = append(cfg.WorkspaceRules, wr)
}

// parseBind parses "MODS, KEY, DISPATCHER, PARAMS"
func parseBind(bindType, val string, cfg *Config) {
	parts := strings.SplitN(val, ",", 4)
	b := Bind{BindType: bindType}
	if len(parts) >= 1 {
		b.Modifiers = strings.TrimSpace(parts[0])
	}
	if len(parts) >= 2 {
		b.Key = strings.TrimSpace(parts[1])
	}
	if len(parts) >= 3 {
		b.Dispatcher = strings.TrimSpace(parts[2])
	}
	if len(parts) >= 4 {
		b.Params = strings.TrimSpace(parts[3])
	}
	cfg.Binds = append(cfg.Binds, b)
}

// applySectionToConfig processes a completed section's body lines into the config
func applySectionToConfig(name string, body []string, cfg *Config) {
	kv := parseBodyToMap(body)

	switch name {
	case "general":
		parseGeneral(kv, body, cfg)
	case "decoration":
		parseDecoration(kv, body, cfg)
	case "input":
		parseInput(kv, body, cfg)
	case "dwindle":
		cfg.Dwindle.Pseudotile = parseBool(kv["pseudotile"])
		cfg.Dwindle.PreserveSplit = parseBool(kv["preserve_split"])
	case "master":
		if v, ok := kv["new_status"]; ok {
			cfg.Master.NewStatus = v
		}
	case "misc":
		cfg.Misc.ForceDefaultWallpaper = parseInt(kv["force_default_wallpaper"], 0)
		cfg.Misc.DisableHyprlandLogo = parseBool(kv["disable_hyprland_logo"])
	}
}

// parseBodyToMap converts a slice of "key=value" lines to a map
// Handles nested sections by ignoring their lines
func parseBodyToMap(body []string) map[string]string {
	m := make(map[string]string)
	depth := 0
	for _, line := range body {
		line = strings.TrimSpace(line)
		if strings.HasSuffix(line, "{") {
			depth++
			continue
		}
		if line == "}" {
			if depth > 0 {
				depth--
			}
			continue
		}
		if depth > 0 {
			continue
		}
		if idx := strings.Index(line, "="); idx >= 0 {
			k := strings.TrimSpace(line[:idx])
			v := strings.TrimSpace(line[idx+1:])
			m[k] = v
		}
	}
	return m
}

// parseGeneral fills cfg.General from a section body
func parseGeneral(kv map[string]string, body []string, cfg *Config) {
	if v, ok := kv["gaps_in"]; ok {
		cfg.General.GapsIn = parseInt(v, 5)
	}
	if v, ok := kv["gaps_out"]; ok {
		cfg.General.GapsOut = parseInt(v, 20)
	}
	if v, ok := kv["border_size"]; ok {
		cfg.General.BorderSize = parseInt(v, 2)
	}
	if v, ok := kv["col.active_border"]; ok {
		cfg.General.ActiveBorder = v
	}
	if v, ok := kv["col.inactive_border"]; ok {
		cfg.General.InactiveBorder = v
	}
	if v, ok := kv["resize_on_border"]; ok {
		cfg.General.ResizeOnBorder = parseBool(v)
	}
	if v, ok := kv["allow_tearing"]; ok {
		cfg.General.AllowTearing = parseBool(v)
	}
	if v, ok := kv["layout"]; ok {
		cfg.General.Layout = v
	}
}

// parseDecoration fills cfg.Decoration from a section body
// The body may contain nested shadow { } and blur { } sub-sections
func parseDecoration(kv map[string]string, body []string, cfg *Config) {
	if v, ok := kv["rounding"]; ok {
		cfg.Decoration.Rounding = parseInt(v, 10)
	}
	if v, ok := kv["rounding_power"]; ok {
		cfg.Decoration.RoundingPower = parseFloat(v, 2)
	}
	if v, ok := kv["active_opacity"]; ok {
		cfg.Decoration.ActiveOpacity = parseFloat(v, 1.0)
	}
	if v, ok := kv["inactive_opacity"]; ok {
		cfg.Decoration.InactiveOpacity = parseFloat(v, 1.0)
	}

	// Extract nested shadow and blur sections
	shadowBody := extractNestedSection(body, "shadow")
	if shadowBody != nil {
		shadowKV := parseBodyToMap(shadowBody)
		cfg.Decoration.Shadow.Enabled = parseBool(shadowKV["enabled"])
		cfg.Decoration.Shadow.Range = parseInt(shadowKV["range"], 4)
		cfg.Decoration.Shadow.RenderPower = parseInt(shadowKV["render_power"], 3)
		if v, ok := shadowKV["color"]; ok {
			cfg.Decoration.Shadow.Color = v
		}
	}

	blurBody := extractNestedSection(body, "blur")
	if blurBody != nil {
		blurKV := parseBodyToMap(blurBody)
		cfg.Decoration.Blur.Enabled = parseBool(blurKV["enabled"])
		cfg.Decoration.Blur.Size = parseInt(blurKV["size"], 3)
		cfg.Decoration.Blur.Passes = parseInt(blurKV["passes"], 1)
		cfg.Decoration.Blur.Vibrancy = parseFloat(blurKV["vibrancy"], 0.1696)
	}
}

// parseInput fills cfg.Input from a section body
func parseInput(kv map[string]string, body []string, cfg *Config) {
	if v, ok := kv["kb_layout"]; ok {
		cfg.Input.KbLayout = v
	}
	if v, ok := kv["kb_variant"]; ok {
		cfg.Input.KbVariant = v
	}
	if v, ok := kv["kb_model"]; ok {
		cfg.Input.KbModel = v
	}
	if v, ok := kv["kb_options"]; ok {
		cfg.Input.KbOptions = v
	}
	if v, ok := kv["kb_rules"]; ok {
		cfg.Input.KbRules = v
	}
	if v, ok := kv["follow_mouse"]; ok {
		cfg.Input.FollowMouse = parseInt(v, 1)
	}
	if v, ok := kv["sensitivity"]; ok {
		cfg.Input.Sensitivity = parseFloat(v, 0)
	}

	tpBody := extractNestedSection(body, "touchpad")
	if tpBody != nil {
		tpKV := parseBodyToMap(tpBody)
		cfg.Input.Touchpad.NaturalScroll = parseBool(tpKV["natural_scroll"])
	}
}

// extractNestedSection finds a sub-section by name within body lines
func extractNestedSection(body []string, name string) []string {
	depth := 0
	inTarget := false
	var result []string

	for _, line := range body {
		line = strings.TrimSpace(line)

		if !inTarget {
			if line == name+"{" || strings.TrimSpace(strings.TrimSuffix(line, "{")) == name {
				if strings.HasSuffix(line, "{") {
					inTarget = true
					depth = 1
					continue
				}
			}
		} else {
			if strings.HasSuffix(line, "{") {
				depth++
			}
			if line == "}" {
				depth--
				if depth == 0 {
					inTarget = false
					continue
				}
			}
			result = append(result, line)
		}
	}
	return result
}
