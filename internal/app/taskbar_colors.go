package app

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type lyricColorPreset struct {
	id    string
	label string
	color ui.Color
}

var lyricColorPresets = []lyricColorPreset{
	{id: "white", label: "默认纯白", color: ui.RGB(255, 255, 255)},
	{id: "warm", label: "暖白", color: ui.RGB(255, 244, 224)},
	{id: "silver", label: "雾银", color: ui.RGB(218, 224, 234)},
	{id: "ice", label: "冰蓝", color: ui.RGB(204, 234, 255)},
	{id: "sakura", label: "樱粉", color: ui.RGB(255, 214, 229)},
	{id: "cover", label: "跟随封面"},
	{id: "ink", label: "深墨", color: ui.RGB(24, 28, 36)},
}

const addLyricColorPresetLabel = "新增颜色预设…"

func srgbChannelLin(v uint8) float64 {
	c := float64(v) / 255.0
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func colorLuminance(c ui.Color) float64 {
	return 0.2126*srgbChannelLin(c.R) + 0.7152*srgbChannelLin(c.G) + 0.0722*srgbChannelLin(c.B)
}

func resolveLyricPresetColor(id string, art *artwork, fallback ui.Color) ui.Color {
	switch id {
	case "", "white":
		return ui.RGB(255, 255, 255)
	case "cover":
		base := fallback
		if art != nil && len(art.palette) > 0 {
			base = art.palette[0]
		}
		if base.A == 0 {
			return ui.RGB(255, 255, 255)
		}
		if colorLuminance(base) < 0.35 {
			return base.Mix(white, 0.55)
		}
		return base.Mix(white, 0.25)
	default:
		for _, p := range lyricColorPresets {
			if p.id == id && p.id != "cover" {
				return p.color
			}
		}
		return ui.RGB(255, 255, 255)
	}
}

func (a *app) allLyricColorPresets() []lyricColorPreset {
	out := make([]lyricColorPreset, 0, len(lyricColorPresets)+len(a.settings.CustomLyricColors))
	out = append(out, lyricColorPresets...)
	for _, cc := range a.settings.CustomLyricColors {
		id := strings.TrimSpace(cc.ID)
		if id == "" || strings.TrimSpace(cc.Hex) == "" {
			continue
		}
		name := strings.TrimSpace(cc.Name)
		if name == "" {
			name = cc.Hex
		}
		out = append(out, lyricColorPreset{id: id, label: name, color: ui.Hex(cc.Hex)})
	}
	return out
}

func (a *app) resolveLyricPresetColorFor(id string, art *artwork, fallback ui.Color) ui.Color {
	for _, cc := range a.settings.CustomLyricColors {
		if cc.ID == id && strings.TrimSpace(cc.Hex) != "" {
			return ui.Hex(cc.Hex)
		}
	}
	return resolveLyricPresetColor(id, art, fallback)
}

type lyricColorPick struct {
	open       bool
	color      ui.Color
	name       string
	forTaskbar bool
}

func (a *app) openLyricColorPicker(forTaskbar bool) {
	d := &a.settingsView.lyricColorDraft
	initial := ui.RGB(255, 255, 255)
	if forTaskbar {
		if fg, _, _ := a.taskbarColors(); fg.A > 0 {
			initial = ui.RGB(fg.R, fg.G, fg.B)
		}
	}
	*d = lyricColorPick{open: true, color: initial, name: "", forTaskbar: forTaskbar}
	a.redraw()
}

// lyricColorDialog reuses ui.ColorPicker (matching ui_accent.go's accentDialog)
// to let users save named custom color presets without altering accentDialog.
func (a *app) lyricColorDialog(c *ui.Context) {
	d := &a.settingsView.lyricColorDraft
	p := a.pal
	ink := a.inkOn(false)
	a.dialog(c, "lyric-color-picker", 0.35, &d.open, func(panel ui.Element) {
		a.pane(panel, 20, false)
		panel.Width(324).Padding(20).Gap(14).TextColor(ink.text)
		ui.Text(c, "新增颜色预设").FontSize(17).FontWeight(700)
		picker := ui.ColorPicker(c, &d.color)
		if picker.Changed() {
			d.color.A = 255
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(24, 24).Radius(999).Background(ui.RGB(d.color.R, d.color.G, d.color.B)).Border(1, ink.line)
			ui.TextInput(c.Key("lc-preset-name"), &d.name).Placeholder("颜色名称（如：薄荷绿）").Grow(1).MinWidth(0).FontSize(13)
		})
		ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
			if settingButton(c.Key("lc-cancel"), ink, "取消", nil, false, false).Clicked() {
				d.open = false
			}
			if pillButton(c.Key("lc-save"), nil, "保存预设", p.accent, p.onAccent).Clicked() {
				hex := hexOf(ui.RGB(d.color.R, d.color.G, d.color.B))
				name := strings.TrimSpace(d.name)
				if name == "" {
					name = hex
				}
				id := fmt.Sprintf("custom:%d", time.Now().UnixNano())
				a.settings.CustomLyricColors = append(a.settings.CustomLyricColors, customColorPreset{
					ID:   id,
					Name: name,
					Hex:  hex,
				})
				a.settings.TaskbarColorMode = id
				a.applyTaskbarLyrics()
				d.open = false
				a.changed()
				a.toast = "已保存颜色预设「" + name + "」"
				a.redraw()
			}
		})
	})
}
