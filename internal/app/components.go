package app

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/plugins/sfsymbols"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	pageInset   = 20
	groupInset  = 12
	rowHeight   = 37
	groupRadius = 12
)

var (
	row    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))
	fill   = s.Of(s.Grow(1), s.Shrink(1), s.MinWidth(0))
	mono   = s.Of(s.Font("monospace"), s.FontSize(12))
	title  = s.Of(s.FontWeight(s.Bold), s.FontSize(17))
	medium = s.Of(s.FontWeight(s.Semibold), s.FontSize(14))
	small  = s.Of(s.TextColor(secondary), s.FontSize(11.5), s.LineHeight(1.35))

	secondary = s.Palette.Text.Alpha(.70)
	linkColor = s.LightDark(s.RGB(0, 93, 197), s.RGB(126, 195, 255))
	danger    = s.LightDark(s.RGB(188, 40, 36), s.RGB(255, 140, 133))
	caution   = s.LightDark(s.RGB(142, 77, 0), s.RGB(255, 192, 94))

	// Keep a little of the window's glass visible through the form, even
	// when a sheet is presented over a much brighter or darker parent.
	formFill    = s.LightDark(s.RGBA(242, 244, 248, .55), s.RGBA(26, 27, 31, .48))
	sidebarFill = s.LightDark(s.RGBA(63, 78, 110, .06), s.RGBA(0, 0, 0, .18))
	cardFill    = s.LightDark(s.RGBA(255, 255, 255, .78), s.RGBA(255, 255, 255, .075))
	cardHover   = s.LightDark(s.RGBA(255, 255, 255, .98), s.RGBA(255, 255, 255, .115))
	cardEdge    = s.LightDark(s.RGBA(38, 45, 62, .075), s.RGBA(255, 255, 255, .09))
	hairline    = s.LightDark(s.RGBA(26, 31, 44, .11), s.RGBA(255, 255, 255, .13))
	track       = s.LightDark(s.RGBA(32, 38, 52, .07), s.RGBA(255, 255, 255, .10))
	fieldFill   = s.LightDark(s.RGBA(255, 255, 255, .72), s.RGBA(0, 0, 0, .17))
	cardStyle   = s.Of(s.Background(cardFill), s.Radius(groupRadius), s.BorderWidth(1), s.BorderColor(cardEdge))
)

// The controls supply the accessible labels. Draw their symbols at the
// screen scale using the same macOS glyphs in the menu, windows and sheets.
const (
	plusIcon     = "plus"
	copyIcon     = "doc.on.doc"
	listIcon     = "list.bullet"
	moreIcon     = "ellipsis.circle"
	powerIcon    = "power"
	refreshIcon  = "arrow.clockwise"
	gearIcon     = "gearshape"
	arrowsIcon   = "arrow.left.arrow.right"
	globeIcon    = "globe"
	themeIcon    = "circle.lefthalf.filled"
	trashIcon    = "trash"
	folderIcon   = "folder"
	terminalIcon = "terminal"
	serverIcon   = "server.rack"
	minusIcon    = "minus.circle"
	nextIcon     = "chevron.right"
	downIcon     = "chevron.down"
	tickIcon     = "checkmark"
)

func icon(pic string, size float32) sfsymbols.SymbolElement {
	symbol := sfsymbols.Symbol(pic).Size(size)
	symbol.Role(ui.RoleNone)
	return symbol
}

func plainButton(label string) ui.Element {
	return ui.ButtonBase().Label(label).Style(row, s.Gap(5), s.MinHeight(22), s.Padding(0, 3), s.Radius(6),
		s.FontSize(13), s.Hover(s.Background(track)), s.Pressed(s.Background(hairline)))
}

func iconButton(label, pic string) ui.Element {
	b := plainButton(label).Tooltip(label).Style(s.Width(24), s.Height(24), s.Padding(0))
	b.Children(func() { icon(pic, 16).Color(secondary) })
	return b
}

