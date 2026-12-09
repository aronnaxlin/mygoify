package app

import (
	"fmt"
	"hash/fnv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygoify/internal/music"
	"mygoify/internal/playback"
	"mygoify/locales"
)

// palette holds the app's colors, for the light and the dark appearance.
type palette struct {
	dark      bool
	bg        style.Color // the content's background
	sidebar   style.Color // under the sidebar where no material shows
	text      style.Color
	muted     style.Color
	faint     style.Color
	hairline  style.Color
	hover     style.Color
	press     style.Color
	accent    style.Color
	onAccent  style.Color
	danger    style.Color // the button that confirms what can't be undone
	cardShade style.Color
	subtle    style.Color // hover.Over(bg), for secondary pill buttons
}

var lightPalette = palette{
	bg:        style.Hex("#ffffff"),
	sidebar:   style.Hex("#f4f4f6"),
	text:      style.Hex("#1d1d1f"),
	muted:     style.RGBA(60, 60, 67, 0.62),
	faint:     style.RGBA(60, 60, 67, 0.32),
	hairline:  style.RGBA(0, 0, 0, 0.07),
	hover:     style.RGBA(0, 0, 0, 0.04),
	press:     style.RGBA(0, 0, 0, 0.08),
	accent:    style.Hex("#1db954"),
	onAccent:  style.Hex("#121212"),
	danger:    style.Hex("#ff3b30"),
	cardShade: style.RGBA(0, 0, 0, 0.16),
	subtle:    style.RGBA(0, 0, 0, 0.04).Over(style.Hex("#ffffff")),
}

var darkPalette = palette{
	dark:      true,
	bg:        style.Hex("#141416"),
	sidebar:   style.Hex("#1c1c1f"),
	text:      style.Hex("#f5f5f7"),
	muted:     style.RGBA(235, 235, 245, 0.56),
	faint:     style.RGBA(235, 235, 245, 0.3),
	hairline:  style.RGBA(255, 255, 255, 0.07),
	hover:     style.RGBA(255, 255, 255, 0.06),
	press:     style.RGBA(255, 255, 255, 0.1),
	accent:    style.Hex("#1db954"),
	onAccent:  style.Hex("#121212"),
	danger:    style.Hex("#ff453a"),
	cardShade: style.RGBA(0, 0, 0, 0.45),
	subtle:    style.RGBA(255, 255, 255, 0.06).Over(style.Hex("#141416")),
}

// appPalette resolves to lightPalette or darkPalette at paint time, so styles
// follow theme changes without bindings.
var appPalette = palette{
	bg:        style.LightDark(lightPalette.bg, darkPalette.bg),
	sidebar:   style.LightDark(lightPalette.sidebar, darkPalette.sidebar),
	text:      style.LightDark(lightPalette.text, darkPalette.text),
	muted:     style.LightDark(lightPalette.muted, darkPalette.muted),
	faint:     style.LightDark(lightPalette.faint, darkPalette.faint),
	hairline:  style.LightDark(lightPalette.hairline, darkPalette.hairline),
	hover:     style.LightDark(lightPalette.hover, darkPalette.hover),
	press:     style.LightDark(lightPalette.press, darkPalette.press),
	accent:    style.LightDark(lightPalette.accent, darkPalette.accent),
	onAccent:  style.Hex("#121212"),
	danger:    style.LightDark(lightPalette.danger, darkPalette.danger),
	cardShade: style.LightDark(lightPalette.cardShade, darkPalette.cardShade),
	subtle:    style.LightDark(lightPalette.subtle, darkPalette.subtle),
}

var (
	pillAccentHover = style.LightDark(
		lightPalette.accent.Mix(style.RGB(255, 255, 255), 0.12),
		darkPalette.accent.Mix(style.RGB(255, 255, 255), 0.12),
	)
	pillSubtleHover = style.LightDark(
		lightPalette.subtle.Mix(style.RGB(255, 255, 255), 0.12),
		darkPalette.subtle.Mix(style.RGB(255, 255, 255), 0.12),
	)
)

// useAccent makes the app's accent the theme's, with its hover and press: left
// alone, those stay MyGo's blue, which primary buttons turned under the pointer.
// They go darker in light mode; in dark mode hover goes lighter, as MyGo's do.
func useAccent(t *ui.Theme, p palette) {
	black, white := style.Hex("#000000"), style.Hex("#ffffff")
	t.Accent, t.AccentText = p.accent, p.onAccent
	t.AccentHover, t.AccentPressed = p.accent.MixOklab(black, 0.1), p.accent.MixOklab(black, 0.2)
	if p.dark {
		t.AccentHover, t.AccentPressed = p.accent.MixOklab(white, 0.15), p.accent.MixOklab(black, 0.15)
	}
}

