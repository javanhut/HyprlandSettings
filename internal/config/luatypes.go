package config

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// LuaConfig is the top-level representation of a hyprland.lua file.
//
// Structural fields are populated from direct, top-level calls to
// recognized hl.* functions. Anything the parser doesn't model (comments,
// local variables, loops, arbitrary Lua) lives verbatim in RawLua.
type LuaConfig struct {
	Path string

	// ConfigBlock holds the merged contents of every hl.config({...}) call,
	// e.g. general.gaps_in, decoration.shadow.enabled, dwindle.preserve_split.
	ConfigBlock LuaValue

	Monitors       []LuaValue
	EnvVars        []LuaEnvEntry
	Permissions    []LuaPermission
	Gestures       []LuaValue
	Devices        []LuaValue
	Curves         []LuaValue // each carries its name under the "name" key
	Animations     []LuaValue
	WorkspaceRules []LuaValue
	Binds          []LuaBindEntry
	WindowRules    []LuaRuleEntry
	LayerRules     []LuaRuleEntry

	// RawLua is verbatim source for everything the parser doesn't
	// structurally model: comments, local variables, loops, requires, etc.
	// It is re-emitted unchanged (as one block) on Save.
	RawLua string

	// ParseFallback is true when the file couldn't be executed at all (it
	// uses Lua the sandbox doesn't support). When true, RawLua holds the
	// entire original file and every other field is empty; Save just
	// writes RawLua back out.
	ParseFallback bool
	ParseError    string
}

type LuaEnvEntry struct{ Name, Value string }

type LuaPermission struct{ Pattern, Perm, Action string }

type LuaBindEntry struct {
	KeyCombo       string
	Dispatcher     string // e.g. "exec_cmd" or "window.close"
	DispatcherArgs []LuaValue
	Opts           LuaValue // Kind == LNil if no 3rd arg was given
	Enabled        bool
}

type LuaRuleEntry struct {
	Table   LuaValue
	Enabled bool
}

// NewLua returns an empty LuaConfig pointed at the default hyprland.lua
// location.
func NewLua() *LuaConfig {
	home, _ := os.UserHomeDir()
	return &LuaConfig{
		Path:        filepath.Join(home, ".config", "hypr", "hyprland.lua"),
		ConfigBlock: newTableValue(),
	}
}

func (c *LuaConfig) ConfigPath() string { return c.Path }

// Save writes the config back to disk with a backup.
func (c *LuaConfig) Save() error {
	if err := c.Backup(); err != nil {
		return fmt.Errorf("backup failed: %w", err)
	}
	return os.WriteFile(c.Path, []byte(c.Serialize()), 0644)
}

func (c *LuaConfig) Backup() error {
	data, err := os.ReadFile(c.Path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return os.WriteFile(c.Path+".bak", data, 0644)
}

func (c *LuaConfig) Apply() error {
	if err := c.Save(); err != nil {
		return err
	}
	return exec.Command("hyprctl", "reload").Run()
}

func readFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}
