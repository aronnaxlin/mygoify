package app

import (
	"errors"
	"math/rand/v2"
	"runtime"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygoify/internal/music"
	"mygoify/internal/spotify"
	"mygoify/locales"
)

const sidebarWidth = 232

// narrowWidth is the width of the content, right of the sidebar, under
// which the pages and the player bar draw themselves compact: a tiling
// window manager gives a window half a screen, which may be as little as
// MinWidth.
const narrowWidth = 640

// narrow reports whether the content is narrower than narrowWidth; read in
// a binding, it follows the window's width.
func (a *app) narrow() bool {
	return a.mainSize().Get().Width-sidebarWidth < narrowWidth
}

// headerArt is how wide a page's cover, or an artist's photo, is in its
// header, as the window is when the page opens.
func (a *app) headerArt() float32 {
	if ui.Untrack(a.narrow) {
		return 160
	}
	return 212
}

// windowShows reports whether the main window shows. Shown, what it shows
// is asked about, as the song playing is; hidden, with the notch alone, the
// app asks nothing (DESIGN.md §4.2). A test sets it.
var windowShows = func(a *app) bool { return a.win == nil || a.win.IsVisible() }

func (a *app) view() {
	c := ui.Current()
	c.SetThemes(appThemes())
	a.pal = appPalette
	a.size, a.ctx = c.Size(), c
	p := a.pal

	a.shortcuts()
	a.watchPlaybackClock()

	// The heart of the song playing, which the player bar shows, is asked
	// about as the song changes, while the window shows.
	ui.Watch(a.ps.track.Get, func(tr, _ *music.Track) {
		if tr != nil && windowShows(a) {
			a.wantLike(tr.ID)
		}
	})

	vib := c.Vibrancy()
	c.Root().Style(s.Dynamic(func() s.Attr {
		if vib.Get() {
			return s.Background(s.Transparent)
		}
		return s.Attr{}
	}))

	// Content is under the bars while the page is scrolled from its top, or
	// has more below the player.
	ui.Watch(func() [2]bool {
		y := a.pageScroll.Y()
		maxY := a.pageScroll.MaxY()
		extra := float32(32)
		if a.route.Get().page == pageHome {
			extra = 48
		}
		return [2]bool{y > 0.5, maxY-y > extra+0.5}
	}, func(edges, _ [2]bool) {
		a.underTop.Set(edges[0])
		a.underBottom.Set(edges[1])
	})

	// A message shows as a toast, as often as it is set.
	ui.Watch(a.toast.Get, func(msg, _ string) {
		if msg != "" {
			c.Toast(msg)
		}
	})

	npOpen := ui.NewMemo(func() bool {
		return a.nowPlaying.Get() && a.ps.track.Get() != nil
	})

	// The notch and the other windows keep in step with playback.
	ui.Watch(a.ps.rev.Get, func(_, _ int) {
		a.syncWindows()
	})

	root := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill))
	// Space plays and pauses wherever the focus is, as in Music, except
	// while typing in the search box. On the container around everything,
	// it comes before a button the pointer focused, which would take Space
	// as a click.
	root.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Mods == 0 && ev.Key == ui.KeySpace && !a.searchBox.Focused() {
			a.pl.TogglePlay()
			return true
		}
		return false
	})
	// And where nothing has the focus, as once Now Playing covers the
	// button that had it.
	ui.Show(func() bool { return !a.searchBox.Focused() }, func() {
		ui.Shortcut(0, ui.KeySpace, a.pl.TogglePlay)
	})

	// Covered by Now Playing, the pages are not made, which would cost
	// each of its frames as much again as the stage itself. Where they are
	// scrolled is the app's (pageScroll, navScroll), so they show again as
	// they were.
	npCovered := ui.NewMemo(func() bool { return npOpen.Get() && a.npT.Get() >= 1 })

	root.Children(func() {
		page := ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch))
		page.Children(func() {
			ui.Show(func() bool { return !npCovered.Get() }, func() {
				side := ui.Column().Style(
					s.Width(sidebarWidth),
					s.Dynamic(func() s.Attr {
						if !vib.Get() {
							return s.Background(p.sidebar)
						}
						return s.Attr{}
					}),
				)
				side.Children(a.sidebar)
				// Keyed, so that a popover of the sidebar opening or closing
				// keeps what the page and its bars hold, their edges' fades.
				ui.Box().Key("main").Style(s.Grow(1), s.Background(p.bg), s.BorderWidth(0, 0, 0, 1), s.BorderColor(p.hairline)).Children(func() {
					a.content()
					// The bars float over the page, which scrolls under them:
					// positioned, they paint over it.
					a.pageTop()
					a.playerBar()
				})
			})
		})
		a.nowPlayingLayer(npOpen)
	})
	a.onboardingDialog()
	a.playlistNameDialog()
	a.deletePlaylistDialog()
}