func appThemes() (light, dark *ui.Theme) {
	light = ui.LightTheme()
	useAccent(light, lightPalette)
	light.Selection = lightPalette.accent.Alpha(0.3)
	dark = ui.DarkTheme()
	useAccent(dark, darkPalette)
	dark.Selection = darkPalette.accent.Alpha(0.3)
	return light, dark
}

var (
	roundBtnTransition = ui.Animate(&ui.Transition{Animation: ui.Snappy, Colors: true, Pose: true})
	pillBtnTransition  = ui.Animate(&ui.Transition{Animation: ui.Snappy, Colors: true, Pose: true})
	hoverColor120      = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true})
	hoverColor100      = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 100 * time.Millisecond}, Colors: true})
)

// iconButton is a borderless button showing an icon, which a soft circle
// marks under the pointer and which gives a little as it is pressed.
func iconButton(icon *ui.SVG, size float32, color style.Color, label string) ui.Element {
	b := roundButton(size, color, label)
	b.Children(func() { ui.Icon(icon).Style(style.Width(size), style.Height(size)) })
	return b
}

// iconButtonDyn is an iconButton whose icon, color, and label follow functions.
func iconButtonDyn(icon func() *ui.SVG, size float32, color func() style.Color, label func() string) ui.Element {
	b := ui.ButtonBase().Style(
		style.Width(size+16), style.Height(size+16),
		style.Align(style.Center), style.Justify(style.Center),
		style.Radius(999),
		style.TextColor(color),
		style.Background(style.Transparent),
		style.Hover(style.Background(style.RGBA(128, 128, 128, 0.14))),
		style.Pressed(style.Scale(0.88)),
		roundBtnTransition,
	).Label(label)
	b.Children(func() { ui.Icon(icon).Style(style.Width(size), style.Height(size)) })
	return b
}

// playButton is the icon button that plays and pauses, its icon turning
// from one into the other.
func playButton(playing func() bool, size float32, color style.Color) ui.Element {
	b := roundButton(size, color, locales.PlayPause())
	b.Children(func() { playPause(playing, size) })
	return b
}

// playPause draws the icon of a button that plays and pauses: as it
// goes from one to the other, the icon going shrinks and fades as the one
// coming grows in, with a little spring.
func playPause(playing func() bool, size float32) {
	v := ui.AnimateTo(func() float32 {
		if playing() {
			return 1
		}
		return 0
	}, ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.3}})
	ui.Box().Style(style.Width(size), style.Height(size)).Children(func() {
		ui.Icon(iconPlay).Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0),
			style.Width(size), style.Height(size),
			ui.LiveOpacity(func() float32 {
				shown := 1 - v.Get()
				if shown <= 0.01 {
					return 0
				}
				return min(shown, 1)
			}),
			ui.LivePose(func() style.Transform {
				sc := 0.4 + 0.6*(1-v.Get())
				return style.Transform{Scale: sc}
			}),
		)
		ui.Icon(iconPause).Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0),
			style.Width(size), style.Height(size),
			ui.LiveOpacity(func() float32 {
				shown := v.Get()
				if shown <= 0.01 {
					return 0
				}
				return min(shown, 1)
			}),
			ui.LivePose(func() style.Transform {
				sc := 0.4 + 0.6*v.Get()
				return style.Transform{Scale: sc}
			}),
		)
	})
}

// roundButton is the button of iconButton, without its icon.
func roundButton(size float32, color style.Color, label string) ui.Element {
	return ui.ButtonBase().Style(
		style.Width(size+16), style.Height(size+16),
		style.Align(style.Center), style.Justify(style.Center),
		style.Radius(999),
		style.TextColor(color),
		style.Background(style.Transparent),
		style.Hover(style.Background(style.RGBA(128, 128, 128, 0.14))),
		style.Pressed(style.Scale(0.88)),
		roundBtnTransition,
	).Label(label)
}

func pillHoverColor(bg style.Color) style.Color {
	switch bg {
	case appPalette.accent:
		return pillAccentHover
	case appPalette.subtle:
		return pillSubtleHover
	default:
		return bg.Mix(style.RGB(255, 255, 255), 0.12)
	}
}

