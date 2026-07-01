package config

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	lua "github.com/yuin/gopher-lua"
)

// LuaKind identifies the shape of a LuaValue.
type LuaKind int

const (
	LNil LuaKind = iota
	LBool
	LNumber
	LString
	LArray
	LTable
)

// LuaValue is a generic, order-preserving representation of a Lua value,
// used to round-trip table literals from hyprland.lua without hard-coding
// every possible Hyprland option.
type LuaValue struct {
	Kind LuaKind
	B    bool
	N    float64
	S    string
	Arr  []LuaValue
	Keys []string // insertion order for Map
	Map  map[string]*LuaValue
}

func newTableValue() LuaValue {
	return LuaValue{Kind: LTable, Map: make(map[string]*LuaValue)}
}

// Set appends (or overwrites in place) a key on a table value, preserving
// first-seen key order.
func (v *LuaValue) Set(key string, val LuaValue) {
	if v.Map == nil {
		v.Kind = LTable
		v.Map = make(map[string]*LuaValue)
	}
	if _, ok := v.Map[key]; !ok {
		v.Keys = append(v.Keys, key)
	}
	v.Map[key] = &val
}

// child returns a pointer to the (possibly newly-created) table value
// stored at key, so callers can descend and mutate nested tables in place.
func (v *LuaValue) child(key string) *LuaValue {
	if v.Map == nil {
		v.Kind = LTable
		v.Map = make(map[string]*LuaValue)
	}
	existing, ok := v.Map[key]
	if !ok || existing.Kind != LTable {
		v.Keys = append(v.Keys, key)
		nt := newTableValue()
		existing = &nt
		v.Map[key] = existing
	}
	return existing
}

func (v LuaValue) Get(key string) (LuaValue, bool) {
	if v.Map == nil {
		return LuaValue{}, false
	}
	val, ok := v.Map[key]
	if !ok {
		return LuaValue{}, false
	}
	return *val, true
}

// fromLValue converts an executed gopher-lua value into a LuaValue.
func fromLValue(lv lua.LValue) LuaValue {
	switch v := lv.(type) {
	case lua.LBool:
		return LuaValue{Kind: LBool, B: bool(v)}
	case lua.LNumber:
		return LuaValue{Kind: LNumber, N: float64(v)}
	case lua.LString:
		return LuaValue{Kind: LString, S: string(v)}
	case *lua.LTable:
		return fromLTable(v)
	default:
		return LuaValue{Kind: LNil}
	}
}

func fromLTable(tb *lua.LTable) LuaValue {
	n := tb.Len()
	isArray := n > 0
	if isArray {
		// An array-like table has exactly the keys 1..n and nothing else.
		count := 0
		tb.ForEach(func(_, _ lua.LValue) { count++ })
		if count != n {
			isArray = false
		}
	}
	if isArray {
		arr := make([]LuaValue, 0, n)
		for i := 1; i <= n; i++ {
			arr = append(arr, fromLValue(tb.RawGetInt(i)))
		}
		return LuaValue{Kind: LArray, Arr: arr}
	}

	out := newTableValue()
	keys := make([]string, 0)
	tb.ForEach(func(k, val lua.LValue) {
		key := k.String()
		if _, exists := out.Map[key]; !exists {
			keys = append(keys, key)
		}
		converted := fromLValue(val)
		out.Map[key] = &converted
	})
	sort.Strings(keys)
	out.Keys = keys
	return out
}

// render turns a LuaValue back into valid Lua source text.
func (v LuaValue) render() string {
	switch v.Kind {
	case LNil:
		return "nil"
	case LBool:
		return boolStr(v.B)
	case LNumber:
		return renderLuaNumber(v.N)
	case LString:
		return strconv.Quote(v.S)
	case LArray:
		parts := make([]string, len(v.Arr))
		for i, e := range v.Arr {
			parts[i] = e.render()
		}
		return "{" + strings.Join(parts, ", ") + "}"
	case LTable:
		return "{ " + v.renderFields() + " }"
	default:
		return "nil"
	}
}

