package ui

import (
	"fmt"
	"image"
	"image/color"
	"os/exec"
	"sort"
	"strconv"
	"strings"

	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"hyprland-settings/internal/config"
)

type C = layout.Context
type D = layout.Dimensions

type section struct {
	title       string
	description string
	editor      widget.Editor
	load        func() string
	apply       func(string) error
}

type state struct {
	sections       []section
	sectionButtons []widget.Clickable
	sidebarList    widget.List
	saveBtn        widget.Clickable
	saveReloadBtn  widget.Clickable
	reloadBtn      widget.Clickable
	selected       int
	status         string
	statusErr      bool
	visual         visualStyle
	path           string
	saveFn         func() error
}

type visualStyle struct {
	bgTop         color.NRGBA
	bgBottom      color.NRGBA
	gridLine      color.NRGBA
	glowPrimary   color.NRGBA
	glowSecondary color.NRGBA
	panelTop      color.NRGBA
	panelBottom   color.NRGBA
	panelAltTop   color.NRGBA
	panelAltBot   color.NRGBA
	border        color.NRGBA
	accent        color.NRGBA
	accentSoft    color.NRGBA
	textPrimary   color.NRGBA
	textMuted     color.NRGBA
	success       color.NRGBA
	error         color.NRGBA
	editorTop     color.NRGBA
	editorBottom  color.NRGBA
	editorBorder  color.NRGBA
}

// Run starts the Gio UI window and blocks until it is closed. cfg must be
// either a *config.Config (classic hyprland.conf) or a *config.LuaConfig
// (hyprland.lua).
func Run(cfg any) error {
	w := new(app.Window)
	w.Option(
		app.Title("Hyprland Settings"),
		app.Size(unit.Dp(1120), unit.Dp(760)),
	)

	ui := newState(cfg)
	th := material.NewTheme()
	th.Palette = material.Palette{
		Bg:         ui.visual.panelTop,
		Fg:         ui.visual.textPrimary,
		ContrastBg: ui.visual.accent,
		ContrastFg: color.NRGBA{R: 0x0a, G: 0x11, B: 0x1f, A: 0xff},
	}
	var ops op.Ops

	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			ui.handleClicks(gtx)
			ui.layout(gtx, th)
			e.Frame(gtx.Ops)
		}
	}
}

func newState(cfg any) *state {
	s := &state{
		sidebarList: widget.List{List: layout.List{Axis: layout.Vertical}},
		visual:      defaultVisualStyle(),
	}

	switch c := cfg.(type) {
	case *config.Config:
		s.path = c.Path
		s.saveFn = c.Save
		s.sections = confSections(c)
	case *config.LuaConfig:
		s.path = c.Path
		s.saveFn = c.Save
		s.sections = luaSections(c)
	default:
		panic(fmt.Sprintf("ui.Run: unsupported config type %T", cfg))
	}
	s.status = "System ready | " + s.path

	s.sectionButtons = make([]widget.Clickable, len(s.sections))
	for i := range s.sections {
		s.sections[i].editor.SingleLine = false
		s.sections[i].editor.Submit = false
		s.sections[i].editor.SetText(s.sections[i].load())
	}
	return s
}

