package app

import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Template icons inherit the native control's foreground in either appearance.
func symbol(path string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" width="24" height="24" xmlns="http://www.w3.org/2000/svg"><path fill="none" stroke="black" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" d="` + path + `"/></svg>`))
}

var (
	linkColor    = s.LightDark(s.RGB(0, 93, 197), s.RGB(126, 195, 255))
	plusIcon     = symbol("M12 4v16M4 12h16")
	copyIcon     = symbol("M8 10Q8 8 10 8H19Q21 8 21 10V20Q21 22 19 22H10Q8 22 8 20ZM5 16Q3 16 3 14V4Q3 2 5 2H14Q16 2 16 4V5")
	listIcon     = symbol("M3 5h1M3 12h1M3 19h1M9 5h12M9 12h12M9 19h12")
	moreIcon     = symbol("M22 12A10 10 0 1 1 2 12A10 10 0 0 1 22 12ZM7 12h.5M11.75 12h.5M16.5 12h.5")
	powerIcon    = symbol("M12 2v10M6.4 5.3A9 9 0 1 0 17.6 5.3")
	refreshIcon  = symbol("M20 10A8 8 0 1 0 20 15M20 4v6h-6")
	gearIcon     = symbol("M10 2h4l.6 2.6 2 .9 2.4-1.3 2.8 3-1.4 2.2.8 2L23 12v3l-2.6.6-.9 2 .9 1.5-2.8 2.3-2-.9-1.5.6-.4 1H10l-.7-2-2-.8-2 .9-2.6-2.8 1.1-2-.7-1.8L1 13v-3l2.4-.6.9-2-1-1.9L6 3l2.3 1.3 1.3-.6ZM16 12a4 4 0 1 1-8 0a4 4 0 1 1 8 0")
	arrowsIcon   = symbol("M3 7h17m-4-4 4 4-4 4M21 17H4m4 4-4-4 4-4")
	globeIcon    = symbol("M22 12A10 10 0 1 1 2 12A10 10 0 0 1 22 12ZM2 12h20M12 2C6 6 6 18 12 22C18 18 18 6 12 2")
	themeIcon    = symbol("M22 12A10 10 0 1 1 2 12A10 10 0 0 1 22 12ZM12 2v20M10 3v18M8 4v16M6 5v14M4 7v10")
	trashIcon    = symbol("M3 5h18M9 5V2h6v3M5 5l1 16h12l1-16M10 9v8M14 9v8")
	folderIcon   = symbol("M2 6Q2 4 4 4h5l3 3h8q2 0 2 2v9q0 2-2 2H4Q2 20 2 18ZM2 10h20")
	terminalIcon = symbol("M2 4H22V20H2ZM6 9l3 3-3 3M12 15h5")
	serverIcon   = symbol("M2 4h20v6H2ZM2 14h20v6H2ZM6 7h.5M6 17h.5")
	minusIcon    = symbol("M22 12A10 10 0 1 1 2 12A10 10 0 0 1 22 12ZM7 12h10")
	nextIcon     = symbol("M9 5l7 7-7 7")
	downIcon     = symbol("M5 9l7 7 7-7")
	tickIcon     = symbol("M5 12l5 5 9-10")
)

func icon(pic *ui.SVG, size float32) ui.Element {
	return ui.Icon(pic).Style(s.Width(size), s.Height(size), s.NoShrink(true))
}

func plainButton(label string) ui.Element {
	return ui.ButtonBase().Label(label).Style(row, s.Gap(5), s.MinHeight(22), s.Padding(0, 3), s.Radius(6),
		s.FontSize(13), s.Hover(s.Background(track)), s.Pressed(s.Background(hairline)))
}

func iconButton(label string, pic *ui.SVG) ui.Element {
	b := plainButton(label).Tooltip(label)
	b.Children(func() { icon(pic, 15) })
	return b
}

func link(label string, pic *ui.SVG) ui.Element {
	b := plainButton(label).Style(s.TextColor(linkColor))
	b.Children(func() {
		if pic != nil {
			icon(pic, 14)
		}
		ui.Text(label)
	})
	return b
}

func glassButton(label string, primary bool) ui.Element {
	return glassAction(label, nil, primary)
}

func glassAction(label string, pic *ui.SVG, primary bool) ui.Element {
	material := glass.Glass{Native: true, Interactive: true}
	color := s.Palette.Text
	if primary {
		material.Tint = s.Palette.Accent
		color = s.Palette.AccentText
	}
	b := ui.ButtonBase().Label(label).Style(row, s.Gap(4), s.Height(26), s.Padding(0, 12), s.Radius(13),
		s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(color)).Material(material)
	b.Children(func() {
		if pic != nil {
			icon(pic, 14)
		}
		ui.Text(label).Style(s.SingleLine(true))
	})
	return b
}

func compactButton(label string) ui.Element {
	return ui.Button(label).Style(s.Padding(2, 10), s.MinHeight(24), s.FontSize(12), s.Radius(7), s.BorderWidth(0), s.Background(track), s.Hover(s.Background(hairline)))
}

func group(content func()) {
	ui.Column().Style(s.Background(cardFill), s.Radius(11), s.Padding(2, 11)).Children(content)
}

func section(heading, body, notes func()) {
	ui.Column().Style(s.Gap(7)).Children(func() {
		if heading != nil {
			ui.Row().Style(row, s.MinHeight(21)).Children(heading)
		}
		group(body)
		if notes != nil {
			ui.Column().Style(s.Gap(4)).Children(notes)
		}
	})
}

func heading(text string) func() {
	return func() { ui.Text(text).Style(medium) }
}

func formRow(body func()) {
	ui.Row().Style(row, s.MinHeight(37)).Children(body)
}

func divider() { ui.Divider().Style(s.Background(hairline)) }

func switchRow(label string, value *toggleField) {
	formRow(func() {
		ui.Text(label).Style(fill)
		ui.Switch(value, "").Label(label)
	})
}

var inputStyle = s.Of(s.FontSize(13), s.Padding(3, 5), s.MinHeight(26), s.TextAlign(s.End),
	s.Background(s.Transparent), s.BorderColor(s.Transparent), s.Hover(s.Background(track)), s.Focused(s.BorderColor(s.Palette.Accent)))
var pickerStyle = s.Of(s.MinWidth(0), s.MinHeight(24), s.Padding(3, 6), s.FontSize(13), s.Gap(8), s.Background(s.Transparent), s.BorderWidth(0), s.Hover(s.Background(track)))

func disclosure(label string, expanded *toggleField, detail func() string) {
	plainButton(label).Style(s.Height(36), s.Justify(s.Start), s.Padding(0)).OnClick(func() { expanded.Set(!expanded.Peek()) }).Children(func() {
		ui.Icon(func() *ui.SVG {
			if expanded.Get() {
				return downIcon
			}
			return nextIcon
		}).Style(s.Width(12), s.Height(12))
		ui.Text(label)
		if detail != nil {
			ui.Spacer()
			ui.Text(detail).Style(small, s.MaxLines(1), s.Shrink(1))
		}
	})
}
