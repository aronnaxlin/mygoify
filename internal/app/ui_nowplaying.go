package app

import (
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygoify/internal/lyrics"
	"mygoify/internal/music"
	"mygoify/locales"
)

var white = style.RGB(255, 255, 255)

// npSpring is how Now Playing comes and goes.
var npSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 450 * time.Millisecond, Bounce: 0.08}}

// syncNPButtons keeps the window buttons light over Now Playing's dark
// backdrop, and as the theme over the pages (Windows).
func (a *app) syncNPButtons(open bool) {
	if open == a.npOpen {
		return
	}
	a.npOpen = open
	if a.win != nil {
		buttons := mygo.ThemeSystem
		if open {
			buttons = mygo.ThemeDark
		}
		a.win.SetWindowButtonsTheme(buttons)
	}
}

// nowPlayingLayer holds Now Playing over the whole window, rising into
// view as it opens and sinking away as it closes. The layer moves itself,
// staying on top all the way, rather than leaving as an exit transition
// would, under the rest of the window: that would show it going over the
// sidebar's material while the page above it hid it at once. Its pose
// moves it in frames that only paint, building nothing.
func (a *app) nowPlayingLayer(npOpen *ui.Memo[bool]) {
	initT := float32(0)
	if npOpen.Peek() {
		initT = 1
	}
	open := ui.NewAnimated(initT, npSpring)
	ui.Watch(npOpen.Get, func(on, prev bool) {
		a.syncNPButtons(on)
		if on == prev {
			return
		}
		target := float32(0)
		if on {
			target = 1
		}
		open.Animate(target, npSpring)
	})
	// What the page under it follows: once all open, it is not made.
	ui.Watch(open.Get, func(v, _ float32) { a.npT.Set(v) })

	visible := ui.NewMemo(func() bool {
		if a.ps.track.Get() == nil {
			return false
		}
		return npOpen.Get() || open.Get() > 0 || !open.Settled()
	})
	ui.Watch(visible.Get, func(vis, _ bool) {
		if !vis {
			a.queueAt, a.wallState.track = -1, ""
		}
	})

	layer := ui.Box().Key("now-playing-layer").Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		style.Invisible(func() bool { return !visible.Get() }),
		ui.LiveOpacity(func() float32 { return clamp01(open.Get()) }),
		ui.LivePose(func() style.Transform { return style.Transform{Y: 60 * (1 - open.Get())} }),
	).PassThrough(func() bool {
		// On its way out, the window under it takes the clicks.
		return !npOpen.Get()
	})
	layer.Children(func() {
		ui.Show(visible.Get, a.nowPlayingView)
	})
}

// nowPlayingView fills the window with what plays: its cover over a slow
// drift of its own colors, the controls, and lyrics that follow the song.
func (a *app) nowPlayingView() {
	ui.Watch(func() [2]any { return [2]any{a.ps.track.Get(), a.npPane.Get()} }, func(st, _ [2]any) {
		pane := st[1].(int)
		if pane != paneQueue {
			a.queueAt = -1
		}
		if pane != paneWall {
			a.wallState.track = ""
		}
	})

	artMemo := ui.NewMemo(func() *artwork {
		tr := a.ps.track.Get()
		if tr == nil {
			return nil
		}
		return a.art.watch(tr.Album.Images.URL(600), true)
	})
	shownArt := ui.NewMemo(func() *artwork {
		tr := a.ps.track.Get()
		art := artMemo.Get()
		// The colors stay the last song's while its cover loads, rather than
		// going gray between the two.
		shown := art
		if art == nil && tr != nil && len(tr.Album.Images) > 0 {
			shown = a.npArt
		}
		a.npArt = shown
		return shown
	})
	tintMemo := ui.NewMemo(func() style.Color {
		if shown := shownArt.Get(); shown != nil && !shown.failed {
			return shown.tint
		}
		return style.RGB(120, 120, 130)
	})
	accentFn := func() style.Color { return tintMemo.Get().Mix(white, 0.45) }

	// The pointer is over the view whenever it is in the window.
	pointerIn := ui.NewSignal(false)
	root := ui.Box().Key("now-playing").Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		style.Background(style.Hex("#0b0b0d")), style.TextColor(white),
	).OnHover(func(in bool) { pointerIn.Set(in) })

	root.Children(func() {
		a.backdrop(shownArt.Get, tintMemo.Get)
		// Over the backdrop, which is positioned too: positioned elements
		// paint over those in the flow.
		ui.Column().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).Children(func() {
			a.nowPlayingBody(artMemo.Get, tintMemo.Get, accentFn, pointerIn)
		})
	})
}