// confSections builds the editable section list for the classic
// hyprland.conf format, closing over cfg so section.load/apply need no
// arguments.
func confSections(cfg *config.Config) []section {
	rawSection := func(title, desc string, get func() string, set func(string)) section {
		return section{title: title, description: desc,
			load:  get,
			apply: func(t string) error { set(normalizeRaw(t)); return nil },
		}
	}
	return []section{
		{title: "General", description: "general { } keys (key = value).", load: func() string { return loadGeneral(cfg) }, apply: func(t string) error { return applyGeneral(cfg, t) }},
		{title: "Decoration", description: "decoration { } keys, including shadow.* and blur.*.", load: func() string { return loadDecoration(cfg) }, apply: func(t string) error { return applyDecoration(cfg, t) }},
		{title: "Input", description: "input { } keys, including touchpad.natural_scroll.", load: func() string { return loadInput(cfg) }, apply: func(t string) error { return applyInput(cfg, t) }},
		{title: "Layouts", description: "dwindle/master/misc values.", load: func() string { return loadLayouts(cfg) }, apply: func(t string) error { return applyLayouts(cfg, t) }},
		{title: "Variables", description: "$variable = value lines.", load: func() string { return loadVariables(cfg) }, apply: func(t string) error { return applyVariables(cfg, t) }},
		{title: "Autostart (exec-once)", description: "One command per line.", load: func() string { return loadExecOnce(cfg) }, apply: func(t string) error { return applyExecOnce(cfg, t) }},
		{title: "Exec On Reload", description: "exec directives; one command per line.", load: func() string { return loadExec(cfg) }, apply: func(t string) error { return applyExec(cfg, t) }},
		{title: "Monitors", description: "NAME,RES@HZ,POS,SCALE or NAME,disable. Optional 'monitor ='.", load: func() string { return loadMonitors(cfg) }, apply: func(t string) error { return applyMonitors(cfg, t) }},
		{title: "Environment", description: "NAME,VALUE lines. Optional 'env ='.", load: func() string { return loadEnv(cfg) }, apply: func(t string) error { return applyEnv(cfg, t) }},
		{title: "Workspaces", description: "ID, options lines. Optional 'workspace ='.", load: func() string { return loadWorkspaces(cfg) }, apply: func(t string) error { return applyWorkspaces(cfg, t) }},
		{title: "Keybindings", description: "bindType = MODS, KEY, DISPATCHER, PARAMS", load: func() string { return loadBinds(cfg) }, apply: func(t string) error { return applyBinds(cfg, t) }},
		rawSection("Animations Raw", "Raw animations block text.", func() string { return cfg.AnimationsRaw }, func(t string) { cfg.AnimationsRaw = t }),
		rawSection("Plugins Raw", "Raw plugin block text.", func() string { return cfg.PluginsRaw }, func(t string) { cfg.PluginsRaw = t }),
		rawSection("Devices Raw", "Raw device block text.", func() string { return cfg.DevicesRaw }, func(t string) { cfg.DevicesRaw = t }),
		rawSection("Window Rules Raw", "Raw windowrule blocks.", func() string { return cfg.WindowRulesRaw }, func(t string) { cfg.WindowRulesRaw = t }),
		rawSection("Submaps Raw", "Raw submap definitions.", func() string { return cfg.SubmapsRaw }, func(t string) { cfg.SubmapsRaw = t }),
		{title: "Unknown Top-Level", description: "Preserved top-level lines that parser does not understand.", load: func() string { return loadUnknown(cfg) }, apply: func(t string) error { return applyUnknown(cfg, t) }},
		{title: "Sources", description: "One path per line. Optional 'source ='.", load: func() string { return loadSources(cfg) }, apply: func(t string) error { return applySources(cfg, t) }},
	}
}

func (s *state) handleClicks(gtx C) {
	for s.saveBtn.Clicked(gtx) {
		s.save(false)
	}
	for s.saveReloadBtn.Clicked(gtx) {
		s.save(true)
	}
	for s.reloadBtn.Clicked(gtx) {
		s.reloadOnly()
	}
	for i := range s.sectionButtons {
		for s.sectionButtons[i].Clicked(gtx) {
			s.selected = i
		}
	}
}

func (s *state) layout(gtx C, th *material.Theme) D {
	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx C) D { return s.layoutBackground(gtx) }),
		layout.Stacked(func(gtx C) D {
			return layout.Inset{Top: unit.Dp(14), Bottom: unit.Dp(10), Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return s.layoutToolbar(gtx, th) }),
					layout.Flexed(1, func(gtx C) D {
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
							layout.Rigid(func(gtx C) D { return s.layoutSidebar(gtx, th) }),
							layout.Flexed(1, func(gtx C) D { return s.layoutContent(gtx, th) }),
						)
					}),
					layout.Rigid(func(gtx C) D { return s.layoutStatus(gtx, th) }),
				)
			})
		}),
	)
}

func (s *state) layoutToolbar(gtx C, th *material.Theme) D {
	return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, func(gtx C) D {
		return s.panel(gtx, s.visual.panelAltTop, s.visual.panelAltBot, s.visual.border, unit.Dp(14), func(gtx C) D {
			return layout.Inset{Top: unit.Dp(12), Bottom: unit.Dp(12), Left: unit.Dp(14), Right: unit.Dp(14)}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								title := material.H6(th, "HYPR CONTROL DECK")
								title.Color = s.visual.textPrimary
								title.TextSize = unit.Sp(19)
								return title.Layout(gtx)
							}),
							layout.Rigid(func(gtx C) D {
								subtitle := material.Body2(th, "Tune config blocks, commit safely, and hot-reload instantly.")
								subtitle.Color = s.visual.textMuted
								return subtitle.Layout(gtx)
							}),
						)
					}),
					layout.Rigid(func(gtx C) D {
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								btn := s.secondaryButton(th, &s.reloadBtn, "Reload")
								return layout.Inset{Right: unit.Dp(8)}.Layout(gtx, btn.Layout)
							}),
							layout.Rigid(func(gtx C) D {
								btn := s.secondaryButton(th, &s.saveBtn, "Save")
								return layout.Inset{Right: unit.Dp(8)}.Layout(gtx, btn.Layout)
							}),
							layout.Rigid(func(gtx C) D {
								btn := s.primaryButton(th, &s.saveReloadBtn, "Save + Reload")
								return btn.Layout(gtx)
							}),
						)
					}),
				)
			})
		})
	})
}

