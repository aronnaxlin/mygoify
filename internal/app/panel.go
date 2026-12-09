package app

import (
	"log"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygoify/internal/music"
	"mygoify/internal/omarchy"
	"mygoify/internal/playback"
	"mygoify/locales"
)

// The mini player is a process of its own, started as its icon is clicked
// and gone as it closes, so that it costs nothing while it doesn't show
// (DESIGN.md §4.3). It follows the Soloist that plays, and asks Spotify for
// likes and saves as the app does; a link in it opens the app on its page.

// miniTitle is the mini player's window's title, which Hyprland's rule
// for it matches: it is never shown.
const miniTitle = "MyGoify Mini Player"

// The mini player's size: as wide as Omarchy's own drop-downs.
const (
	miniWidth  = 340
	miniHeight = 600
)

// miniSocket is where an open mini player listens: another started closes
// it, as a second click on the icon does.
func miniSocket() string {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "mygoify-mini.sock")
}

// handOver closes the mini player that is open, and reports whether there
// was one.
func handOver() bool {
	c, err := net.DialTimeout("unix", miniSocket(), time.Second)
	if err != nil {
		return false
	}
	c.Write([]byte("close\n"))
	c.Close()
	return true
}

// RunPanel runs the mini player until it closes, or closes the one open.
func RunPanel() error {
	if handOver() {
		return nil
	}
	os.Remove(miniSocket())
	ln, err := net.Listen("unix", miniSocket())
	if err != nil {
		return err
	}
	defer os.Remove(miniSocket())
	a := newApp()
	a.mini = true
	var spot omarchy.Spot
	var placed bool
	mygo.App.WhenReady(func() {
		a.settings = loadSettings()
		if a.settings.Language != "" {
			mygo.App.SetLocale(a.settings.Language)
		}
		a.settings.applyAppearance()
		a.art = newArtCache(a.post)
		a.keep = secrets(a.settings.Spotify.SecretsInFiles)
		var backend playback.Backend = playback.NewFake()
		if lib, b, _ := connect(a.settings.Spotify, a.keep, false); lib != nil {
			a.lib, backend, a.live = lib, b, true
		}
		a.pl = playback.New(a.post, backend)
		// The agent shows the system what plays.
		a.pl.Quiet = true
		a.volume.Set(keptVolume())
		h := miniHeight
		if omarchy.Hyprland() {
			if spot, placed = omarchy.PanelAt(miniWidth); placed {
				h = min(h, spot.MaxHeight)
				if err := omarchy.PlacePanel(miniTitle, spot); err != nil {
					log.Print(err)
				}
			}
		}
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:             miniTitle,
			Width:             miniWidth,
			Height:            h,
			TitleBarStyle:     mygo.TitleBarHidden,
			HideWindowButtons: true,
			DisableResize:     true,
			DisableMinimize:   true,
			DisableMaximize:   true,
			DisableFullScreen: true,
			SkipTaskbar:       true,
			AlwaysOnTop:       true,
			Content:           ui.View(a.miniView),
		})
		a.pl.Follow()
		go func() {
			if !a.live {
				return
			}
			prof, _ := a.lib.Me()
			a.post(func() {
				a.profile = prof
				bump(a.accountRev)
			})
		}()
		// Another started closes this one: the icon clicked again.
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				c.Close()
				a.post(a.closeMini)
			}
		}()
		switch {
		case omarchy.Hyprland() && placed:
			// A click outside closes it, as Omarchy's drop-downs do.
			a.stopClicks = omarchy.WatchClicks(func() {
				x, y, ok := omarchy.Cursor()
				if ok && (x < spot.Left || x >= spot.Left+miniWidth || y < spot.Top || y >= spot.Top+h) {
					a.post(a.closeMini)
				}
			})
		default:
			// Elsewhere, as another window takes the focus.
			a.win.OnBlur(a.closeMini)
		}
		a.win.OnClose(func(*mygo.CloseEvent) { a.closeMini() })
	})
	return mygo.App.Run()
}

// closeMini closes the mini player: the flyout of the menu bar icon
// (macOS), or the process of its own (Linux).
func (a *app) closeMini() {
	if a.miniFly != nil {
		a.miniFly.Close()
		a.miniFly = nil
		return
	}
	if a.stopClicks != nil {
		a.stopClicks()
		a.stopClicks = nil
	}
	quitApp()
}