func (a *app) nowPlayingBody(artFn func() *artwork, tintFn, accentFn func() style.Color, pointerIn *ui.Signal[bool]) {
	size := ui.Current().Size()
	wFn := func() float32 { return size.Get().Width }
	hFn := func() float32 { return size.Get().Height }

	// The top strip drags the window; the chevron closes the view,
	// showing only while the pointer is in the window, as the pane tabs do.
	ui.Row().Style(style.Height(topBar()), style.Justify(style.Center), style.Align(style.Center)).DragWindow().Children(func() {
		reveal(ui.Box().Key("close-reveal"), pointerIn).Children(func() {
			iconButton(iconDown, 22, white.Alpha(0.7), locales.Close()).Key("close").OnClick(func() {
				a.nowPlaying.Set(false)
			})
		})
	})

	ui.DynamicOn(a.npPane.Get, func(pane int) {
		switch pane {
		case paneStage:
			// The stage takes the whole view: the lyrics are the show, the
			// controls a slim bar at the foot.
			reveal(npTabsRow(wFn), pointerIn).Children(func() {
				a.paneTabs()
				a.stageStyleButton()
			})
			a.stage(accentFn)
			ui.DynamicOn(a.ps.track.Get, func(tr *music.Track) {
				if tr != nil {
					a.stageBar(tr, artFn, accentFn)
				}
			})
			return
		case paneWall:
			// The wall takes the whole view too, under the song playing.
			a.wallPane(artFn, accentFn, pointerIn)
			return
		}
		a.npSplit(pane, artFn, tintFn, accentFn, pointerIn, wFn, hFn)
	})
}