func (s *state) layoutSidebar(gtx C, th *material.Theme) D {
	width := gtx.Dp(unit.Dp(280))
	gtx.Constraints.Min.X = width
	gtx.Constraints.Max.X = width

	return layout.Inset{Right: unit.Dp(10), Bottom: unit.Dp(10)}.Layout(gtx, func(gtx C) D {
		return s.panel(gtx, s.visual.panelTop, s.visual.panelBottom, s.visual.border, unit.Dp(12), func(gtx C) D {
			return layout.Inset{Top: unit.Dp(12), Bottom: unit.Dp(10), Left: unit.Dp(10), Right: unit.Dp(10)}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						head := material.Body1(th, "SECTIONS")
						head.Color = s.visual.textMuted
						head.TextSize = unit.Sp(12)
						return layout.Inset{Bottom: unit.Dp(8), Left: unit.Dp(2)}.Layout(gtx, head.Layout)
					}),
					layout.Flexed(1, func(gtx C) D {
						list := material.List(th, &s.sidebarList)
						return list.Layout(gtx, len(s.sections), func(gtx C, i int) D {
							btn := material.Button(th, &s.sectionButtons[i], s.sections[i].title)
							btn.TextSize = unit.Sp(13)
							btn.CornerRadius = unit.Dp(8)
							btn.Color = s.visual.textPrimary
							btn.Background = s.visual.accentSoft
							if i == s.selected {
								btn.Text = "ACTIVE  " + btn.Text
								btn.Background = s.visual.accent
								btn.Color = color.NRGBA{R: 0x08, G: 0x11, B: 0x20, A: 0xff}
							}
							return layout.Inset{Bottom: unit.Dp(6)}.Layout(gtx, btn.Layout)
						})
					}),
				)
			})
		})
	})
}

func (s *state) layoutContent(gtx C, th *material.Theme) D {
	sec := &s.sections[s.selected]

	return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, func(gtx C) D {
		return s.panel(gtx, s.visual.panelTop, s.visual.panelBottom, s.visual.border, unit.Dp(12), func(gtx C) D {
			return layout.Inset{Top: unit.Dp(14), Bottom: unit.Dp(12), Left: unit.Dp(14), Right: unit.Dp(14)}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						title := material.H5(th, sec.title)
						title.Color = s.visual.textPrimary
						title.TextSize = unit.Sp(24)
						return title.Layout(gtx)
					}),
					layout.Rigid(func(gtx C) D {
						desc := material.Body2(th, sec.description)
						desc.Color = s.visual.textMuted
						return layout.Inset{Top: unit.Dp(2), Bottom: unit.Dp(12)}.Layout(gtx, desc.Layout)
					}),
					layout.Flexed(1, func(gtx C) D {
						return s.panel(gtx, s.visual.editorTop, s.visual.editorBottom, s.visual.editorBorder, unit.Dp(10), func(gtx C) D {
							return layout.Inset{Top: unit.Dp(10), Bottom: unit.Dp(10), Left: unit.Dp(10), Right: unit.Dp(10)}.Layout(gtx, func(gtx C) D {
								ed := material.Editor(th, &sec.editor, "key = value")
								ed.TextSize = unit.Sp(14)
								ed.Font.Typeface = "monospace"
								ed.Color = s.visual.textPrimary
								ed.HintColor = s.visual.textMuted
								ed.SelectionColor = color.NRGBA{R: 0x2f, G: 0x6a, B: 0xb0, A: 0x66}
								return ed.Layout(gtx)
							})
						})
					}),
				)
			})
		})
	})
}

func (s *state) layoutStatus(gtx C, th *material.Theme) D {
	return s.panel(gtx, s.visual.panelAltTop, s.visual.panelAltBot, s.visual.border, unit.Dp(10), func(gtx C) D {
		return layout.Inset{Top: unit.Dp(10), Bottom: unit.Dp(10), Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx, func(gtx C) D {
			msg := "[OK] " + s.status
			lbl := material.Body2(th, msg)
			lbl.Color = s.visual.success
			if s.statusErr {
				msg = "[ERROR] " + s.status
				lbl = material.Body2(th, msg)
				lbl.Color = s.visual.error
			}
			lbl.TextSize = unit.Sp(13)
			return lbl.Layout(gtx)
		})
	})
}