// watchPlaybackClock sets a.ps.pos at each second while music plays, for
// what shows the time.
func (a *app) watchPlaybackClock() {
	c := ui.Current()
	ui.Watch(func() bool {
		return a.ps.playing.Get() && a.ps.ready.Get()
	}, func(live, _ bool) {
		if !live {
			return
		}
		var cancel func()
		var schedule func()
		schedule = func() {
			pos := a.pl.Position()
			a.ps.pos.Set(pos)
			if !a.pl.Playing() || !a.pl.Ready() {
				return
			}
			cancel = c.After(time.Second-pos%time.Second+10*time.Millisecond, schedule)
		}
		pos := a.pl.Position()
		cancel = c.After(time.Second-pos%time.Second+10*time.Millisecond, schedule)
		ui.OnCleanup(func() {
			if cancel != nil {
				cancel()
			}
		})
	})
}

func (a *app) shortcuts() {
	// The side buttons of a mouse, the keys of keyboards that have them
	// and swipes between pages, and the keys of Music.
	ui.Shortcut(0, ui.KeyBack, a.back)
	ui.Shortcut(0, ui.KeyForward, a.goForward)
	ui.Shortcut(ui.Cmd, ui.KeyBracketLeft, a.back)
	ui.Shortcut(ui.Cmd, ui.KeyBracketRight, a.goForward)
	ui.Shortcut(ui.Cmd, ui.KeyF, func() {
		a.nowPlaying.Set(false)
		ui.Flush()
		a.searchBox.Focus()
	})
	ui.Show(a.nowPlaying, func() {
		ui.Shortcut(0, ui.KeyEscape, func() { a.nowPlaying.Set(false) })
		// ⌘ and a number choose Now Playing's tab of that place.
		ui.Dynamic(func() {
			if a.ps.track.Get() == nil {
				return
			}
			a.settingsRev.Get()
			for i, t := range a.npTabs() {
				pane := t.pane
				ui.Shortcut(ui.Cmd, ui.Key1+ui.Key(i), func() { a.choosePane(pane) })
			}
		})
	})
}

// open opens a page, remembering the one before for the back button, and
// closes Now Playing over it, though it is the page open.
func (a *app) open(r route) {
	a.nowPlaying.Set(false)
	cur := a.route.Peek()
	if r == cur {
		return
	}
	a.history, a.forward = append(a.history, cur), nil
	bump(a.historyRev)
	a.show(r)
}

// show shows the page of r.
func (a *app) show(r route) {
	a.route.Set(r)
	if r.page == pageSearch {
		a.query.Set(r.query)
		a.searched = r
		bump(a.pageRev)
	}
	a.load(r)
}

// load loads what the page of r shows, unless it has.
func (a *app) load(r route) {
	if a.signedOut {
		// Nobody's music to ask for.
		return
	}
	switch r.page {
	case pageHome:
		a.freshenHome()
	case pagePlaylist:
		a.loadPlaylist(r.id, false)
	case pageSearch:
		a.loadSearch(r, false)
	case pageArtist:
		a.loadArtist(r.id)
	case pageAlbum:
		a.loadAlbum(r.id)
	case pageSavedAlbums:
		if !a.savedAlbumsPage.loaded {
			a.loadSavedAlbums()
		}
	}
}

// back goes to the page before, as the back button of a mouse does, or
// closes Now Playing, which covers the pages.
func (a *app) back() {
	if a.nowPlaying.Peek() {
		a.nowPlaying.Set(false)
		return
	}
	if len(a.history) == 0 {
		return
	}
	a.forward = append(a.forward, a.route.Peek())
	r := a.history[len(a.history)-1]
	a.history = a.history[:len(a.history)-1]
	bump(a.historyRev)
	a.show(r)
}

// goForward goes to the page back left, as the forward button of a mouse
// does.
func (a *app) goForward() {
	if len(a.forward) == 0 {
		return
	}
	a.history = append(a.history, a.route.Peek())
	r := a.forward[len(a.forward)-1]
	a.forward = a.forward[:len(a.forward)-1]
	bump(a.historyRev)
	a.nowPlaying.Set(false)
	a.show(r)
}