// keptVolume is the volume Soloist plays at, as the app keeps it beside
// its data, from 0 to 1.
func keptVolume() float64 {
	b, err := os.ReadFile(filepath.Join(dataDir(), "soloist.volume"))
	if err != nil {
		return 0.4
	}
	_, v, _ := strings.Cut(strings.TrimSpace(string(b)), "=")
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0.4
	}
	return float64(max(0, min(100, n))) / 100
}

// miniPalette is the mini player's colors: on Omarchy its theme's, as its
// own panels are drawn, else the app's.
func miniPalette() (palette, omarchy.Theme, bool) {
	th, ok := omarchy.Theme{}, false
	if omarchy.Detect() {
		th, ok = omarchy.Current()
	}
	if !ok {
		return appPalette, th, false
	}
	p := palette{
		dark: th.Dark, bg: th.Background, sidebar: th.Background,
		text: th.Text, muted: th.Muted, faint: th.Faint, hairline: th.Line,
		hover: th.Hover.Alpha(1), press: th.Press, accent: th.Accent, onAccent: th.OnAccent,
		danger: style.Hex("#ff453a"), cardShade: style.RGBA(0, 0, 0, 0.3),
	}
	return p, th, true
}

// The mini player is laid out as Omarchy's own panels are: square, a
// hero row over sections of small capitals, hairline sliders, and rows
// that fill edge to edge under the pointer.
const (
	miniPad   = 14 // its inset from its frame
	miniRow   = 40 // a row of what plays next
	miniIconB = 26 // a square icon button
)

// miniView is the mini player: what plays, with its controls, and what
// plays next, which a click plays.
func (a *app) miniView() {
	c := ui.Current()
	c.SetThemes(appThemes())
	pal, th, om := miniPalette()
	a.pal, a.ctx = pal, c
	p := a.pal
	root := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.TextColor(p.text), style.FontSize(12.5))
	switch {
	case a.miniGlass():
		// On the menu bar's pane of glass, which is its background.
	case om:
		// Framed as Hyprland frames windows.
		if th.BorderWidth > 0 {
			root.Style(style.BorderWidth(float32(th.BorderWidth)), style.BorderColor(th.Border))
		}
		if th.Font != "" {
			root.Style(style.Font(th.Font + ", system-ui"))
		}
		root.Style(style.Radius(float32(th.Rounding)), style.Background(p.bg))
	default:
		root.Style(style.Radius(10), style.Background(p.bg))
	}
	ui.Shortcut(0, ui.KeyEscape, a.closeMini)
	a.miniScrub.thin = true
	a.watchPlaybackClock()
	root.Children(func() {
		ui.DynamicOn(a.ps.track.Get, func(tr *music.Track) {
			if tr != nil {
				a.wantLike(tr.ID)
			}
			ui.Column().Style(style.Padding(miniPad), style.Gap(14)).Children(func() {
				a.miniHero(tr)
				if tr == nil {
					return
				}
				// Where it is, first: the bar and its times under it.
				ui.Column().Style(style.Gap(2)).Children(func() {
					a.scrubber(&a.miniScrub, p.hairline, p.text, 14, nil).Key("mini-scrub")
					ui.Row().Children(func() {
						ui.Text(func() string { return clock(a.ps.pos.Get()) }).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(p.muted))
						ui.Spacer()
						ui.Text(func() string { return "-" + clock(max(0, a.ps.dur.Get()-a.ps.pos.Get())) }).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(p.muted))
					})
				})
				a.transport(p.text, p.faint, p.text, 18)
				// The volume, after: faint until the pointer comes to it.
				a.miniVolume()
			})
			if tr == nil {
				return
			}
			ui.Box().Style(style.Height(1), style.Background(p.hairline), style.Margin(0, miniPad))
			a.miniQueue()
		})
	})
	a.likesQueued = false
	a.askLikes()
}