// npSplit is Now Playing with the cover and the controls beside a pane:
// the lyrics or the queue.
func (a *app) npSplit(pane int, artFn func() *artwork, tintFn, accentFn func() style.Color, pointerIn *ui.Signal[bool], wFn, hFn func() float32) {
	coverSizeFn := func() float32 {
		side := float32(math.Min(float64(wFn())*0.36, 440))
		// The cover leaves room above it for the tabs, starting as far
		// under them as the wall's song does.
		return min(side, hFn()-436)
	}
	// The column is as wide as the cover, for the cover, what plays and
	// the tabs over it to start at one edge, but wide enough for the
	// controls.
	sideFn := func() float32 { return max(coverSizeFn(), 280) }

	reveal(npTabsRow(wFn), pointerIn).Children(a.paneTabs)

	// A song with no lyrics shows no pane of them: the cover and the
	// controls move to the middle.
	alone := ui.NewMemo(func() bool {
		a.lyricsRev.Get()
		a.ps.track.Get()
		return pane == paneLyrics && a.lyricsNone()
	})
	shift := ui.AnimateTo(func() float32 {
		if alone.Get() {
			return max(0, (wFn()-2*npSideX(wFn())-sideFn())/2)
		}
		return 0
	}, ui.Animation{Spring: ui.SpringOptions{Duration: 500 * time.Millisecond}})

	ui.Row().Key("np-body").Style(
		style.Grow(1),
		style.PaddingBottom(44),
		style.PaddingLeft(func() float32 { return npSideX(wFn()) + shift.Get() }),
		style.PaddingRight(func() float32 { return npSideX(wFn()) }),
		style.Gap(72),
		style.Align(style.Stretch),
	).Children(func() {
		ui.Column().Style(style.Width(func() style.Length { return style.Length(sideFn()) })).Children(func() {
			// The column sits in the middle of its room, but never closer
			// to the tabs than npCoverTop.
			ui.Box().Key("over-cover").Style(style.Grow(1), style.Basis(0), style.MinHeight(npCoverTop))
			ui.Box().Key("cover").Style(
				style.Width(func() style.Length { return style.Length(coverSizeFn()) }),
				style.Height(func() style.Length { return style.Length(coverSizeFn()) }),
				style.AlignSelf(style.Start),
			).Children(func() {
				a.npCover(artFn, coverSizeFn, tintFn)
			})

			ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Margin(36, 0, 18, 0)).Children(func() {
				ui.DynamicOn(a.ps.track.Get, func(tr *music.Track) {
					if tr == nil {
						return
					}
					ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
						ui.Text(tr.Name).Style(style.FontSize(22), style.FontWeight(700), style.LetterSpacing(-0.3), style.SingleLine(true))
						a.artistLinks(tr, white.Alpha(0.6), white, true).Style(style.FontSize(15), style.SingleLine(true))
					})
					a.likeButton(tr, 22, white.Alpha(0.7)).Key("like")
					a.songMenu(tr, 22, white.Alpha(0.7)).Key("more").Style(style.Margin(0, -8, 0, 0))
				})
			})

			a.scrubber(&a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 16, func() style.Color {
				return accentFn().Mix(white, 0.35)
			}).Key("np-scrub")
			ui.Row().Style(style.Height(16), style.Align(style.Center)).Children(func() {
				ui.Text(func() string { return clock(a.ps.pos.Get()) }).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.5)))
				ui.Spacer()
				ui.Text(func() string {
					if a.ps.loading.Get() {
						return locales.Buffering()
					}
					return "-" + clock(a.ps.dur.Get()-a.ps.pos.Get())
				}).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.5)))
			})
			ui.Box().Style(style.Margin(14, 0, 18, 0)).Children(func() {
				a.transportDyn(white, white.Alpha(0.45), accentFn, 28)
			})
			ui.Row().Style(style.Justify(style.Center)).Children(func() {
				a.volumeSlider(white.Alpha(0.7), white.Alpha(0.18), 180)
			})
			ui.Box().Key("under-controls").Style(style.Grow(1), style.Basis(0))
		})

		ui.Show(func() bool { return !alone.Get() }, func() {
			ui.Column().Key("pane").Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				// The pane starts where the cover does as tall as its room,
				// below the tabs, which start level with the pane's top:
				// they come and go with the pointer, so they sit out of the
				// flow, never over it.
				ui.Box().Style(style.Height(npCoverTop))
				if pane == paneQueue {
					// The queue stays as it is from one song to the next.
					a.queuePane()
					return
				}
				ui.DynamicOn(a.ps.track.Get, func(tr *music.Track) {
					if tr != nil {
						a.lyricsPane(tr)
					}
				})
			})
		})
	})
}

// npMaxWidth is how wide the cover and the pane beside it go, at most.
const npMaxWidth = 1280

// npSideX is how far in from the sides of a view w wide the cover and the
// pane beside it are: in a wide window they keep together in the middle,
// rather than the pane taking all the width the cover leaves.
func npSideX(w float32) float32 {
	return max(72, (w-npMaxWidth)/2)
}

// npTabsHeight is how tall the row of Now Playing's tabs is, for what is
// under it to start below it.
const npTabsHeight = 28

// npCoverTop is how far under the strip along the top Now Playing's cover
// starts, at the least, and the pane beside it: clear of the tabs over
// them.
const npCoverTop = npTabsHeight + 22

