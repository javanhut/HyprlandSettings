package config

import (
	"strings"

	lua "github.com/yuin/gopher-lua"
)

// luaSimpleCallKinds are hl.* functions that take positional/table args and
// never return a chainable handle.
var luaSimpleCallKinds = []string{"config", "monitor", "env", "permission", "gesture", "device", "curve", "animation", "workspace_rule"}

// luaPlainHandleKinds are hl.* functions (besides bind, handled separately
// because of its dispatcher argument) that return a :set_enabled handle.
var luaPlainHandleKinds = []string{"window_rule", "layer_rule"}

// luaRecognizedKinds is every hl.<name> the parser understands structurally;
// anything else is preserved verbatim as raw Lua. Shared with the AST-level
// classifier in luaparse.go so both stay in sync.
var luaRecognizedKinds = func() map[string]bool {
	m := map[string]bool{"bind": true}
	for _, k := range luaSimpleCallKinds {
		m[k] = true
	}
	for _, k := range luaPlainHandleKinds {
		m[k] = true
	}
	return m
}()

// luaEntry is one captured call to a recognized hl.* function, e.g.
// hl.monitor({...}) or hl.window_rule({...}).
type luaEntry struct {
	Kind       string
	Args       []LuaValue
	Dispatcher *dispatcherSpec // set only for Kind == "bind"
	Opts       LuaValue        // 3rd bind arg, or nil-kind if absent
	Enabled    bool
}

type dispatcherSpec struct {
	Path string
	Args []LuaValue
}

func (d *dispatcherSpec) render() string {
	parts := make([]string, len(d.Args))
	for i, a := range d.Args {
		parts[i] = a.render()
	}
	return "hl.dsp." + d.Path + "(" + strings.Join(parts, ", ") + ")"
}

// lineRange is an inclusive [start,end] source line range for a recognized
// top-level statement, used to tell apart a genuine top-level hl.* call
// from one nested inside a loop/if body (which is preserved verbatim as raw
// Lua instead, see luaparse.go).
type lineRange struct{ start, end int }

// capture accumulates luaEntry values while a hyprland.lua file executes
// inside a sandboxed Lua VM.
type capture struct {
	structural []lineRange
	entries    []*luaEntry
}

func (c *capture) isStructural(L *lua.LState) bool {
	dbg, ok := L.GetStack(1)
	if !ok {
		return false
	}
	if _, err := L.GetInfo("l", dbg, lua.LNil); err != nil {
		return false
	}
	line := dbg.CurrentLine
	for _, r := range c.structural {
		if line >= r.start && line <= r.end {
			return true
		}
	}
	return false
}

func (c *capture) add(kind string, args []LuaValue) *luaEntry {
	e := &luaEntry{Kind: kind, Args: args, Enabled: true}
	c.entries = append(c.entries, e)
	return e
}