// miniHero is the row at the top, as Omarchy's panels open with: the
// cover, which opens its album in the app, what plays and by whom, each
// opening its page, and the buttons of the heart, the album's save and
// the app.
func (a *app) miniHero(tr *music.Track) {
	p := a.pal
	ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
		if tr == nil {
			ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
				ui.Text("MyGoify").Style(style.FontSize(14), style.FontWeight(700))
				miniCaption(locales.NotPlaying(), p.muted)
			})
			a.miniOpenApp()
			return
		}
		cov := ui.ButtonBase().Key("cover").FocusRing(false).Label(locales.AlbumCover())
		cov.Children(func() { a.cover(tr.Album.Images, 160, 52, a.miniRadius(8)) })
		cov.OnClick(func() {
			if tr.Album.ID != "" {
				a.openPage(route{page: pageAlbum, id: tr.Album.ID})
			}
		})
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.RichText(func() {
				if tr.Album.ID != "" {
					a.link(tr.Name, p.text, p.accent, route{page: pageAlbum, id: tr.Album.ID})
				} else {
					ui.Text(tr.Name)
				}
			}).Key("name").Style(style.FontSize(14), style.FontWeight(700), style.SingleLine(true))
			a.artistLinks(tr, p.muted, p.text).Style(style.FontSize(12), style.SingleLine(true))
			if tr.Album.Name != "" {
				// Its album, which opens in the app as its artists do.
				ui.RichText(func() {
					if tr.Album.ID != "" {
						a.link(strings.ToUpper(tr.Album.Name), p.faint, p.text, route{page: pageAlbum, id: tr.Album.ID})
					} else {
						ui.Text(strings.ToUpper(tr.Album.Name)).Style(style.TextColor(p.faint))
					}
				}).Key("album").Style(style.FontSize(10), style.FontWeight(700), style.LetterSpacing(1.2), style.SingleLine(true))
			}
		})
		ui.Box().Style(style.AlignSelf(style.Start)).Children(a.miniOpenApp)
	})
	// What the listener keeps of it: the song among those they like, and
	// its album among those they saved, said in words, as the two hearts
	// of icons alone were taken for each other.
	ui.Dynamic(func() {
		a.accountRev.Get()
		if a.profile == nil {
			return
		}
		ui.Row().Style(style.Gap(8)).Children(func() {
			a.miniLike(tr)
			a.miniSaveAlbum(tr)
		})
	})
}

// miniRadius is r over glass, where corners are rounded, else 0.
func (a *app) miniRadius(r float32) float32 {
	if a.miniGlass() {
		return r
	}
	return 0
}

// miniCaption is a line of small capitals, as Omarchy sets its captions
// and the heads of its sections.
func miniCaption(text string, color style.Color) ui.Element {
	return ui.Text(strings.ToUpper(text)).Style(style.FontSize(10), style.FontWeight(700), style.LetterSpacing(1.2), style.TextColor(color), style.SingleLine(true))
}

// miniSection heads a part of the mini player, with a value at its end.
func (a *app) miniSection(title string, value func() string) {
	ui.Row().Style(style.Align(style.Center), style.Margin(4, 0, 0, 0)).Children(func() {
		miniCaption(title, a.pal.muted)
		ui.Spacer()
		ui.Text(value).Style(style.FontSize(10), style.FontWeight(700), style.FontFeatures("tnum"), style.TextColor(a.pal.muted))
	})
}

// miniGlass says whether the mini player is on the menu bar's pane of
// glass (macOS), where its controls are rounded as AppKit's are, rather
// than square as Omarchy's.
func (a *app) miniGlass() bool { return trayMini() && !a.mini }

// miniHover is what fills a control under the pointer: over glass, a
// veil of the text's color, which the glass shows through.
func (a *app) miniHover() style.Color {
	if a.miniGlass() {
		return a.pal.text.Alpha(0.1)
	}
	return a.pal.hover
}

// miniButton is a square icon button, filled under the pointer as
// Omarchy's are, or rounded over glass.
func (a *app) miniButton(icon func() *ui.SVG, color func() style.Color, label func() string) ui.Element {
	radius := float32(0)
	if a.miniGlass() {
		radius = miniIconB / 2
	}
	b := ui.ButtonBase().Style(
		style.Width(miniIconB), style.Height(miniIconB), style.Align(style.Center), style.Justify(style.Center),
		style.Radius(radius), style.Hover(style.Background(a.miniHover())),
	).FocusRing(false).Label(label).Tooltip(label)
	b.Children(func() {
		ui.Icon(icon).Style(style.Width(15), style.Height(15), style.TextColor(color))
	})
	return b
}