// npTabsRow is the row of Now Playing's tabs, in the same place for every
// pane, so that they stay put going from one to another: at the top, level
// with the cover's left.
func npTabsRow(wFn func() float32) ui.Element {
	return ui.Row().Key("tabs").Style(
		style.Position(style.Absolute),
		style.Top(topBar()),
		style.Left(func() style.Length { return style.Length(npSideX(wFn())) }),
		style.Height(npTabsHeight),
		style.Gap(6),
		style.Align(style.Center),
	)
}

// reveal fades e in while the pointer is in the window, and out when it
// leaves.
func reveal(e ui.Element, shown *ui.Signal[bool]) ui.Element {
	op := ui.AnimateTo(func() float32 {
		if shown.Get() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 200 * time.Millisecond, NonMotion: true})
	return e.Style(ui.LiveOpacity(op))
}

// lyricsPaneChosen is the pane of lyrics the listener chose last: what
// the app starts on, before the player is made.
func (a *app) lyricsPaneChosen() int {
	if a.settings.LyricsStage {
		return paneStage
	}
	return paneLyrics
}

// The panes of Now Playing.
const (
	paneLyrics = iota
	paneQueue
	paneStage
	paneWall
)

// npTab is a tab of Now Playing: its pane, and what it says.
type npTab struct {
	pane  int
	label string
}

// npTabs returns the tabs of Now Playing, in order: ⌘1 chooses the first,
// ⌘2 the second, and on.
func (a *app) npTabs() []npTab {
	return []npTab{
		{paneLyrics, locales.TabLyrics()},
		{paneStage, locales.TabStage()},
		{paneQueue, locales.TabQueue()},
		{paneWall, locales.TabWall()},
	}
}

func (a *app) paneTabs() {
	for _, t := range a.npTabs() {
		a.paneTab(t.pane, t.label)
	}
}

// choosePane shows pane i in Now Playing, remembering lyrics or the stage,
// whichever was chosen, for the next song.
func (a *app) choosePane(i int) {
	a.npPane.Set(i)
	if (i == paneLyrics || i == paneStage) && a.settings.LyricsStage != (i == paneStage) {
		a.settings.LyricsStage = i == paneStage
		a.settings.save()
		bump(a.settingsRev)
	}
}

// stageBar is the slim bar along the foot of the stage: what plays, where
// it is, and the controls.
func (a *app) stageBar(tr *music.Track, artFn func() *artwork, accentFn func() style.Color) {
	ui.Column().Style(style.Padding(0, 48, 28, 48), style.Gap(10)).Children(func() {
		a.scrubber(&a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 14, func() style.Color {
			return accentFn().Mix(white, 0.35)
		}).Key("stage-scrub")
		ui.Row().Style(style.Gap(14), style.Align(style.Center)).Children(func() {
			ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(12), style.Align(style.Center)).Children(func() {
				bmpMemo := ui.NewMemo(func() *ui.Bitmap { return bitmap(artFn()) })
				ui.Show(func() bool { return bmpMemo.Get() != nil }, func() {
					ui.Box().Key(tr.ID).Style(style.Width(44), style.Height(44)).Children(func() {
						ui.Image(func() ui.ImageSource { return bmpMemo.Get() }).Fit(ui.Cover).Style(
							style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
							style.Radius(8),
						)
					})
				})
				ui.Column().Style(style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
					ui.Text(tr.Name).Style(style.FontSize(14), style.FontWeight(700), style.SingleLine(true))
					a.artistLinks(tr, white.Alpha(0.55), white).Style(style.FontSize(12), style.SingleLine(true))
				})
				a.likeButton(tr, 17, white.Alpha(0.6)).Key("like")
				a.songMenu(tr, 17, white.Alpha(0.6)).Key("more").Style(style.Margin(0, 0, 0, -10))
			})
			a.transport(white, white.Alpha(0.45), white, 22)
			ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Justify(style.End)).Children(func() {
				ui.Text(func() string {
					return clock(a.ps.pos.Get()) + " / " + clock(a.ps.dur.Get())
				}).Style(style.FontSize(11.5), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.5)))
			})
		})
	})
}