// pillButton is a rounded button with an icon and a label.
func pillButton(icon *ui.SVG, label string, bg, fg style.Color) ui.Element {
	b := ui.ButtonBase().Style(
		style.Height(36), style.Padding(0, 18, 0, 18), style.Gap(8),
		style.Radius(999), style.Align(style.Center),
		style.TextColor(fg), style.Background(bg),
		style.Hover(style.Background(pillHoverColor(bg))),
		style.Pressed(style.Scale(0.96)),
		pillBtnTransition,
	)
	b.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(style.Width(14), style.Height(14))
		}
		ui.Text(label).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true))
	})
	return b
}

// pillButtonDyn is a pillButton whose icon and label can change reactively.
func pillButtonDyn(icon func() *ui.SVG, label func() string, bg, fg style.Color) ui.Element {
	b := ui.ButtonBase().Style(
		style.Height(36), style.Padding(0, 18, 0, 18), style.Gap(8),
		style.Radius(999), style.Align(style.Center),
		style.TextColor(fg), style.Background(bg),
		style.Hover(style.Background(pillHoverColor(bg))),
		style.Pressed(style.Scale(0.96)),
		pillBtnTransition,
	)
	b.Children(func() {
		if icon != nil {
			ui.Show(func() bool { return icon() != nil }, func() {
				ui.Icon(icon).Style(style.Width(14), style.Height(14))
			})
		}
		ui.Text(label).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true))
	})
	return b
}

// cover shows an artwork, or a placeholder of the same size while it loads.
func (a *app) cover(images music.Images, px int, size, radius float32) ui.Element {
	p := a.pal
	box := ui.Box().Style(
		style.Width(size), style.Height(size),
		style.Radius(radius),
		style.Align(style.Center), style.Justify(style.Center),
	)
	key := images.URL(px)
	if key == "" {
		box.Style(style.Background(p.hover)).Children(func() {
			ui.Icon(iconNote).Style(style.Width(size*0.3), style.Height(size*0.3), style.TextColor(p.faint))
		})
		return box
	}
	if art := a.art.get(key, false); art != nil {
		if art.bmp != nil {
			box.Children(func() {
				ui.Image(art.bmp).Fit(ui.Cover).Style(
					style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
					style.Radius(radius),
				)
			})
			return box
		}
		box.Style(style.Background(p.hover)).Children(func() {
			ui.Icon(iconNote).Style(style.Width(size*0.3), style.Height(size*0.3), style.TextColor(p.faint))
		})
		return box
	}
	// Still loading: subscribe to this cover's signal and fade in when ready.
	bmp := ui.NewMemo(func() *ui.Bitmap { return bitmap(a.art.watch(key, false)) })
	in := ui.AnimateTo(func() float32 {
		if bmp.Get() != nil {
			return 1
		}
		return 0
	}, artFade)
	showPlaceholder := ui.NewMemo(func() bool { return in.Get() < 1 })
	box.Style(style.Background(func() style.Color {
		if showPlaceholder.Get() {
			return p.hover
		}
		return style.Transparent
	})).Children(func() {
		ui.Show(showPlaceholder, func() {
			ui.Icon(iconNote).Style(
				style.Width(size*0.3), style.Height(size*0.3),
				style.TextColor(p.faint),
				ui.LiveOpacity(func() float32 { return 1 - in.Get() }),
			)
		})
		ui.Show(func() bool { return bmp.Get() != nil }, func() {
			ui.Image(func() ui.ImageSource { return bmp.Get() }).Fit(ui.Cover).Style(
				style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
				style.Radius(radius),
				ui.LiveOpacity(in),
			)
		})
	})
	return box
}

// bitmap returns the cover of art, nil while it loads.
func bitmap(art *artwork) *ui.Bitmap {
	if art == nil {
		return nil
	}
	return art.bmp
}

// backdrop returns the blurred cover of art, nil while it loads.
func backdrop(art *artwork) *ui.Bitmap {
	if art == nil {
		return nil
	}
	return art.backdrop
}

// artFade is how an artwork fades in over its placeholder.
var artFade = ui.Animation{Duration: 320 * time.Millisecond}

// artImage fills its parent with bmp, its corners rounded by radius, fading in
// via in (or shown directly if in is nil).
func artImage(bmp *ui.Bitmap, radius float32) {
	if bmp == nil {
		return
	}
	ui.Image(bmp).Fit(ui.Cover).Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		style.Radius(radius),
	)
}