// miniToggle is a button of what the listener keeps, an icon and its word,
// framed as Omarchy frames its controls, filled in the accent once on;
// over glass, a capsule filled as macOS fills its buttons on glass.
func (a *app) miniToggle(icon func() *ui.SVG, label func() string, on func() bool) ui.Element {
	p := a.pal
	glass := a.miniGlass()
	b := ui.ButtonBase().FocusRing(false).Label(label)
	hovered := ui.NewSignal(false)
	b.OnHover(func(in bool) { hovered.Set(in) })
	fg := func() style.Color {
		switch {
		case on():
			return p.accent
		case hovered.Get():
			return p.text
		}
		return p.muted
	}
	b.Style(
		style.Grow(1), style.Basis(0), style.Height(28), style.Gap(6), style.Align(style.Center), style.Justify(style.Center),
		style.Dynamic(func() style.Attr {
			switch {
			case glass && on():
				return style.Of(style.Radius(14), style.Background(p.accent.Alpha(0.22)))
			case glass && hovered.Get():
				return style.Of(style.Radius(14), style.Background(p.text.Alpha(0.13)))
			case glass:
				return style.Of(style.Radius(14), style.Background(p.text.Alpha(0.07)))
			case on():
				return style.Of(style.Background(p.accent.Alpha(0.16)), style.BorderWidth(1), style.BorderColor(p.accent.Alpha(0.6)))
			case hovered.Get():
				return style.Of(style.Background(p.hover), style.BorderWidth(1), style.BorderColor(p.hairline))
			}
			return style.Of(style.BorderWidth(1), style.BorderColor(p.hairline))
		}),
	)
	b.Children(func() {
		ui.Icon(icon).Style(style.Width(13), style.Height(13), style.TextColor(fg))
		ui.Text(label).Style(style.FontSize(11.5), style.FontWeight(600), style.TextColor(fg))
	})
	return b
}

// miniLike likes the song, or no longer.
func (a *app) miniLike(tr *music.Track) {
	liked := func() bool { a.likedRev.Get(); return a.isLiked(tr) }
	a.miniToggle(func() *ui.SVG {
		if liked() {
			return iconHeartFill
		}
		return iconHeart
	}, func() string {
		if liked() {
			return locales.SongLiked()
		}
		return locales.LikeSong()
	}, liked).Key("like").OnClick(func() { a.toggleLike(tr) })
}

// miniHeart is a song's heart in the list of what plays next.
func (a *app) miniHeart(tr *music.Track) ui.Element {
	liked := func() bool { a.likedRev.Get(); return a.isLiked(tr) }
	return a.miniButton(func() *ui.SVG {
		if liked() {
			return iconHeartFill
		}
		return iconHeart
	}, func() style.Color {
		if liked() {
			return a.pal.accent
		}
		return a.pal.muted
	}, func() string {
		if liked() {
			return locales.SongLiked()
		}
		return locales.LikeSong()
	}).Key("like").OnClick(func() { a.toggleLike(tr) })
}

// miniOpenApp opens the app's window, and closes the mini player.
func (a *app) miniOpenApp() {
	a.miniButton(func() *ui.SVG { return iconOpen }, func() style.Color { return a.pal.muted }, locales.OpenMyGoify).Key("open-app").OnClick(func() {
		if a.mini {
			openApp()
		} else {
			a.showMain()
		}
		a.closeMini()
	})
}

// miniSaveAlbum is the button that saves the album playing, once its page
// is read, which says whether it is saved.
func (a *app) miniSaveAlbum(tr *music.Track) {
	id := tr.Album.ID
	if id == "" {
		return
	}
	if a.albums[id] == nil {
		a.loadAlbum(id)
	}
	// Until its page says whether it is saved, as not.
	saved := func() bool {
		a.pageRev.Get()
		d := a.albums[id]
		return d != nil && d.album != nil && d.album.Saved
	}
	a.miniToggle(func() *ui.SVG { return iconAlbum }, func() string {
		if saved() {
			return locales.ThisAlbumSaved()
		}
		return locales.SaveThisAlbum()
	}, saved).Key("save-album").OnClick(func() {
		if d := a.albums[id]; d != nil && d.album != nil {
			a.toggleAlbumSaved(id)
		}
	})
}