func (a *app) paneTab(i int, label string) {
	active := ui.NewMemo(func() bool { return a.npPane.Get() == i })
	b := ui.ButtonBase().Key(i).Style(
		style.Padding(6, 14), style.Radius(999),
		style.Background(func() style.Color {
			if active.Get() {
				return white.Alpha(0.14)
			}
			return style.Transparent
		}),
		style.Hover(style.Background(white.Alpha(0.06))),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true}),
	).FocusRing(false).Label(label)
	b.Children(func() {
		ui.Text(label).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(func() style.Color {
			if active.Get() {
				return white
			}
			return white.Alpha(0.55)
		}))
	})
	b.OnClick(func() { a.choosePane(i) })
}

// watchTimedIndex tracks the line of linesFn being sung, waking only when
// playback reaches the next line, or on a seek or a pause.
func (a *app) watchTimedIndex(linesFn func() []lyrics.Line, adjust func(lines []lyrics.Line, pos time.Duration, i int) int) *ui.Signal[int] {
	c := ui.Current()
	pl := a.pl
	eval := func(lines []lyrics.Line, pos time.Duration) (int, int) {
		raw := lyrics.Index(lines, pos)
		shown := raw
		if adjust != nil {
			shown = adjust(lines, pos, raw)
		}
		return raw, shown
	}
	_, initShown := eval(ui.Untrack(linesFn), pl.Position())
	cur := ui.NewSignal(initShown).OwnedWrite()
	tick := ui.NewSignal(0).OwnedWrite()

	type snap struct {
		n       int
		playing bool
		pos     time.Duration
		tick    int
	}
	ui.Watch(func() snap {
		return snap{
			n:       len(linesFn()),
			playing: a.ps.playing.Get(),
			pos:     a.ps.pos.Get(),
			tick:    tick.Get(),
		}
	}, func(st, _ snap) {
		lines := ui.Untrack(linesFn)
		pos := pl.Position()
		raw, shown := eval(lines, pos)
		cur.Set(shown)
		if st.playing && raw+1 < len(lines) {
			wait := max(time.Millisecond, lines[raw+1].At-pos+20*time.Millisecond)
			cancel := c.After(wait, func() {
				tick.Set(tick.Peek() + 1)
			})
			ui.OnCleanup(cancel)
		}
	})
	return cur
}

func (a *app) lyricsPane(tr *music.Track) {
	size := ui.Current().Size()
	linesFn := func() []lyrics.Line {
		a.lyricsRev.Get()
		l, _ := a.currentLyrics()
		return l
	}
	// Without lines, it is loading them: a song with none shows no pane
	// (npSplit).
	has := ui.NewMemo(func() bool { return len(linesFn()) > 0 })
	ui.DynamicOn(has.Get, func(has bool) {
		if !has {
			ui.Column().Style(style.Grow(1)).Children(func() { lyricsSkeleton(npShimmer()) })
			return
		}
		if a.lyricTrack != tr.ID {
			a.lyricTrack, a.lyricAt = tr.ID, -2
			a.lyricScroll.ScrollTo(0, 0)
		}
		cur := a.watchTimedIndex(linesFn, nil)
		scroll := ui.ScrollView().Key("lyrics").Style(
			style.Grow(1),
			style.PaddingRight(8),
			style.PaddingBottom(func() float32 { return size.Get().Height * 0.5 }),
		).TrackScroll(a.lyricScroll)
		a.timedLines(scroll, linesFn, cur.Get, linesStyle{size: 30, weight: 800, lineHeight: 1.25}, nil)
	})
}

// linesStyle is how timedLines sets its lines: the size, weight and
// leading of their type.
type linesStyle struct {
	size       float32
	weight     int
	lineHeight float32
}