func (s *state) layoutBackground(gtx C) D {
	size := gtx.Constraints.Max
	if size.X <= 0 || size.Y <= 0 {
		return D{Size: size}
	}

	base := clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops)
	paint.LinearGradientOp{
		Stop1:  f32.Pt(0, 0),
		Stop2:  f32.Pt(float32(size.X), float32(size.Y)),
		Color1: s.visual.bgTop,
		Color2: s.visual.bgBottom,
	}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	base.Pop()

	for y := 0; y < size.Y; y += 34 {
		row := image.Rectangle{Min: image.Pt(0, y), Max: image.Pt(size.X, y+1)}
		paint.FillShape(gtx.Ops, s.visual.gridLine, clip.Rect(row).Op())
	}

	s.paintGlow(gtx, image.Rectangle{
		Min: image.Pt(-size.X/10, size.Y/12),
		Max: image.Pt(size.X/2, size.Y/2),
	}, s.visual.glowPrimary)
	s.paintGlow(gtx, image.Rectangle{
		Min: image.Pt(size.X/2, size.Y/2),
		Max: image.Pt(size.X+size.X/8, size.Y+size.Y/6),
	}, s.visual.glowSecondary)

	return D{Size: size}
}

func (s *state) panel(gtx C, top, bottom, border color.NRGBA, radius unit.Dp, content layout.Widget) D {
	return layout.Background{}.Layout(gtx,
		func(gtx C) D {
			size := gtx.Constraints.Min
			if size.X <= 0 || size.Y <= 0 {
				return D{Size: size}
			}

			rect := image.Rectangle{Max: size}
			rounded := clip.UniformRRect(rect, gtx.Dp(radius))
			defer rounded.Push(gtx.Ops).Pop()

			paint.LinearGradientOp{
				Stop1:  f32.Pt(0, 0),
				Stop2:  f32.Pt(float32(size.X), float32(size.Y)),
				Color1: top,
				Color2: bottom,
			}.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)

			stroke := clip.Stroke{
				Path:  rounded.Path(gtx.Ops),
				Width: float32(gtx.Dp(unit.Dp(1))),
			}.Op()
			paint.FillShape(gtx.Ops, border, stroke)

			return D{Size: size}
		},
		content,
	)
}

func (s *state) primaryButton(th *material.Theme, click *widget.Clickable, text string) material.ButtonStyle {
	btn := material.Button(th, click, text)
	btn.TextSize = unit.Sp(13)
	btn.CornerRadius = unit.Dp(8)
	btn.Background = s.visual.accent
	btn.Color = color.NRGBA{R: 0x08, G: 0x11, B: 0x20, A: 0xff}
	return btn
}

func (s *state) secondaryButton(th *material.Theme, click *widget.Clickable, text string) material.ButtonStyle {
	btn := material.Button(th, click, text)
	btn.TextSize = unit.Sp(13)
	btn.CornerRadius = unit.Dp(8)
	btn.Background = s.visual.accentSoft
	btn.Color = s.visual.textPrimary
	return btn
}

func (s *state) paintGlow(gtx C, rect image.Rectangle, glow color.NRGBA) {
	if rect.Dx() <= 0 || rect.Dy() <= 0 {
		return
	}
	paint.FillShape(gtx.Ops, glow, clip.UniformRRect(rect, gtx.Dp(unit.Dp(80))).Op(gtx.Ops))
}

func defaultVisualStyle() visualStyle {
	return visualStyle{
		bgTop:         color.NRGBA{R: 0x05, G: 0x0a, B: 0x12, A: 0xff},
		bgBottom:      color.NRGBA{R: 0x08, G: 0x14, B: 0x24, A: 0xff},
		gridLine:      color.NRGBA{R: 0x4a, G: 0x7f, B: 0xc1, A: 0x14},
		glowPrimary:   color.NRGBA{R: 0x1c, G: 0x8c, B: 0xff, A: 0x28},
		glowSecondary: color.NRGBA{R: 0x27, G: 0xff, B: 0xc7, A: 0x24},
		panelTop:      color.NRGBA{R: 0x12, G: 0x1c, B: 0x2d, A: 0xec},
		panelBottom:   color.NRGBA{R: 0x0f, G: 0x17, B: 0x26, A: 0xec},
		panelAltTop:   color.NRGBA{R: 0x16, G: 0x23, B: 0x37, A: 0xf2},
		panelAltBot:   color.NRGBA{R: 0x0f, G: 0x18, B: 0x2b, A: 0xf2},
		border:        color.NRGBA{R: 0x3a, G: 0x5f, B: 0x89, A: 0xbb},
		accent:        color.NRGBA{R: 0x53, G: 0xcc, B: 0xff, A: 0xff},
		accentSoft:    color.NRGBA{R: 0x1d, G: 0x2f, B: 0x49, A: 0xff},
		textPrimary:   color.NRGBA{R: 0xde, G: 0xeb, B: 0xff, A: 0xff},
		textMuted:     color.NRGBA{R: 0x95, G: 0xad, B: 0xc8, A: 0xff},
		success:       color.NRGBA{R: 0x58, G: 0xe2, B: 0xb8, A: 0xff},
		error:         color.NRGBA{R: 0xff, G: 0x77, B: 0x92, A: 0xff},
		editorTop:     color.NRGBA{R: 0x0b, G: 0x13, B: 0x21, A: 0xff},
		editorBottom:  color.NRGBA{R: 0x09, G: 0x11, B: 0x1d, A: 0xff},
		editorBorder:  color.NRGBA{R: 0x2f, G: 0x4b, B: 0x69, A: 0xbb},
	}
}