// buildEnv constructs the sandboxed globals available to a hyprland.lua
// script: a stub `hl` table (and `hl.dsp` dispatcher-builder namespace)
// whose functions record structured data instead of doing anything real.
func buildEnv(L *lua.LState, cap *capture) {
	hl := L.NewTable()
	L.SetGlobal("hl", hl)

	handleMT := L.NewTypeMetatable("hlHandle")
	methods := L.NewTable()
	L.SetField(methods, "set_enabled", L.NewFunction(func(L *lua.LState) int {
		ud := L.CheckUserData(1)
		enabled := L.OptBool(2, true)
		if e, ok := ud.Value.(*luaEntry); ok {
			e.Enabled = enabled
		}
		return 0
	}))
	L.SetField(handleMT, "__index", methods)

	newHandle := func(e *luaEntry) *lua.LUserData {
		ud := L.NewUserData()
		ud.Value = e
		ud.Metatable = handleMT
		return ud
	}

	// Simple recorders: every positional/table argument is captured
	// verbatim; nothing about these calls can return a chainable handle.
	simple := func(kind string) lua.LGFunction {
		return func(L *lua.LState) int {
			if cap.isStructural(L) {
				args := make([]LuaValue, 0, L.GetTop())
				for i := 1; i <= L.GetTop(); i++ {
					args = append(args, fromLValue(L.Get(i)))
				}
				cap.add(kind, args)
			}
			L.Push(lua.LNil)
			return 1
		}
	}
	for _, k := range luaSimpleCallKinds {
		L.SetField(hl, k, L.NewFunction(simple(k)))
	}

	// Handle-returning recorders.
	handleKind := func(kind string) lua.LGFunction {
		return func(L *lua.LState) int {
			var e *luaEntry
			if cap.isStructural(L) {
				e = cap.add(kind, []LuaValue{fromLValue(L.Get(1))})
			} else {
				e = &luaEntry{Kind: kind, Enabled: true}
			}
			L.Push(newHandle(e))
			return 1
		}
	}
	for _, k := range luaPlainHandleKinds {
		L.SetField(hl, k, L.NewFunction(handleKind(k)))
	}

	L.SetField(hl, "bind", L.NewFunction(func(L *lua.LState) int {
		var e *luaEntry
		if cap.isStructural(L) {
			keycombo := L.OptString(1, "")
			var dsp *dispatcherSpec
			if ud, ok := L.Get(2).(*lua.LUserData); ok {
				if d, ok2 := ud.Value.(*dispatcherSpec); ok2 {
					dsp = d
				}
			}
			var opts LuaValue
			if L.GetTop() >= 3 {
				opts = fromLValue(L.Get(3))
			}
			e = cap.add("bind", []LuaValue{{Kind: LString, S: keycombo}})
			e.Dispatcher = dsp
			e.Opts = opts
		} else {
			e = &luaEntry{Kind: "bind", Enabled: true}
		}
		L.Push(newHandle(e))
		return 1
	}))

	dspMT := L.NewTypeMetatable("hlDspProxy")
	installDspMetatable(L, dspMT)
	L.SetField(hl, "dsp", newDspProxy(L, dspMT, nil))

	// Any hl.<name> this sandbox doesn't structurally recognize (e.g.
	// hl.on event hooks, hl.exec_cmd) is preserved verbatim as raw Lua by
	// classifyLuaTopLevel. Without a fallback here, calling one of those
	// functions would fail with "attempt to call a non-function object"
	// and take the *entire* file down to the raw-text fallback. Instead,
	// hand back a harmless no-op so execution can continue and only that
	// unrecognized call stays as raw text.
	hlMT := L.NewTable()
	L.SetField(hlMT, "__index", L.NewFunction(func(L *lua.LState) int {
		L.Push(L.NewFunction(func(L *lua.LState) int { return 0 }))
		return 1
	}))
	L.SetMetatable(hl, hlMT)
}

// installDspMetatable wires up the __index/__call metamethods shared by
// every hl.dsp.<...>(...) proxy node, whether built for real config
// execution (buildEnv) or for evaluating a single edited bind line
// (ParseBindRHS in luaui.go).
func installDspMetatable(L *lua.LState, dspMT *lua.LTable) {
	L.SetField(dspMT, "__index", L.NewFunction(func(L *lua.LState) int {
		ud := L.CheckUserData(1)
		key := L.CheckString(2)
		cur := ud.Value.([]string)
		next := append(append([]string{}, cur...), key)
		L.Push(newDspProxy(L, dspMT, next))
		return 1
	}))
	L.SetField(dspMT, "__call", L.NewFunction(func(L *lua.LState) int {
		ud := L.CheckUserData(1)
		cur := ud.Value.([]string)
		args := make([]LuaValue, 0, L.GetTop()-1)
		for i := 2; i <= L.GetTop(); i++ {
			args = append(args, fromLValue(L.Get(i)))
		}
		result := L.NewUserData()
		result.Value = &dispatcherSpec{Path: strings.Join(cur, "."), Args: args}
		L.Push(result)
		return 1
	}))
}

// newDspProxy builds one node of the hl.dsp.<...>(...) chain-building
// namespace. Any attribute access extends the recorded path; calling it
// produces a *dispatcherSpec userdata that hl.bind consumes. This is
// intentionally generic so new dispatchers Hyprland adds don't need to be
// hard-coded here.
func newDspProxy(L *lua.LState, mt *lua.LTable, path []string) *lua.LUserData {
	ud := L.NewUserData()
	ud.Value = path
	ud.Metatable = mt
	return ud
}