// timedLines fills scroll with lines that follow the track playing: the
// line at cur lit, and brought to a third of the way down once it changes,
// but none with cur -1 before the first; a click on one seeks to it. foot,
// if set, follows the lines.
func (a *app) timedLines(scroll ui.Element, linesFn func() []lyrics.Line, curFn func() int, st linesStyle, foot func()) {
	c := ui.Current()
	pl := a.pl
	lineEls := map[int]ui.Element{}
	translate := showsTranslation()

	indices := ui.NewMemoFunc(func() []int {
		n := len(linesFn())
		out := make([]int, n)
		for i := range n {
			out[i] = i
		}
		return out
	}, slices.Equal)

	// The line sung is brought to a third of the way down as it changes.
	scrollToCur := func(cur int) bool {
		box := scroll.Bounds()
		if box.H <= 0 {
			return false
		}
		target := float32(0)
		if cur >= 0 {
			el, ok := lineEls[cur]
			if !ok || !el.Valid() {
				return false
			}
			lb := el.LayoutBounds()
			if lb.H <= 0 {
				return false
			}
			y := ui.Untrack(a.lyricScroll.Y)
			target = lb.Y - box.Y + y - box.H*0.3
		}
		maxY := ui.Untrack(a.lyricScroll.MaxY)
		target = min(max(0, target), maxY)
		a.lyricAt = cur
		a.lyricScroll.ScrollTo(0, target, ui.Smooth)
		return true
	}

	type at struct{ cur, n int }
	ui.Watch(func() at { return at{curFn(), len(linesFn())} }, func(s, _ at) {
		if s.cur == a.lyricAt && a.lyricAt != -2 {
			return
		}
		if !scrollToCur(s.cur) {
			// Not laid out yet: once more on the next frame.
			loop := ui.OnFrame(func(ui.Frame) bool { return !scrollToCur(s.cur) })
			ui.OnCleanup(loop.Stop)
		}
	})

	scroll.Children(func() {
		ui.Column().Style(style.Gap(6)).Children(func() {
			ui.For(indices, func(i int) int { return i }, func(i int) {
				lines := ui.Untrack(linesFn)
				if i >= len(lines) {
					return
				}
				l := lines[i]
				hovered := ui.NewSignal(false)
				on := ui.NewMemo(func() bool { return curFn() == i })

				scale := ui.AnimateTo(func() float32 {
					if on.Get() {
						return 1
					}
					return 0.94
				}, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.1}})

				alpha := ui.AnimateTo(func() float32 {
					switch {
					case on.Get():
						return 1
					case hovered.Get():
						return 0.55
					}
					return 0.28
				}, ui.Animation{Duration: 380 * time.Millisecond, NonMotion: true})

				line := ui.ButtonBase().Key(i).Style(
					style.Direction(style.Vertical), style.Align(style.Start),
					style.Padding(10, 12), style.Radius(12), style.Gap(6),
					style.Hover(style.Background(white.Alpha(0.06))),
					style.Origin(0, 0.5),
					ui.LivePose(ui.AnimatedPose{Scale: scale}),
				).FocusRing(false).Label(l.Text).OnHover(func(in bool) { hovered.Set(in) })
				lineEls[i] = line
				ui.OnCleanup(func() { delete(lineEls, i) })

				text := func() {
					ui.Text(l.Text).Style(style.FontSize(st.size), style.FontWeight(style.Weight(st.weight)), style.LineHeight(st.lineHeight), style.LetterSpacing(-0.4), style.TextColor(white))
				}
				line.Children(func() {
					ui.Column().Style(style.Align(style.Start), style.Gap(6), ui.LiveOpacity(alpha)).Children(func() {
						if len(l.Words) == 0 {
							text()
						} else {
							ui.Show(on.Get, func() {
								// The line sung lights up word by word as it is sung.
								wpos := ui.NewSignal(pl.Position()).OwnedWrite()
								wtick := ui.NewSignal(0).OwnedWrite()
								type ws struct {
									playing bool
									pos     time.Duration
									tick    int
								}
								ui.Watch(func() ws {
									return ws{a.ps.playing.Get(), a.ps.pos.Get(), wtick.Get()}
								}, func(s, _ ws) {
									wpos.Set(pl.Position())
									if s.playing {
										// Words brighten smoothly enough at 25 frames a second.
										cancel := c.After(40*time.Millisecond, func() {
											wtick.Set(wtick.Peek() + 1)
										})
										ui.OnCleanup(cancel)
									}
								})
								ui.RichText(func() {
									for wi, w := range l.Words {
										ui.Text(w.Text).Key(wi).Style(style.TextColor(func() style.Color {
											lit := clamp01(float32((wpos.Get() - w.Start).Seconds() / max(0.05, (w.End-w.Start).Seconds())))
											return white.Alpha(0.38 + 0.62*lit)
										}))
									}
								}).Key("words").Style(style.FontSize(st.size), style.FontWeight(style.Weight(st.weight)), style.LineHeight(st.lineHeight), style.LetterSpacing(-0.4))
							}, text)
						}
						if l.Translation != "" && translate {
							ui.Text(l.Translation).Style(style.FontSize(17), style.FontWeight(600), style.TextColor(white.Alpha(0.7)))
						}
					})
				})
				line.OnClick(func() { pl.Seek(l.At) })
			})
		})
		if foot != nil {
			foot()
		}
	})
}