// miniVolume is the volume: a speaker and a hairline, faint beside where
// the track is, as it matters less, and brightening with its knob as the
// pointer comes to it.
func (a *app) miniVolume() {
	p := a.pal
	hot := ui.NewSignal(false)
	row := ui.Row().Key("volume-row").Style(style.Gap(8), style.Align(style.Center), style.Padding(0, 40))
	row.OnHover(func(in bool) { hot.Set(in) })
	row.Children(func() {
		ui.Icon(func() *ui.SVG {
			switch v := a.volume.Get(); {
			case v == 0:
				return iconMute
			case v < 0.5:
				return iconVolumeLow
			}
			return iconVolume
		}).Style(style.Width(13), style.Height(13), style.TextColor(p.faint))
		pressed := ui.NewSignal(false)
		s := ui.SliderBase(a.volume, 0, 1).Key("volume").Style(style.Grow(1), style.Height(14), style.Cursor(style.CursorPointer)).FocusRing(false).Label(locales.Volume())
		s.OnChange(func() { a.pl.SetVolume(a.volume.Peek()) })
		s.OnPress(func(down bool) { pressed.Set(down) })
		lit := ui.AnimateTo(func() float32 {
			if hot.Get() || pressed.Get() {
				return 1
			}
			return 0
		}, ui.Snappy)
		ui.Effect(func() {
			lit.Get()
			a.volume.Get()
			s.Repaint()
		})
		s.Draw(func(pt *ui.Painter, r ui.Rect) {
			l := lit.Peek()
			v := float32(a.volume.Peek())
			line := pt.Theme().Resolve(p.hairline)
			fill := pt.Theme().Resolve(p.faint).Mix(pt.Theme().Resolve(p.text), l)
			y := r.Y + r.H/2
			pt.Fill(ui.Rect{X: r.X, Y: y - 1, W: r.W, H: 2}, line, 1)
			pt.Fill(ui.Rect{X: r.X, Y: y - 1, W: r.W * v, H: 2}, fill, 1)
			if l > 0.01 {
				k := 10 * l
				pt.Fill(ui.Rect{X: r.X + r.W*v - k/2, Y: y - k/2, W: k, H: k}, fill, k/2)
			}
		})
	})
}

// miniQueue lists what plays next, a click playing it.
func (a *app) miniQueue() {
	p := a.pal
	pl := a.pl
	next := ui.NewMemoFunc(func() []int {
		a.ps.queueRev.Get()
		a.ps.track.Get()
		order, at := pl.PlayOrder()
		if at >= 0 && at+1 < len(order) {
			return slices.Clone(order[at+1:])
		}
		return nil
	}, slices.Equal)
	ui.Box().Style(style.Padding(14, miniPad, 6, miniPad)).Children(func() {
		a.miniSection(locales.UpNext(), func() string { return strconv.Itoa(len(next.Get())) })
	})
	ui.Show(func() bool { return len(next.Get()) == 0 }, func() {
		ui.Box().Style(style.Padding(8, miniPad, 14, miniPad)).Children(func() {
			ui.Text(locales.NothingUpNext()).Style(style.TextColor(p.faint))
		})
	}, func() {
		glass := a.miniGlass()
		ui.List(next, func(i int) int { return i }, func(i int, _ ui.ListRow) {
			q := pl.Queue()
			if i >= len(q) {
				return
			}
			tr := &q[i]
			a.wantLike(tr.ID)
			hovered := ui.NewSignal(false)
			row := ui.ButtonBase().Key(i).Style(
				style.Height(miniRow), style.Padding(0, miniPad), style.Gap(10), style.Align(style.Center),
				style.Hover(style.Background(a.miniHover())),
			).FocusRing(false).Label(tr.Name).ContextMenu(a.songItems(tr, ""))
			row.OnHover(func(in bool) { hovered.Set(in) })
			if glass {
				// Inset and rounded, as the rows of macOS's menus.
				row.Style(style.Margin(0, 6), style.Padding(0, miniPad-6), style.Radius(8))
			}
			if !tr.Playable() {
				row.Style(style.Opacity(0.4))
			}
			row.Children(func() {
				a.cover(tr.Album.Images, 96, 28, a.miniRadius(5))
				ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(1)).Children(func() {
					ui.Text(tr.Name).Style(style.FontWeight(600), style.SingleLine(true))
					a.artistLinks(tr, p.muted, p.text).Style(style.FontSize(11), style.SingleLine(true))
				})
				ui.Show(hovered.Get, func() {
					// Neither Soloist nor the Web API moves what is queued: a
					// song played next is queued, before the rest of what
					// plays.
					a.miniButton(func() *ui.SVG { return iconPlayNext }, func() style.Color { return p.muted }, locales.PlayNext).Key("next").OnClick(func() {
						a.addToQueue(tr)
					})
				})
				ui.Show(func() bool { a.likedRev.Get(); return hovered.Get() || a.isLiked(tr) }, func() {
					a.miniHeart(tr)
				})
			})
			row.OnClick(func() {
				if tr.Playable() {
					pl.Jump(i)
				}
			})
		}).RowHeight(miniRow).Style(style.Grow(1), style.Padding(0, 0, 6, 0))
	})
}