func (s *state) save(andReload bool) {
	if err := s.collectSections(); err != nil {
		s.setStatus("Save failed: "+err.Error(), true)
		return
	}
	if err := s.saveFn(); err != nil {
		s.setStatus("Save failed: "+err.Error(), true)
		return
	}
	s.setStatus("Saved to "+s.path, false)
	if andReload {
		s.reloadOnly()
	}
}

func (s *state) reloadOnly() {
	if err := exec.Command("hyprctl", "reload").Run(); err != nil {
		s.setStatus("Reload failed: "+err.Error(), true)
		return
	}
	s.setStatus("Config reloaded via hyprctl", false)
}

func (s *state) collectSections() error {
	for i := range s.sections {
		sec := &s.sections[i]
		if err := sec.apply(sec.editor.Text()); err != nil {
			return fmt.Errorf("%s: %w", sec.title, err)
		}
	}
	return nil
}

func (s *state) setStatus(msg string, isErr bool) {
	s.status = msg
	s.statusErr = isErr
}

func loadGeneral(cfg *config.Config) string {
	return strings.Join([]string{
		fmt.Sprintf("gaps_in = %d", cfg.General.GapsIn),
		fmt.Sprintf("gaps_out = %d", cfg.General.GapsOut),
		fmt.Sprintf("border_size = %d", cfg.General.BorderSize),
		fmt.Sprintf("col.active_border = %s", cfg.General.ActiveBorder),
		fmt.Sprintf("col.inactive_border = %s", cfg.General.InactiveBorder),
		fmt.Sprintf("resize_on_border = %t", cfg.General.ResizeOnBorder),
		fmt.Sprintf("allow_tearing = %t", cfg.General.AllowTearing),
		fmt.Sprintf("layout = %s", cfg.General.Layout),
	}, "\n")
}

func applyGeneral(cfg *config.Config, text string) error {
	kv, err := parseKVBlock(text)
	if err != nil {
		return err
	}
	if err := setInt(kv, "gaps_in", &cfg.General.GapsIn); err != nil {
		return err
	}
	if err := setInt(kv, "gaps_out", &cfg.General.GapsOut); err != nil {
		return err
	}
	if err := setInt(kv, "border_size", &cfg.General.BorderSize); err != nil {
		return err
	}
	if v, ok := kv["col.active_border"]; ok {
		cfg.General.ActiveBorder = v
	}
	if v, ok := kv["col.inactive_border"]; ok {
		cfg.General.InactiveBorder = v
	}
	if err := setBool(kv, "resize_on_border", &cfg.General.ResizeOnBorder); err != nil {
		return err
	}
	if err := setBool(kv, "allow_tearing", &cfg.General.AllowTearing); err != nil {
		return err
	}
	if v, ok := kv["layout"]; ok {
		cfg.General.Layout = v
	}
	return nil
}

func loadDecoration(cfg *config.Config) string {
	return strings.Join([]string{
		fmt.Sprintf("rounding = %d", cfg.Decoration.Rounding),
		fmt.Sprintf("rounding_power = %s", formatFloat(cfg.Decoration.RoundingPower)),
		fmt.Sprintf("active_opacity = %s", formatFloat(cfg.Decoration.ActiveOpacity)),
		fmt.Sprintf("inactive_opacity = %s", formatFloat(cfg.Decoration.InactiveOpacity)),
		fmt.Sprintf("shadow.enabled = %t", cfg.Decoration.Shadow.Enabled),
		fmt.Sprintf("shadow.range = %d", cfg.Decoration.Shadow.Range),
		fmt.Sprintf("shadow.render_power = %d", cfg.Decoration.Shadow.RenderPower),
		fmt.Sprintf("shadow.color = %s", cfg.Decoration.Shadow.Color),
		fmt.Sprintf("blur.enabled = %t", cfg.Decoration.Blur.Enabled),
		fmt.Sprintf("blur.size = %d", cfg.Decoration.Blur.Size),
		fmt.Sprintf("blur.passes = %d", cfg.Decoration.Blur.Passes),
		fmt.Sprintf("blur.vibrancy = %s", formatFloat(cfg.Decoration.Blur.Vibrancy)),
	}, "\n")
}

