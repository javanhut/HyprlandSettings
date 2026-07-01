package config

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Config is the top-level representation of hyprland.conf
type Config struct {
	Path string

	// $variable = value declarations
	Variables map[string]string

	// exec-once / exec directives
	ExecOnce []string
	Exec     []string

	// monitor = ... directives
	Monitors []Monitor

	// env = NAME, VALUE
	EnvVars []EnvVar

	// permission = ...
	Permissions []string

	// source = path
	Sources []string

	// gesture = ...
	Gestures []string

	// workspace = ...
	WorkspaceRules []WorkspaceRule

	// bind / binde / bindl / bindm / bindel
	Binds []Bind

	// Structured sections
	General    GeneralConfig
	Decoration DecorationConfig
	Input      InputConfig
	Dwindle    DwindleConfig
	Master     MasterConfig
	Misc       MiscConfig

	// Complex sections stored as raw text for display/editing
	AnimationsRaw  string
	PluginsRaw     string
	DevicesRaw     string
	SubmapsRaw     string
	WindowRulesRaw string

	// Lines we don't understand - preserved verbatim
	UnknownLines []string
}

// Monitor represents a monitor = ... directive
type Monitor struct {
	Name        string // connector name or desc:...
	Resolution  string // e.g. "1920x1080"
	RefreshRate string // e.g. "60"
	Position    string // e.g. "0x0"
	Scale       string // e.g. "1" or "1.5"
	Disabled    bool
}

func (m Monitor) String() string {
	if m.Disabled {
		return fmt.Sprintf("monitor=%s,disable", m.Name)
	}
	return fmt.Sprintf("monitor=%s,%sx%s@%s,%s,%s",
		m.Name, m.Resolution, "1080", m.RefreshRate, m.Position, m.Scale)
}

// EnvVar represents env = NAME, VALUE
type EnvVar struct {
	Name  string
	Value string
}

// WorkspaceRule represents workspace = ID, options...
type WorkspaceRule struct {
	ID      string
	Options string // everything after the ID
}

// Bind represents a keybinding directive
type Bind struct {
	BindType  string // bind, binde, bindl, bindm, bindel, bindle, bindre, bindir
	Modifiers string // e.g. "$mainMod" or "$mainMod SHIFT"
	Key       string
	Dispatcher string
	Params    string
}

func (b Bind) String() string {
	if b.Params != "" {
		return fmt.Sprintf("%s = %s, %s, %s, %s", b.BindType, b.Modifiers, b.Key, b.Dispatcher, b.Params)
	}
	return fmt.Sprintf("%s = %s, %s, %s,", b.BindType, b.Modifiers, b.Key, b.Dispatcher)
}

// GeneralConfig corresponds to the general { } block
type GeneralConfig struct {
	GapsIn        int
	GapsOut       int
	BorderSize    int
	ActiveBorder  string
	InactiveBorder string
	ResizeOnBorder bool
	AllowTearing  bool
	Layout        string
}

// DecorationConfig corresponds to the decoration { } block
type DecorationConfig struct {
	Rounding        int
	RoundingPower   float64
	ActiveOpacity   float64
	InactiveOpacity float64
	Shadow          ShadowConfig
	Blur            BlurConfig
}

// ShadowConfig corresponds to decoration { shadow { } }
type ShadowConfig struct {
	Enabled     bool
	Range       int
	RenderPower int
	Color       string
}

// BlurConfig corresponds to decoration { blur { } }
type BlurConfig struct {
	Enabled  bool
	Size     int
	Passes   int
	Vibrancy float64
}

// InputConfig corresponds to the input { } block
type InputConfig struct {
	KbLayout    string
	KbVariant   string
	KbModel     string
	KbOptions   string
	KbRules     string
	FollowMouse int
	Sensitivity float64
	Touchpad    TouchpadConfig
}

// TouchpadConfig corresponds to input { touchpad { } }
type TouchpadConfig struct {
	NaturalScroll bool
}

// DwindleConfig corresponds to the dwindle { } block
type DwindleConfig struct {
	Pseudotile    bool
	PreserveSplit bool
}