func (a *app) sidebar() {
	// Under the window buttons where they sit over the sidebar, as the
	// traffic lights do; elsewhere, as close to the top as to the sides.
	tb := ui.Current().TitleBar()
	// Where nothing in it takes the press, the sidebar moves the window, as
	// the title bar it reaches up into would.
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Gap(4),
		s.Dynamic(func() s.Attr {
			top := float32(14)
			if tb.Get().Left > 0 {
				top = topBar() + 4
			}
			return s.Padding(top, 14, 14, 14)
		}),
	).DragWindow().Children(func() {
		a.searchField()

		ui.ScrollView().Key("nav").TrackScroll(a.navScroll).Style(s.Grow(1), s.Margin(0, -6), s.Padding(0, 6), s.Gap(4)).Children(func() {
			a.navItem(iconHome, locales.NavHome(), route{page: pageHome})
			ui.Dynamic(func() {
				a.pageRev.Get()
				if a.searched.query != "" {
					a.navItem(iconSearch, locales.NavSearchResults(), a.searched)
				}
			})
			a.navItem(iconAlbum, locales.SavedAlbums(), route{page: pageSavedAlbums})
			a.myPlaylists(locales.MyPlaylists(), true, a.mineCollapsed)
			a.myPlaylists(locales.SavedPlaylists(), false, a.savedCollapsed)
		})

		// What plays, as a card at the foot of the sidebar, over who listens.
		ui.DynamicOn(a.ps.track.Get, func(tr *music.Track) {
			if tr != nil {
				a.sidebarNowPlaying(tr)
			}
		})
		a.accountRow()
	})
}

func (a *app) navItem(icon *ui.SVG, label string, r route) {
	p := a.pal
	selected := ui.NewMemo(func() bool {
		return a.route.Get().page == r.page && !a.nowPlaying.Get()
	})
	b := ui.ButtonBase().Key(label).Style(
		s.Height(34), s.Padding(0, 10, 0, 10), s.Gap(10), s.Radius(8),
		s.Align(s.Center), s.Justify(s.Start),
		s.Background(func() s.Color {
			if selected.Get() {
				return p.press
			}
			return s.Transparent
		}),
		s.Hover(s.Background(p.hover)),
		hoverColor120,
	).FocusRing(false)
	b.Children(func() {
		ui.Icon(icon).Style(
			s.Width(17), s.Height(17),
			s.TextColor(func() s.Color {
				if selected.Get() {
					return p.accent
				}
				return p.text
			}),
		)
		ui.Text(label).Style(s.FontSize(13.5), s.FontWeight(500), s.TextColor(p.text))
	})
	b.OnClick(func() { a.open(r) })
}

func (a *app) sidebarNowPlaying(tr *music.Track) {
	p := a.pal
	card := ui.ButtonBase().Key("np-card").Style(
		s.Gap(10), s.Padding(8), s.Radius(12), s.Align(s.Center),
		s.Background(p.hover), s.Hover(s.Background(p.press)), hoverColor120,
	).FocusRing(false).Label(locales.NowPlaying())
	card.Children(func() {
		a.cover(tr.Album.Images, 96, 40, 6).Style(s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: 6, Spread: 0, Color: p.cardShade}))
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(tr.Name).Style(s.FontSize(12.5), s.FontWeight(600), s.SingleLine(true))
			a.artistLinks(tr, p.muted, p.text).Style(s.FontSize(11.5), s.SingleLine(true))
		})
	})
	card.OnClick(func() { a.nowPlaying.Set(true) })
}

// playerBarHeight is the height of the player along the foot of the pages.
const playerBarHeight = 84

// pageGap is the room between the bar over a page and its content.
const pageGap = 12

// insets returns the room the bars over a page take at its top and its
// bottom: pages pad their content by it, and scroll under the bars.
func (a *app) insets() (top, bottom float32) {
	top = topBar()
	if runtime.GOOS == "darwin" {
		// The edge reaches a little below the traffic lights' strip.
		top += topEdgePad
	}
	return top, playerBarHeight
}

// topEdgePad is the room the edge over a page leaves below the strip, on
// macOS.
const topEdgePad = 6

// buttonsHeight is the height of the window buttons off macOS, which fill
// the edge over a page.
const buttonsHeight = topBarHeight + topEdgePad