// clock formats a duration as minutes and seconds.
func clock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d.Round(time.Second) / time.Second)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// greeting returns what to say at this hour.
func greeting(now time.Time) string {
	switch h := now.Hour(); {
	case h < 5:
		return locales.GreetingLateNight()
	case h < 11:
		return locales.GreetingMorning()
	case h < 13:
		return locales.GreetingNoon()
	case h < 18:
		return locales.GreetingAfternoon()
	default:
		return locales.GreetingEvening()
	}
}

// bars draws n bars of an equalizer in r, from the levels of what plays,
// smoothed in st between frames; idle bars rest low.
type barState struct {
	h    [playback.Bands]float32
	last time.Time
}

func (st *barState) step(now time.Time, target [playback.Bands]float32, live bool) {
	dt := float32(now.Sub(st.last).Seconds())
	if st.last.IsZero() || dt > 0.2 {
		dt = 0.016
	}
	st.last = now
	for i := range st.h {
		tg := target[i]
		if !live {
			tg = 0
		}
		k := float32(18) // rises fast
		if tg < st.h[i] {
			k = 6 // falls slowly
		}
		st.h[i] += (tg - st.h[i]) * min(1, k*dt)
	}
}

// group returns the mean of bands [from, to).
func (st *barState) group(from, to int) float32 {
	var s float32
	for i := from; i < to; i++ {
		s += st.h[i]
	}
	return s / float32(to-from)
}

func drawBars(p *ui.Painter, r ui.Rect, st *barState, n int, color style.Color, minH float32) {
	gap := r.W / float32(n) * 0.38
	w := (r.W - gap*float32(n-1)) / float32(n)
	per := playback.Bands / n
	for i := range n {
		// Shape the response: low bands are loud already.
		v := st.group(i*per, (i+1)*per)
		v = v * v * 1.15
		h := max(minH, min(r.H, r.H*v))
		x := r.X + float32(i)*(w+gap)
		p.Fill(ui.Rect{X: x, Y: r.Y + (r.H-h)/2, W: w, H: h}, color, w/2)
	}
}

var (
	segTrack   = style.LightDark(style.RGBA(0, 0, 0, 0.06), style.RGBA(255, 255, 255, 0.08))
	segCapsule = style.LightDark(style.RGB(255, 255, 255), style.RGBA(255, 255, 255, 0.24))
	segDivider = style.LightDark(style.RGBA(0, 0, 0, 0.13), style.RGBA(255, 255, 255, 0.13))
)

// segmented is a segmented control as AppKit draws one: segments of one
// width in a small gray track, divided by hairlines, the one chosen raised
// on a capsule that slides to the next as it changes.
func segmented(selected *ui.Signal[int], onChange func(int), labels ...string) {
	const height, inset, radius = 24, 2, 6
	width := float32(0)
	for _, l := range labels {
		w := ui.ShapeText(l, style.FontSize(13), 0).Width
		width = max(width, w+26)
	}
	parts := ui.SegmentedBase(selected)
	at := ui.AnimateTo(func() float32 { return float32(selected.Get()) }, ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.08}})
	n := len(labels)
	parts.Group.Style(
		style.Height(height), style.Padding(inset), style.Radius(radius), style.Background(segTrack),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		pos := at.Peek()
		dark := p.Theme().Dark
		divider := p.Theme().Resolve(segDivider)
		capsule := p.Theme().Resolve(segCapsule)
		// Hairlines between segments, but beside the capsule.
		for i := 1; i < n; i++ {
			if d := float32(i) - pos; d > -1 && d < 2 {
				continue
			}
			x := r.X + inset + float32(i)*width
			p.Fill(ui.Rect{X: x - 0.5, Y: r.Y + 6, W: 1, H: r.H - 12}, divider, 0)
		}
		pill := ui.Rect{X: r.X + inset + pos*width, Y: r.Y + inset, W: width, H: r.H - 2*inset}
		if !dark {
			p.Shadow(pill, radius-1, 0, 0.5, 1, 0, style.RGBA(0, 0, 0, 0.2))
			p.Shadow(pill, radius-1, 0, 1, 3, 0, style.RGBA(0, 0, 0, 0.06))
		}
		p.Fill(pill, capsule, radius-1)
	}).Children(func() {
		for _, l := range labels {
			seg := parts.Segment().Style(
				style.Width(width), style.Height(height-2*inset),
				style.Align(style.Center), style.Justify(style.Center),
				style.Radius(radius-1),
				style.Pressed(style.Background(segDivider)),
				style.Checked(style.Background(style.Transparent)),
			)
			seg.Children(func() {
				ui.Text(l).Style(style.FontSize(13), style.TextColor(style.Palette.Text), style.SingleLine(true))
			})
		}
	})
	ui.Effect(func() {
		at.Get()
		parts.Group.Repaint()
	})
	if onChange != nil {
		parts.Group.OnChange(func() {
			onChange(selected.Peek())
		})
	}
}

