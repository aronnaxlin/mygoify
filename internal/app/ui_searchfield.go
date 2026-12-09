package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygoify/locales"
)

// searchField is the search field atop the sidebar, which searches as
// Enter is pressed and, empty, lists the searches before. It suggests
// nothing as the query is typed, which would spend the Web API's quota.
func (a *app) searchField() {
	p := a.pal
	focused := ui.NewSignal(false)

	field := ui.Row().Style(
		style.Height(32), style.Radius(9), style.Align(style.Stretch), style.Margin(0, 0, 14, 0),
		style.Dynamic(func() style.Attr {
			if focused.Get() {
				return style.Of(
					style.Background(p.bg),
					style.Shadow(style.BoxShadow{Spread: 3, Color: p.text.Alpha(0.06)}),
					style.BorderWidth(1), style.BorderColor(p.text.Alpha(0.3)),
				)
			}
			return style.Of(style.Background(p.hover), style.BorderWidth(1), style.BorderColor(p.hairline))
		}),
	)
	field.Children(func() {
		cb := ui.ComboboxBase(a.query)
		cb.Input.Placeholder(locales.SearchPlaceholder()).OnSubmit(func() {
			if q := strings.TrimSpace(a.query.Peek()); q != "" {
				cb.SetOpen(false)
				a.search(q)
			}
		}).Key("search").Ref(&a.searchBox).Label(locales.Search()).OnFocus(func(in bool) {
			focused.Set(in)
		}).Style(style.Grow(1), style.MinWidth(0), style.PaddingStart(31), style.PaddingEnd(10), style.FontSize(13))

		ui.Icon(iconSearch).Style(style.Width(14), style.Height(14), style.TextColor(p.muted), style.Position(style.Absolute), style.Left(10), style.Top(8)).IgnoreInput(true)

		// Empty, it lists the searches before, if any: typed in, nothing.
		ui.Watch(func() bool {
			a.settingsRev.Get()
			return cb.Open() && (strings.TrimSpace(a.query.Get()) != "" || len(a.settings.SearchHistory) == 0)
		}, func(shut, _ bool) {
			if shut {
				cb.SetOpen(false)
			}
		})

		cb.Popup(func(panel ui.Element) {
			panel.Style(
				style.Padding(5), style.Gap(1), style.MaxWidth(sidebarWidth+60),
				style.Radius(12), style.Background(popColors.fill),
				style.BorderWidth(0.5), style.BorderColor(popColors.edge),
				style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: -4, Color: style.RGBA(0, 0, 0, 0.2)}),
				style.Dynamic(func() style.Attr {
					if w := field.Bounds().W; w > 0 {
						return style.MinWidth(w)
					}
					return style.Attr{}
				}),
			).Label(locales.SearchHistory())
			option := func(value, label string, onChoose func()) {
				row := cb.Item(value).Style(
					style.Height(26), style.Padding(0, 8, 0, 8), style.Radius(6), style.Align(style.Center),
					style.Checked(style.Background(p.press)),
				).Label(label)
				row.Children(func() {
					ui.Text(label).Style(style.FontSize(13), style.TextColor(p.text), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				})
				row.OnClick(onChoose)
			}
			ui.Dynamic(func() {
				a.settingsRev.Get()
				if len(a.settings.SearchHistory) == 0 {
					return
				}
				ui.Text(locales.SearchHistory()).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(p.faint), style.SingleLine(true), style.Padding(4, 8, 2, 8))
				for _, h := range a.settings.SearchHistory {
					option(h, h, func() {
						a.query.Set(h)
						a.search(h)
					})
				}
				ui.Box().Style(style.Height(0.5), style.Margin(4, 8), style.Background(popColors.edge))
				option("", locales.ClearSearchHistory(), a.clearSearchHistory)
			})
		}, ui.Placement{Side: ui.SideBottom, Align: style.Start, Offset: 6})
	})
}