// topBar returns the height of the strip along the top of the window, as
// tall as the window buttons and the room above and below them, which
// what sits in it centers on.
func topBar() float32 {
	if runtime.GOOS != "darwin" {
		// The whole edge, which the buttons fill: what sits in the strip
		// centers on their glyphs.
		return buttonsHeight
	}
	return max(ui.Current().TitleBar().Peek().Height, topBarHeight)
}

// topBarHeight is the least height of the strip along the top.
const topBarHeight = 40

// edgeShown returns how much of a scroll edge shows: fully while content
// is under its bar, and none at rest, as AppKit shows its edges.
func edgeShown(under func() bool) *ui.Animated {
	return ui.AnimateTo(func() float32 {
		if under() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 180 * time.Millisecond})
}

// pageTop is the strip over the top of a page, frosting what scrolls under
// it as macOS 26's hard scroll edge does: it drags the window, and holds
// the back button once there is a page to go back to.
func (a *app) pageTop() {
	top, _ := a.insets()
	shown := edgeShown(a.underTop.Get)
	ui.Box().Key("top-edge").Style(
		s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(top),
		ui.LiveOpacity(shown),
	).DragWindow().Material(glass.ScrollEdge{Hard: true, Background: a.pal.bg})
	hasNav := ui.NewMemo(func() bool {
		a.historyRev.Get()
		return len(a.history) > 0 || len(a.forward) > 0
	})
	hasBack := ui.NewMemo(func() bool {
		a.historyRev.Get()
		return len(a.history) > 0
	})
	hasForward := ui.NewMemo(func() bool {
		a.historyRev.Get()
		return len(a.forward) > 0
	})
	ui.Show(hasNav, func() {
		ui.Row().Style(s.Position(s.Absolute), s.Top(0), s.Left(20), s.Height(topBar()), s.Align(s.Center)).Children(func() {
			iconButton(iconBack, 18, a.pal.muted, locales.Back()).
				Key("back").
				Disabled(func() bool { return !hasBack.Get() }).
				Style(ui.LiveOpacity(func() float32 {
					if !hasBack.Get() {
						return 0.35
					}
					return 1
				})).
				OnClick(a.back)
			ui.Show(hasForward, func() {
				iconButton(iconForward, 18, a.pal.muted, locales.Forward()).Key("forward").OnClick(a.goForward)
			})
		})
	})
}

func (a *app) content() {
	type shown struct {
		r   route
		out bool
	}
	page := ui.NewMemo(func() shown {
		a.accountRev.Get()
		return shown{a.route.Get(), a.signedOut}
	})
	ui.DynamicOn(page.Get, func(s shown) {
		r := s.r
		if s.out {
			// Every page is the listener's music: signed out, there is
			// none to show.
			a.signedOutPage()
			return
		}
		// A new page starts at its top.
		if a.scrolled != r {
			a.pageScroll.ScrollTo(0, 0)
			a.scrolled = r
		}
		switch r.page {
		case pageHome:
			a.homePage()
		case pagePlaylist:
			a.playlistPage()
		case pageSearch:
			a.searchPage()
		case pageArtist:
			a.artistPage()
		case pageAlbum:
			a.albumPage()
		case pageSavedAlbums:
			a.savedAlbumsView()
		}
	})
}

// signedOutPage is what each page shows while nobody is signed in: a way
// to sign in.
func (a *app) signedOutPage() {
	p := a.pal
	top, bottom := a.insets()
	ui.Column().Style(s.Grow(1), s.Padding(top, 40, bottom, 40), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
		ui.Box().Style(s.Width(56), s.Height(56), s.Radius(28), s.Background(p.hover), s.Align(s.Center), s.Justify(s.Center), s.Margin(0, 0, 6, 0)).Children(func() {
			ui.Icon(iconUser).Style(s.Width(26), s.Height(26), s.TextColor(p.muted))
		})
		ui.Text(locales.NotSignedIn()).Style(s.FontSize(20), s.FontWeight(700))
		ui.Text(locales.SignedOutNote()).Style(s.FontSize(13), s.TextColor(p.muted), s.TextAlign(s.Center), s.MaxWidth(360), s.LineHeight(1.45))
		ui.PrimaryButton(locales.LoginSpotify()).Key("sign-in").Style(s.Margin(8, 0, 0, 0)).OnClick(a.openOnboarding)
	})
}