// renderFields renders a table's "key = value, key2 = value2" body without
// the surrounding braces, used both for full table literals and for the
// compact one-line-per-entry sections in the UI.
func (v LuaValue) renderFields() string {
	parts := make([]string, 0, len(v.Keys))
	for _, k := range v.Keys {
		val := v.Map[k]
		parts = append(parts, luaKeyText(k)+" = "+val.render())
	}
	return strings.Join(parts, ", ")
}

func luaKeyText(key string) string {
	if isLuaIdent(key) {
		return key
	}
	return "[" + strconv.Quote(key) + "]"
}

func isLuaIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		isAlpha := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_'
		isDigit := r >= '0' && r <= '9'
		if i == 0 && !isAlpha {
			return false
		}
		if i > 0 && !isAlpha && !isDigit {
			return false
		}
	}
	return true
}

func renderLuaNumber(f float64) string {
	if f == float64(int64(f)) {
		n := int64(f)
		// Hyprland Lua configs commonly write ARGB colors as hex literals
		// (e.g. 0xee1a1a1a); render whole numbers in that range back as hex
		// for readability instead of an opaque decimal.
		if n >= 0x1000000 && n <= 0xffffffff {
			return fmt.Sprintf("0x%08x", n)
		}
		return strconv.FormatInt(n, 10)
	}
	s := strconv.FormatFloat(f, 'f', 6, 64)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	return s
}

// evalLuaExpr evaluates a snippet of Lua source (an expression) and returns
// its value converted to a LuaValue. Used to parse user-edited text back
// into structured data by leaning on Lua's own literal syntax instead of a
// hand-rolled expression parser.
func evalLuaExpr(expr string) (LuaValue, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return LuaValue{Kind: LNil}, nil
	}
	L := lua.NewState()
	defer L.Close()
	lua.OpenBase(L)
	lua.OpenString(L)
	lua.OpenTable(L)
	lua.OpenMath(L)

	fn, err := L.LoadString("return (" + expr + ")")
	if err != nil {
		return LuaValue{}, fmt.Errorf("invalid Lua expression: %w", err)
	}
	L.Push(fn)
	if err := L.PCall(0, 1, nil); err != nil {
		return LuaValue{}, fmt.Errorf("invalid Lua expression: %w", err)
	}
	ret := L.Get(-1)
	L.Pop(1)
	return fromLValue(ret), nil
}

// evalLuaFields parses "k1 = v1, k2 = v2" style text (the inner body of a
// table literal, without braces) into a table LuaValue.
func evalLuaFields(text string) (LuaValue, error) {
	return evalLuaExpr("{" + text + "}")
}

// flattenDotted walks a table LuaValue and emits "a.b.c = <literal>" lines,
// one per leaf value. Arrays and non-table leaves are rendered as a single
// literal on one line rather than flattened further.
func flattenDotted(prefix string, v LuaValue, out *[]string) {
	if v.Kind == LTable && len(v.Keys) > 0 {
		for _, k := range v.Keys {
			child := prefix + "." + k
			if prefix == "" {
				child = k
			}
			flattenDotted(child, *v.Map[k], out)
		}
		return
	}
	*out = append(*out, prefix+" = "+v.render())
}

// unflattenDotted parses "a.b.c = <literal>" lines back into a nested table
// LuaValue, the inverse of flattenDotted.
func unflattenDotted(lines []string) (LuaValue, error) {
	root := newTableValue()
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "--") {
			continue
		}
		path, exprText, ok := strings.Cut(line, "=")
		if !ok {
			return LuaValue{}, fmt.Errorf("line %d: expected path = value", i+1)
		}
		val, err := evalLuaExpr(exprText)
		if err != nil {
			return LuaValue{}, fmt.Errorf("line %d: %w", i+1, err)
		}
		segs := strings.Split(strings.TrimSpace(path), ".")
		cur := &root
		for si, seg := range segs {
			seg = strings.TrimSpace(seg)
			if seg == "" {
				return LuaValue{}, fmt.Errorf("line %d: empty path segment", i+1)
			}
			if si == len(segs)-1 {
				cur.Set(seg, val)
				continue
			}
			cur = cur.child(seg)
		}
	}
	return root, nil
}