func applyDecoration(cfg *config.Config, text string) error {
	kv, err := parseKVBlock(text)
	if err != nil {
		return err
	}
	if err := setInt(kv, "rounding", &cfg.Decoration.Rounding); err != nil {
		return err
	}
	if err := setFloat(kv, "rounding_power", &cfg.Decoration.RoundingPower); err != nil {
		return err
	}
	if err := setFloat(kv, "active_opacity", &cfg.Decoration.ActiveOpacity); err != nil {
		return err
	}
	if err := setFloat(kv, "inactive_opacity", &cfg.Decoration.InactiveOpacity); err != nil {
		return err
	}
	if err := setBool(kv, "shadow.enabled", &cfg.Decoration.Shadow.Enabled); err != nil {
		return err
	}
	if err := setInt(kv, "shadow.range", &cfg.Decoration.Shadow.Range); err != nil {
		return err
	}
	if err := setInt(kv, "shadow.render_power", &cfg.Decoration.Shadow.RenderPower); err != nil {
		return err
	}
	if v, ok := kv["shadow.color"]; ok {
		cfg.Decoration.Shadow.Color = v
	}
	if err := setBool(kv, "blur.enabled", &cfg.Decoration.Blur.Enabled); err != nil {
		return err
	}
	if err := setInt(kv, "blur.size", &cfg.Decoration.Blur.Size); err != nil {
		return err
	}
	if err := setInt(kv, "blur.passes", &cfg.Decoration.Blur.Passes); err != nil {
		return err
	}
	if err := setFloat(kv, "blur.vibrancy", &cfg.Decoration.Blur.Vibrancy); err != nil {
		return err
	}
	return nil
}

func loadInput(cfg *config.Config) string {
	return strings.Join([]string{
		fmt.Sprintf("kb_layout = %s", cfg.Input.KbLayout),
		fmt.Sprintf("kb_variant = %s", cfg.Input.KbVariant),
		fmt.Sprintf("kb_model = %s", cfg.Input.KbModel),
		fmt.Sprintf("kb_options = %s", cfg.Input.KbOptions),
		fmt.Sprintf("kb_rules = %s", cfg.Input.KbRules),
		fmt.Sprintf("follow_mouse = %d", cfg.Input.FollowMouse),
		fmt.Sprintf("sensitivity = %s", formatFloat(cfg.Input.Sensitivity)),
		fmt.Sprintf("touchpad.natural_scroll = %t", cfg.Input.Touchpad.NaturalScroll),
	}, "\n")
}

func applyInput(cfg *config.Config, text string) error {
	kv, err := parseKVBlock(text)
	if err != nil {
		return err
	}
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
	if err := setInt(kv, "follow_mouse", &cfg.Input.FollowMouse); err != nil {
		return err
	}
	if err := setFloat(kv, "sensitivity", &cfg.Input.Sensitivity); err != nil {
		return err
	}
	if err := setBool(kv, "touchpad.natural_scroll", &cfg.Input.Touchpad.NaturalScroll); err != nil {
		return err
	}
	return nil
}

func loadLayouts(cfg *config.Config) string {
	return strings.Join([]string{
		fmt.Sprintf("dwindle.pseudotile = %t", cfg.Dwindle.Pseudotile),
		fmt.Sprintf("dwindle.preserve_split = %t", cfg.Dwindle.PreserveSplit),
		fmt.Sprintf("master.new_status = %s", cfg.Master.NewStatus),
		fmt.Sprintf("misc.force_default_wallpaper = %d", cfg.Misc.ForceDefaultWallpaper),
		fmt.Sprintf("misc.disable_hyprland_logo = %t", cfg.Misc.DisableHyprlandLogo),
	}, "\n")
}

func applyLayouts(cfg *config.Config, text string) error {
	kv, err := parseKVBlock(text)
	if err != nil {
		return err
	}
	if err := setBool(kv, "dwindle.pseudotile", &cfg.Dwindle.Pseudotile); err != nil {
		return err
	}
	if err := setBool(kv, "dwindle.preserve_split", &cfg.Dwindle.PreserveSplit); err != nil {
		return err
	}
	if v, ok := kv["master.new_status"]; ok {
		cfg.Master.NewStatus = v
	}
	if err := setInt(kv, "misc.force_default_wallpaper", &cfg.Misc.ForceDefaultWallpaper); err != nil {
		return err
	}
	if err := setBool(kv, "misc.disable_hyprland_logo", &cfg.Misc.DisableHyprlandLogo); err != nil {
		return err
	}
	return nil
}

func loadVariables(cfg *config.Config) string {
	var out []string
	if v, ok := cfg.Variables["$mainMod"]; ok {
		out = append(out, fmt.Sprintf("$mainMod = %s", v))
	}
	keys := make([]string, 0, len(cfg.Variables))
	for k := range cfg.Variables {
		if k == "$mainMod" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		out = append(out, fmt.Sprintf("%s = %s", k, cfg.Variables[k]))
	}
	return strings.Join(out, "\n")
}