// centered shows a message, with a retry button if retry is set: what a
// page shows in place of what failed to load.
func (a *app) centered(err string, retry func()) {
	top, bottom := a.insets()
	ui.Column().Style(s.Grow(1), s.Padding(top, 0, bottom, 0), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
		ui.Text(err).Style(s.TextColor(a.pal.muted), s.FontSize(13))
		if retry != nil {
			ui.Button(locales.Retry()).Key("retry").OnClick(retry)
		}
	})
}

// Loading what the pages show.

// failed is what a page says when loading it failed with err: msg, or,
// while Spotify limits the app's calls, until when.
func failed(err error, msg string) string {
	var lim *spotify.LimitedError
	if errors.As(err, &lim) {
		return locales.SpotifyLimitedUntil(lim.Until.Format("15:04"))
	}
	return msg
}

func (a *app) loadHome() {
	a.homeLoading, a.homeErr = true, ""
	bump(a.homeRev)
	at := time.Now()
	go func() {
		home, err := a.lib.Home()
		a.post(func() {
			a.homeLoading = false
			defer bump(a.homeRev)
			if err != nil {
				// What shows stays, to try once more.
				if len(a.home.Recent) == 0 && len(a.home.TopTracks) == 0 {
					a.homeErr = failed(err, locales.CannotConnectSpotify())
				}
				return
			}
			a.home, a.homeAt = home, at
			a.seeHomeMixes(home.Mixes, at)
		})
	}()
}

// homeStale is how long the home page shows what it loaded before it loads
// again as it is shown: what the listener played lately changes as they
// play.
const homeStale = 10 * time.Minute

// freshenHome loads the home page again once what it shows is stale.
func (a *app) freshenHome() {
	if !a.homeLoading && !a.homeAt.IsZero() && time.Since(a.homeAt) > homeStale {
		a.loadHome()
	}
}

func (a *app) loadPlaylist(id string, thenPlay bool) {
	if pl := a.playlists[id]; pl != nil {
		if thenPlay {
			a.pl.PlayQueue(pl.URI(), pl.Tracks, firstPlayable(pl.Tracks))
		}
		return
	}
	if a.loadingPl[id] {
		return
	}
	a.loadingPl[id] = true
	delete(a.plErr, id)
	bump(a.plRev)
	go func() {
		pl, err := a.lib.Playlist(id)
		a.post(func() {
			delete(a.loadingPl, id)
			defer bump(a.plRev)
			if err != nil {
				a.plErr[id] = failed(err, locales.PlaylistLoadFailed())
				return
			}
			a.playlists[id] = pl
			if pl.Liked {
				// Its songs are liked, and their hearts show without asking:
				// they come a page at a time.
				a.setLikes(pl.Tracks)
				a.likedPage = paged{more: pl.More}
			}
			if thenPlay {
				a.pl.PlayQueue(pl.URI(), pl.Tracks, firstPlayable(pl.Tracks))
			}
		})
	}()
}

// moreLiked loads the page of the liked songs after those shown, as the
// listener scrolls near their foot: the rows after them show as they load.
func (a *app) moreLiked() {
	pg := &a.likedPage
	pl := a.playlists["liked"]
	if pg.loading || pl == nil || !pl.More {
		return
	}
	pg.loading, pg.err = true, ""
	bump(a.likedRev)
	go func() {
		tracks, more, err := a.lib.LikedMore()
		a.post(func() {
			pg.loading = false
			defer bump(a.likedRev)
			if a.playlists["liked"] != pl {
				// The songs were read again meanwhile, and the page is in
				// what it shows already.
				return
			}
			if err != nil {
				pg.err = failed(err, locales.LoadFailed())
				return
			}
			pg.more, pl.More = more, more
			pl.Tracks = append(pl.Tracks, tracks...)
			a.setLikes(tracks)
			// The liked songs' page lists them.
			bump(a.plRev)
		})
	}()
}

// randomPlayable returns a track to start the shuffled tracks from, as
// Spotify starts them: any, not the first, which shuffle always played
// first.
func randomPlayable(tracks []music.Track) int {
	var playable []int
	for i := range tracks {
		if tracks[i].Playable() {
			playable = append(playable, i)
		}
	}
	if len(playable) == 0 {
		return 0
	}
	return playable[rand.IntN(len(playable))]
}

func firstPlayable(tracks []music.Track) int {
	for i := range tracks {
		if tracks[i].Playable() {
			return i
		}
	}
	return 0
}