// MasterConfig corresponds to the master { } block
type MasterConfig struct {
	NewStatus string
}

// MiscConfig corresponds to the misc { } block
type MiscConfig struct {
	ForceDefaultWallpaper int
	DisableHyprlandLogo   bool
}

// New returns a Config with sensible defaults
func New() *Config {
	home, _ := os.UserHomeDir()
	return &Config{
		Path:      filepath.Join(home, ".config", "hypr", "hyprland.conf"),
		Variables: make(map[string]string),
		General: GeneralConfig{
			GapsIn:         5,
			GapsOut:        20,
			BorderSize:     2,
			ActiveBorder:   "rgba(33ccffee) rgba(00ff99ee) 45deg",
			InactiveBorder: "rgba(595959aa)",
			Layout:         "dwindle",
		},
		Decoration: DecorationConfig{
			Rounding:        10,
			RoundingPower:   2,
			ActiveOpacity:   1.0,
			InactiveOpacity: 1.0,
			Shadow: ShadowConfig{
				Enabled:     true,
				Range:       4,
				RenderPower: 3,
				Color:       "rgba(1a1a1aee)",
			},
			Blur: BlurConfig{
				Enabled:  true,
				Size:     3,
				Passes:   1,
				Vibrancy: 0.1696,
			},
		},
		Input: InputConfig{
			KbLayout:    "us",
			FollowMouse: 1,
			Sensitivity: 0,
		},
		Dwindle: DwindleConfig{
			Pseudotile:    true,
			PreserveSplit: true,
		},
		Master: MasterConfig{NewStatus: "master"},
		Misc: MiscConfig{
			ForceDefaultWallpaper: 0,
			DisableHyprlandLogo:   false,
		},
	}
}

// Load reads and parses the hyprland.conf
func Load() (*Config, error) {
	home, _ := os.UserHomeDir()
	path := filepath.Join(home, ".config", "hypr", "hyprland.conf")
	return ParseFile(path)
}

// LoadAny loads whichever Hyprland config format is present:
// hyprland.conf (classic) or hyprland.lua (the newer Lua-based format),
// preferring hyprland.conf if both somehow exist. Returns either a *Config
// or a *LuaConfig.
func LoadAny() (any, error) {
	home, _ := os.UserHomeDir()
	confPath := filepath.Join(home, ".config", "hypr", "hyprland.conf")
	luaPath := filepath.Join(home, ".config", "hypr", "hyprland.lua")

	if _, err := os.Stat(confPath); err == nil {
		return ParseFile(confPath)
	}
	if _, err := os.Stat(luaPath); err == nil {
		return ParseLuaFile(luaPath)
	}
	return nil, fmt.Errorf("neither %s nor %s exist", confPath, luaPath)
}

// Save writes the config back to disk with a backup
func (c *Config) Save() error {
	// Create backup
	if err := c.Backup(); err != nil {
		return fmt.Errorf("backup failed: %w", err)
	}
	content := c.Serialize()
	return os.WriteFile(c.Path, []byte(content), 0644)
}

// Backup copies the current config file to .bak
func (c *Config) Backup() error {
	data, err := os.ReadFile(c.Path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return os.WriteFile(c.Path+".bak", data, 0644)
}

// Apply saves the config and reloads Hyprland
func (c *Config) Apply() error {
	if err := c.Save(); err != nil {
		return err
	}
	return exec.Command("hyprctl", "reload").Run()
}

// Helper: parse bool from hyprland string values
func parseBool(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return s == "true" || s == "yes" || s == "1" || s == "on"
}

// Helper: parse int with default
func parseInt(s string, def int) int {
	s = strings.TrimSpace(s)
	if v, err := strconv.Atoi(s); err == nil {
		return v
	}
	return def
}

// Helper: parse float with default
func parseFloat(s string, def float64) float64 {
	s = strings.TrimSpace(s)
	if v, err := strconv.ParseFloat(s, 64); err == nil {
		return v
	}
	return def
}

// Helper: bool to hyprland string
func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// Helper: format float without trailing zeros
func fmtFloat(f float64) string {
	s := strconv.FormatFloat(f, 'f', 4, 64)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	return s
}