func link(label, pic string) ui.Element {
	b := plainButton(label).Style(s.TextColor(linkColor), s.MarginRight(-3))
	b.Children(func() {
		if pic != "" {
			icon(pic, 14).Color(linkColor)
		}
		ui.Text(label).Style(s.SingleLine(true))
	})
	return b
}

func glassButton(label string, primary bool) ui.Element {
	return glassAction(label, "", primary)
}

func glassAction(label, pic string, primary bool) ui.Element {
	material := glass.Glass{Native: true, Interactive: true}
	color := s.Palette.Text
	if primary {
		material.Tint = s.Palette.Accent
		color = s.Palette.AccentText
	}
	b := ui.ButtonBase().Label(label).Style(row, s.Gap(6), s.Height(28), s.Padding(0, 14), s.Radius(14),
		s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(color)).Material(material)
	b.Children(func() {
		if pic != "" {
			icon(pic, 13).Color(color).Weight(sfsymbols.Medium)
		}
		ui.Text(label).Style(s.SingleLine(true))
	})
	return b
}

var compactStyle = s.Of(s.Padding(0, 10), s.Height(24), s.MinHeight(24), s.FontSize(12), s.Radius(7),
	s.BorderWidth(0), s.Background(track), s.Hover(s.Background(hairline)), s.Pressed(s.Background(s.Palette.Text.Alpha(.16))))

func compactButton(label string) ui.Element {
	return ui.Button(label).Style(compactStyle)
}

func group(content func()) {
	ui.Column().Style(cardStyle, s.Padding(1, groupInset-1)).Children(content)
}

func section(heading, body, notes func()) {
	ui.Column().Style(s.Gap(7)).Children(func() {
		if heading != nil {
			ui.Row().Style(row, s.MinHeight(20), s.PaddingX(groupInset)).Children(heading)
		}
		group(body)
		if notes != nil {
			ui.Column().Style(s.Gap(4), s.PaddingX(groupInset)).Children(notes)
		}
	})
}

func heading(text string) func() {
	return func() { ui.Text(text).Style(medium) }
}

func formRow(body func()) {
	ui.Row().Style(row, s.MinHeight(rowHeight)).Children(body)
}

func detailRow(body func()) {
	ui.Row().Style(row, s.MinHeight(32), s.PaddingY(3)).Children(body)
}

func divider() { ui.Divider().Style(s.Background(hairline)) }

func switchRow(label string, value *toggleField) {
	formRow(func() {
		ui.Text(label).Style(fill)
		ui.Switch(value, "").Label(label)
	})
}

// Keep the right edge of text aligned with switches and labels. The extra
// space for the input's focus ring extends into the group's padding.
var inputStyle = s.Of(s.FontSize(13), s.Padding(3, 5), s.MarginRight(-6), s.MinHeight(26), s.TextAlign(s.End),
	s.Background(s.Transparent), s.BorderWidth(1), s.BorderColor(s.Transparent), s.Hover(s.Background(track)),
	s.Focused(s.BorderColor(s.Palette.Accent), s.Background(fieldFill)))
var pickerStyle = s.Of(s.MinWidth(0), s.MinHeight(24), s.Padding(3, 5), s.MarginRight(-5), s.FontSize(13), s.Gap(7),
	s.Background(s.Transparent), s.BorderWidth(0), s.Hover(s.Background(track)))
var searchStyle = s.Of(s.Height(30), s.MinHeight(30), s.Radius(9), s.Background(fieldFill),
	s.BorderColor(hairline), s.Focused(s.BorderColor(s.Palette.Accent)), s.FontSize(13))

func disclosure(label string, expanded *toggleField, detail func() string) {
	plainButton(label).Style(s.Height(rowHeight), s.Justify(s.Start), s.Padding(0), s.Gap(7)).OnClick(func() { expanded.Set(!expanded.Peek()) }).Children(func() {
		ui.DynamicOn(expanded.Get, func(open bool) {
			pic := nextIcon
			if open {
				pic = downIcon
			}
			icon(pic, 11).Color(secondary)
		})
		ui.Text(label)
		if detail != nil {
			ui.Spacer()
			ui.Text(detail).Style(small, s.MaxLines(1), s.Shrink(1))
		}
	})
}