// paged is how a list loaded a page at a time is coming along.
type paged struct {
	loaded  bool // whether the first page came
	loading bool
	more    bool   // whether there is a page after those loaded
	err     string // why the last page didn't load
}

// pageFoot ends a list loaded a page at a time, asking next for the next
// page once it is within a screen of coming into view: where the last
// failed, it says so, with a button to try again.
func (a *app) pageFoot(pg func() paged, next func()) {
	foot := ui.Row().Key("foot").Style(style.Height(56), style.Gap(12), style.Align(style.Center), style.Justify(style.Center))
	foot.Children(func() {
		ui.Dynamic(func() {
			st := pg()
			switch {
			case st.loading:
				ui.Text(locales.Loading()).Style(style.FontSize(12.5), style.TextColor(a.pal.muted))
			case st.err != "":
				ui.Text(st.err).Style(style.FontSize(12.5), style.TextColor(a.pal.muted))
				ui.Button(locales.Retry()).Key("retry").OnClick(func() {
					next()
				})
			}
		})
	})
	inView := foot.InView(ui.InViewOptions{Margin: style.Pad(800, 0, 800, 0)})
	ui.Watch(func() bool {
		st := pg()
		return inView.Get() && st.more && !st.loading && st.err == ""
	}, func(want, _ bool) {
		if want {
			next()
		}
	})
}

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// avatar shows a round picture of someone, size across, empty until it
// loads. Of someone Spotify has no picture of, it shows the initial of
// their name, on a color of their own, as Spotify's apps do: the account
// showed as a gray circle.
func (a *app) avatar(im music.Images, size float32, empty style.Color, name string) {
	box := ui.Box().Style(style.Width(size), style.Height(size), style.Radius(size/2), style.NoShrink(true))
	if r, _ := utf8.DecodeRuneInString(name); len(im) == 0 && name != "" {
		h := fnv.New32a()
		h.Write([]byte(name))
		box.Style(style.Background(avatarColors[h.Sum32()%uint32(len(avatarColors))]), style.Align(style.Center), style.Justify(style.Center))
		box.Children(func() {
			ui.Text(strings.ToUpper(string(r))).Style(style.FontSize(size*0.46), style.FontWeight(700), style.TextColor(style.RGB(255, 255, 255)))
		})
		return
	}
	key := im.URL(int(size * 3))
	bmp := ui.NewMemo(func() *ui.Bitmap { return bitmap(a.art.watch(key, false)) })
	in := ui.AnimateTo(func() float32 {
		if bmp.Get() != nil {
			return 1
		}
		return 0
	}, artFade)
	box.Style(style.Background(func() style.Color {
		if in.Get() < 1 {
			return empty
		}
		return style.Transparent
	})).Children(func() {
		ui.Show(func() bool { return bmp.Get() != nil }, func() {
			ui.Image(func() ui.ImageSource { return bmp.Get() }).Fit(ui.Cover).Style(
				style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
				style.Radius(size/2),
				ui.LiveOpacity(in),
			)
		})
	})
}

// avatarColors are what an avatar without a picture is filled with.
var avatarColors = []style.Color{
	style.RGB(232, 17, 91), style.RGB(39, 133, 106), style.RGB(80, 55, 155),
	style.RGB(225, 51, 0), style.RGB(30, 110, 160), style.RGB(175, 40, 150),
}

// relativeTime says when t was: in minutes or hours while recent, then by
// the day.
func relativeTime(t, now time.Time) string {
	d := now.Sub(t)
	y1, m1, d1 := t.Date()
	y2, m2, d2 := now.Date()
	switch {
	case d < time.Minute:
		return locales.JustNow()
	case d < time.Hour:
		return locales.MinutesAgo(int(d / time.Minute))
	case y1 == y2 && m1 == m2 && d1 == d2:
		return t.Format("15:04")
	case now.AddDate(0, 0, -1).Format("20060102") == t.Format("20060102"):
		return locales.YesterdayTime(t.Format("15:04"))
	case y1 == y2:
		return locales.DateMonthDay(t)
	default:
		return dateText(t)
	}
}

// dateText says t's day, as the app writes dates.
func dateText(t time.Time) string {
	return locales.DateYearMonthDay(t)
}