func applyVariables(cfg *config.Config, text string) error {
	vars := make(map[string]string)
	for i, line := range parseLines(text, true) {
		k, v, ok := splitKV(line)
		if !ok {
			return fmt.Errorf("line %d: expected $name = value", i+1)
		}
		if !strings.HasPrefix(k, "$") {
			k = "$" + k
		}
		if k == "$" {
			return fmt.Errorf("line %d: variable name is missing", i+1)
		}
		vars[k] = v
	}
	cfg.Variables = vars
	return nil
}

func loadExecOnce(cfg *config.Config) string { return strings.Join(cfg.ExecOnce, "\n") }

func applyExecOnce(cfg *config.Config, text string) error {
	cfg.ExecOnce = parseLines(text, true)
	return nil
}

func loadExec(cfg *config.Config) string { return strings.Join(cfg.Exec, "\n") }

func applyExec(cfg *config.Config, text string) error {
	cfg.Exec = parseLines(text, true)
	return nil
}

func loadMonitors(cfg *config.Config) string {
	lines := make([]string, 0, len(cfg.Monitors))
	for _, m := range cfg.Monitors {
		if m.Disabled {
			lines = append(lines, fmt.Sprintf("%s,disable", m.Name))
			continue
		}
		res := m.Resolution
		if strings.TrimSpace(m.RefreshRate) != "" {
			res += "@" + strings.TrimSpace(m.RefreshRate)
		}
		lines = append(lines, fmt.Sprintf("%s,%s,%s,%s", m.Name, res, m.Position, m.Scale))
	}
	return strings.Join(lines, "\n")
}

func applyMonitors(cfg *config.Config, text string) error {
	var mons []config.Monitor
	for i, raw := range parseLines(text, true) {
		line := stripDirectivePrefix(raw, "monitor")
		parts := splitCSV(line)
		if len(parts) < 2 {
			return fmt.Errorf("line %d: expected NAME,RES@HZ,POS,SCALE or NAME,disable", i+1)
		}
		m := config.Monitor{Name: parts[0], Position: "0x0", Scale: "1", RefreshRate: "60"}
		if strings.EqualFold(parts[1], "disable") {
			m.Disabled = true
			mons = append(mons, m)
			continue
		}
		if at := strings.Index(parts[1], "@"); at >= 0 {
			m.Resolution = strings.TrimSpace(parts[1][:at])
			m.RefreshRate = strings.TrimSpace(parts[1][at+1:])
		} else {
			m.Resolution = parts[1]
		}
		if len(parts) >= 3 && parts[2] != "" {
			m.Position = parts[2]
		}
		if len(parts) >= 4 && parts[3] != "" {
			m.Scale = parts[3]
		}
		mons = append(mons, m)
	}
	cfg.Monitors = mons
	return nil
}

func loadEnv(cfg *config.Config) string {
	lines := make([]string, 0, len(cfg.EnvVars))
	for _, e := range cfg.EnvVars {
		lines = append(lines, fmt.Sprintf("%s,%s", e.Name, e.Value))
	}
	return strings.Join(lines, "\n")
}

func applyEnv(cfg *config.Config, text string) error {
	var envs []config.EnvVar
	for i, raw := range parseLines(text, true) {
		line := stripDirectivePrefix(raw, "env")
		parts := strings.SplitN(line, ",", 2)
		name := strings.TrimSpace(parts[0])
		if name == "" {
			return fmt.Errorf("line %d: env variable name is required", i+1)
		}
		value := ""
		if len(parts) == 2 {
			value = strings.TrimSpace(parts[1])
		}
		envs = append(envs, config.EnvVar{Name: name, Value: value})
	}
	cfg.EnvVars = envs
	return nil
}

func loadWorkspaces(cfg *config.Config) string {
	lines := make([]string, 0, len(cfg.WorkspaceRules))
	for _, wr := range cfg.WorkspaceRules {
		if wr.Options == "" {
			lines = append(lines, wr.ID)
		} else {
			lines = append(lines, fmt.Sprintf("%s, %s", wr.ID, wr.Options))
		}
	}
	return strings.Join(lines, "\n")
}

func applyWorkspaces(cfg *config.Config, text string) error {
	var rules []config.WorkspaceRule
	for i, raw := range parseLines(text, true) {
		line := stripDirectivePrefix(raw, "workspace")
		parts := strings.SplitN(line, ",", 2)
		id := strings.TrimSpace(parts[0])
		if id == "" {
			return fmt.Errorf("line %d: workspace id is required", i+1)
		}
		rule := config.WorkspaceRule{ID: id}
		if len(parts) == 2 {
			rule.Options = strings.TrimSpace(parts[1])
		}
		rules = append(rules, rule)
	}
	cfg.WorkspaceRules = rules
	return nil
}