// queuePane lists the whole queue in play order, the track playing marked
// among the others: a click plays one there, and the list stays as it is.
func (a *app) queuePane() {
	pl := a.pl
	orderMemo := ui.NewMemoFunc(func() []int {
		a.ps.queueRev.Get()
		order, _ := pl.PlayOrder()
		return slices.Clone(order)
	}, slices.Equal)
	atMemo := ui.NewMemo(func() int {
		a.ps.queueRev.Get()
		a.ps.track.Get()
		_, at := pl.PlayOrder()
		return at
	})

	list := ui.List(orderMemo, func(i int) int { return i }, func(i int, r ui.ListRow) {
		q := pl.Queue()
		if i < 0 || i >= len(q) {
			return
		}
		tr := &q[i]
		playing := ui.NewMemo(func() bool {
			at := atMemo.Get()
			order := orderMemo.Get()
			return at >= 0 && at < len(order) && order[at] == i
		})
		row := ui.ButtonBase().Key(i).Style(
			style.Height(58), style.Padding(0, 10, 0, 10), style.Gap(14), style.Radius(12), style.Align(style.Center),
			style.Dynamic(func() style.Attr {
				if playing.Get() {
					return style.Of(
						style.Background(white.Alpha(0.12)),
						style.Hover(style.Background(white.Alpha(0.12))),
					)
				}
				return style.Of(
					style.Background(style.Transparent),
					style.Hover(style.Background(white.Alpha(0.08))),
				)
			}),
		).FocusRing(false).Label(tr.Name).ContextMenu(a.songItems(tr, ""))
		if !tr.Playable() {
			row.Style(style.Opacity(0.4))
		}
		row.Children(func() {
			a.cover(tr.Album.Images, 96, 42, 7)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
				ui.Text(tr.Name).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true))
				a.artistLinks(tr, white.Alpha(0.55), white).Style(style.FontSize(12.5), style.SingleLine(true))
			})
			ui.Text(clock(tr.Length())).Style(style.FontSize(12), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.4)))
		})
		row.OnClick(func() {
			if tr.Playable() && !playing.Peek() {
				pl.Jump(i)
			}
		})
	}).RowHeight(60).Style(style.Grow(1), style.Padding(8, 0, 40, 0), style.Gap(2))
	list.Element.Key("queue")

	// Opened, it shows the track playing at its top; after, it follows it
	// as little as keeps it in view.
	ui.Watch(atMemo.Get, func(at, _ int) {
		if at < 0 || at == a.queueAt {
			return
		}
		if a.queueAt < 0 {
			list.ScrollTo(at, style.Start)
		} else {
			list.Reveal(at, 0, 58)
		}
		a.queueAt = at
	})
}