func loadBinds(cfg *config.Config) string {
	lines := make([]string, 0, len(cfg.Binds))
	for _, b := range cfg.Binds {
		if b.Params != "" {
			lines = append(lines, fmt.Sprintf("%s = %s, %s, %s, %s", b.BindType, b.Modifiers, b.Key, b.Dispatcher, b.Params))
		} else {
			lines = append(lines, fmt.Sprintf("%s = %s, %s, %s,", b.BindType, b.Modifiers, b.Key, b.Dispatcher))
		}
	}
	return strings.Join(lines, "\n")
}

func applyBinds(cfg *config.Config, text string) error {
	var binds []config.Bind
	for i, raw := range parseLines(text, true) {
		line := strings.TrimSpace(raw)
		bindType := "bind"
		rhs := line
		if before, after, ok := strings.Cut(line, "="); ok {
			bindType = strings.TrimSpace(before)
			rhs = strings.TrimSpace(after)
		}
		if !strings.HasPrefix(bindType, "bind") {
			return fmt.Errorf("line %d: bind type must start with 'bind'", i+1)
		}
		parts := strings.SplitN(rhs, ",", 4)
		if len(parts) < 3 {
			return fmt.Errorf("line %d: expected MODS, KEY, DISPATCHER, [PARAMS]", i+1)
		}
		b := config.Bind{
			BindType:   bindType,
			Modifiers:  strings.TrimSpace(parts[0]),
			Key:        strings.TrimSpace(parts[1]),
			Dispatcher: strings.TrimSpace(parts[2]),
		}
		if len(parts) == 4 {
			b.Params = strings.TrimSpace(parts[3])
		}
		binds = append(binds, b)
	}
	cfg.Binds = binds
	return nil
}

func loadUnknown(cfg *config.Config) string {
	return strings.Join(cfg.UnknownLines, "\n")
}

func applyUnknown(cfg *config.Config, text string) error {
	cfg.UnknownLines = parseLines(text, false)
	return nil
}

func loadSources(cfg *config.Config) string {
	return strings.Join(cfg.Sources, "\n")
}

func applySources(cfg *config.Config, text string) error {
	lines := parseLines(text, true)
	cfg.Sources = cfg.Sources[:0]
	for _, line := range lines {
		cfg.Sources = append(cfg.Sources, stripDirectivePrefix(line, "source"))
	}
	return nil
}

func parseKVBlock(text string) (map[string]string, error) {
	kv := make(map[string]string)
	for i, line := range parseLines(text, true) {
		k, v, ok := splitKV(line)
		if !ok {
			return nil, fmt.Errorf("line %d: expected key = value", i+1)
		}
		kv[k] = v
	}
	return kv, nil
}

func splitKV(line string) (string, string, bool) {
	before, after, ok := strings.Cut(line, "=")
	if !ok {
		return "", "", false
	}
	k := strings.TrimSpace(before)
	v := strings.TrimSpace(after)
	if k == "" {
		return "", "", false
	}
	return k, v, true
}

func setInt(kv map[string]string, key string, out *int) error {
	v, ok := kv[key]
	if !ok {
		return nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return fmt.Errorf("%s: expected integer", key)
	}
	*out = n
	return nil
}

func setFloat(kv map[string]string, key string, out *float64) error {
	v, ok := kv[key]
	if !ok {
		return nil
	}
	n, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil {
		return fmt.Errorf("%s: expected number", key)
	}
	*out = n
	return nil
}

func setBool(kv map[string]string, key string, out *bool) error {
	v, ok := kv[key]
	if !ok {
		return nil
	}
	b, err := parseBool(strings.TrimSpace(v))
	if err != nil {
		return fmt.Errorf("%s: %w", key, err)
	}
	*out = b
	return nil
}

func parseBool(v string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true, nil
	case "0", "false", "no", "off":
		return false, nil
	default:
		return false, fmt.Errorf("expected true/false/yes/no/on/off/1/0")
	}
}

func parseLines(text string, skipComments bool) []string {
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if skipComments && strings.HasPrefix(trimmed, "#") {
			continue
		}
		out = append(out, trimmed)
	}
	return out
}

func stripDirectivePrefix(line, key string) string {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, key) {
		return line
	}
	rest := strings.TrimSpace(strings.TrimPrefix(line, key))
	if after, ok := strings.CutPrefix(rest, "="); ok {
		return strings.TrimSpace(after)
	}
	return line
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		out = append(out, strings.TrimSpace(p))
	}
	return out
}

func normalizeRaw(text string) string {
	if strings.TrimSpace(text) == "" {
		return ""
	}
	if strings.HasSuffix(text, "\n") {
		return text
	}
	return text + "\n"
}

func formatFloat(v float64) string {
	s := strconv.FormatFloat(v, 'f', 4, 64)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	if s == "" {
		return "0"
	}
	return s
}
