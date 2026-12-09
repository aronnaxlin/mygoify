package app

import (
	"os"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"mygoify/internal/library"
	"mygoify/internal/music"
	"mygoify/internal/playback"
	"mygoify/internal/secret"
	"mygoify/internal/soloist"
	"mygoify/locales"
)

func bump(s *ui.Signal[int]) {
	if s != nil {
		s.Set(s.Peek() + 1)
	}
}

// playerState mirrors playback.Player into signals, so that views follow
// what plays without asking every frame.
type playerState struct {
	track    *ui.Signal[*music.Track]
	playing  *ui.Signal[bool]
	loading  *ui.Signal[bool]
	ready    *ui.Signal[bool]
	err      *ui.Signal[string]
	shuffle  *ui.Signal[bool]
	repeat   *ui.Signal[playback.RepeatMode]
	queueRev *ui.Signal[int]
	pos      *ui.Signal[time.Duration]
	dur      *ui.Signal[time.Duration]
	rev      *ui.Signal[int]

	lastQueueLen int
	lastOrderLen int
	lastAt       int
	lastQueuePtr *music.Track
	lastOrderPtr *int
	lastShuffle  bool
}

func newPlayerState() playerState {
	return playerState{
		track: ui.NewSignalFunc[*music.Track](nil, func(a, b *music.Track) bool {
			return (a == nil && b == nil) || sameTrack(a, b)
		}),
		playing:  ui.NewSignal(false),
		loading:  ui.NewSignal(false),
		ready:    ui.NewSignal(false),
		err:      ui.NewSignal(""),
		shuffle:  ui.NewSignal(false),
		repeat:   ui.NewSignal(playback.RepeatOff),
		queueRev: ui.NewSignal(0),
		pos:      ui.NewSignal(time.Duration(0)),
		dur:      ui.NewSignal(time.Duration(0)),
		rev:      ui.NewSignal(0),
		lastAt:   -1,
	}
}

// syncPlayer sets the signals of playerState from the player.
func (a *app) syncPlayer() {
	pl := a.pl
	if pl == nil || a.ps.track == nil {
		return
	}
	ps := &a.ps
	ps.track.Set(pl.Current())
	ps.playing.Set(pl.Playing())
	ps.loading.Set(pl.Loading())
	ps.ready.Set(pl.Ready())
	ps.err.Set(pl.Err())
	ps.shuffle.Set(pl.Shuffle())
	ps.repeat.Set(pl.Repeat())
	ps.pos.Set(pl.Position())
	ps.dur.Set(pl.Duration())

	q := pl.Queue()
	order, at := pl.PlayOrder()
	var qptr *music.Track
	if len(q) > 0 {
		qptr = &q[0]
	}
	var optr *int
	if len(order) > 0 {
		optr = &order[0]
	}
	if len(q) != ps.lastQueueLen || len(order) != ps.lastOrderLen || at != ps.lastAt || qptr != ps.lastQueuePtr || optr != ps.lastOrderPtr || pl.Shuffle() != ps.lastShuffle {
		ps.lastQueueLen, ps.lastOrderLen, ps.lastAt = len(q), len(order), at
		ps.lastQueuePtr, ps.lastOrderPtr, ps.lastShuffle = qptr, optr, pl.Shuffle()
		bump(ps.queueRev)
	}
	bump(ps.rev)
}

type pageKind int

const (
	pageHome pageKind = iota
	pagePlaylist
	pageSearch
	pageArtist
	pageAlbum
	pageSavedAlbums
)

// uri is what names r's page as a Spotify URI, for the app to open it
// from another process: "" for a page of none.
func (r route) uri() string {
	switch r.page {
	case pageAlbum:
		return "spotify:album:" + r.id
	case pageArtist:
		return "spotify:artist:" + r.id
	case pagePlaylist:
		return "spotify:playlist:" + r.id
	}
	return ""
}

type route struct {
	page pageKind
	// id is the playlist, artist or album the page shows.
	id string
	// query and kind are what a search page searched for.
	query string
	kind  music.SearchType
}

// app is the state both windows show. Everything in it is read and changed
// on the main thread: by the views, and by goroutines through post.
//
// What the views show of the plain fields they follow through the
// revision signals beside them (accountRev, mineRev…), which whatever
// changes those fields bumps.
type app struct {
	win   *mygo.Window
	notch *notch
	tray  *mygo.Tray // the icon in the menu bar or notification area, while it shows
	art   *artCache
	lib   library.Library
	pl    *playback.Player
	ps    playerState
	pal   palette
	// backend is what pl plays through, and svc Soloist's service, nil
	// unless the app runs it (connectSpotify).
	backend playback.Backend
	svc     service
	// soloistVer is the build of Soloist the app runs, which expires 90
	// days after it was built (DESIGN.md §4.2): zero until read.
	soloistVer soloist.Version

	route      *ui.Signal[route]
	history    []route
	forward    []route // the pages gone back from, the last first to go to
	historyRev *ui.Signal[int]

	profile     *music.User
	mine, saved []music.Playlist // the listener's playlists: made, and saved
	accountRev  *ui.Signal[int]  // profile changed
	mineRev     *ui.Signal[int]  // mine or saved changed
	ob          onboardState
	obView      *ui.Signal[obView]   // what the onboarding dialog shows, as ob last was
	obProgress  *ui.Signal[[2]int64] // how much of Soloist has downloaded, of how much
	keep        secret.Store         // the listener's secrets, as the app started, or as a test sets them
	live        bool                 // the library and the player are Spotify's, not the fake ones
	accountOpen *ui.Signal[bool]     // the dropdown of the account row shows
	naming      nameDialog           // the name of a playlist asked for
	deleting    deleteDialog         // whether to delete a playlist, asked
	liked       map[string]bool      // whether the listener likes each song asked about
	asking      map[string]bool      // the songs asked about, whose answer is coming
	want        []string             // the songs shown, to ask about
	likesQueued bool                 // askLikes is scheduled
	likedPage   paged                // the liked songs, as they load past their first page
	likedRev    *ui.Signal[int]      // liked or likedPage changed
	toast       *ui.Signal[string]   // a message to show once

	home        music.Home
	homeErr     string
	homeLoading bool
	homeAt      time.Time // when what the home page shows was asked for
	mixes       mixes     // the playlists Spotify made for the listener, as seen
	homeRev     *ui.Signal[int]

	playlists map[string]*music.Playlist
	loadingPl map[string]bool
	plErr     map[string]string
	plRev     *ui.Signal[int] // playlists, loadingPl or plErr changed
	artists   map[string]*artistData
	artistTab *ui.Signal[int] // what an artist's page lists: artistHot, artistLatest or artistAlbums
	albums    map[string]*albumData
	// The albums the listener saved, as they load a page at a time.
	savedAlbums     []music.AlbumProfile
	savedAlbumsPage paged
	pageRev         *ui.Signal[int] // artists, albums, searches or the saved albums changed

	// Where the page and the sidebar are scrolled, kept while Now Playing
	// covers them, unbuilt.
	pageScroll     *ui.ScrollState
	navScroll      *ui.ScrollState
	pageBottomPad  *ui.Signal[float32] // extra bottom padding of the current scrollable page
	scrolled       route               // the page pageScroll is of
	settingsScroll *ui.ScrollState

	mineCollapsed  *ui.Signal[bool]
	savedCollapsed *ui.Signal[bool]

	query     *ui.Signal[string]
	searchBox ui.Element
	signedOut bool                  // nobody is signed in, as boot or signing out found: the pages say so
	size      ui.Reader[ui.Size]    // the main window's, once its view is made
	ctx       *ui.Context           // the window the view was made in: the main one, or the mini player's
	searches  map[route]*searchData // the results of each search, by its page
	searched  route                 // the search last shown, which the sidebar goes back to

	nowPlaying  *ui.Signal[bool]
	npOpen      bool                // Now Playing as it last showed: open or not
	npT         *ui.Signal[float32] // how far open Now Playing last showed, 0 to 1
	npChangedAt time.Time           // when it last opened or closed
	npPane      *ui.Signal[int]     // paneLyrics, paneQueue or paneStage
	npPaneTop   float32             // how far the cover beside the pane starts below its top
	lyricScroll *ui.ScrollState
	lyricAt     int
	lyricTrack  string
	lyr         lyricsState     // the lyrics of the track playing
	lyricsRev   *ui.Signal[int] // lyr changed
	lyrAsking   map[string]bool // the tracks whose lyrics are being fetched
	queueAt     int             // the row of the queue pane last scrolled to, -1 while it is hidden

	volume     *ui.Signal[float64]
	volumeOpen *ui.Signal[bool] // the volume popover of the player bar shows
	mutedFrom  float64

	rowBars barState
	// underTop and underBottom say whether the page has content under its
	// bars, which show their scroll edges then.
	underTop, underBottom *ui.Signal[bool]
	barScrub              scrubState
	npScrub               scrubState
	backdropCache         backdropCache // the backdrop of Now Playing, as last painted
	npArt                 *artwork      // the cover whose colors Now Playing shows
	npCoverState          coverState    // the cover of Now Playing, as it is tilted and flicked
	wallState             wallState     // the wall of the queue's covers, as it is dragged
	sig                   playerSig
	quitting              bool
	relaunching           bool // the app quits to start again at once
	// agent is set while MyGoify's agent runs beside Soloist (Linux): it
	// shows the system what plays, and its icon opens the mini player, so
	// the window closing ends this process, the music playing on
	// (DESIGN.md §4.3). closed says the window closed so.
	agent  bool
	closed bool
	// mini is set in the mini player's process: links open the app on
	// their page rather than a page of its own (RunPanel).
	mini       bool
	stopClicks func() // stops the mini player's watch for clicks outside it
	// miniFly is the mini player in the flyout of the menu bar icon, while
	// it shows (macOS); miniScrub is its bar, kept apart from Now
	// Playing's, which shows in the same process.
	miniFly   *mygo.Window
	miniScrub scrubState

	settings    settings
	settingsRev *ui.Signal[int]
	updaterRev  *ui.Signal[int]
	settingsWin *mygo.Window
	updates     bool // the update plugin is used (useUpdater)
	// inline, if set, runs what post is given, as a test does by hand where
	// a window would.
	inline func(fn func())
}

// newApp makes an app with its signals, on the fake library.
func newApp() *app {
	a := &app{
		ps:             newPlayerState(),
		pal:            appPalette,
		route:          ui.NewSignal(route{}),
		historyRev:     ui.NewSignal(0),
		accountRev:     ui.NewSignal(0),
		mineRev:        ui.NewSignal(0),
		obView:         ui.NewSignal(obView{}),
		obProgress:     ui.NewSignal([2]int64{}),
		accountOpen:    ui.NewSignal(false),
		likedRev:       ui.NewSignal(0),
		toast:          ui.NewSignalFunc("", func(string, string) bool { return false }), // the same message shows again
		homeRev:        ui.NewSignal(0),
		playlists:      map[string]*music.Playlist{},
		loadingPl:      map[string]bool{},
		plErr:          map[string]string{},
		plRev:          ui.NewSignal(0),
		artists:        map[string]*artistData{},
		artistTab:      ui.NewSignal(0),
		albums:         map[string]*albumData{},
		pageRev:        ui.NewSignal(0),
		pageScroll:     ui.NewScrollState(),
		navScroll:      ui.NewScrollState(),
		pageBottomPad:  ui.NewSignal(float32(32)),
		settingsScroll: ui.NewScrollState(),
		mineCollapsed:  ui.NewSignal(false),
		savedCollapsed: ui.NewSignal(false),
		query:          ui.NewSignal(""),
		searches:       map[route]*searchData{},
		nowPlaying:     ui.NewSignal(false),
		npT:            ui.NewSignal(float32(0)),
		npPane:         ui.NewSignal(0),
		lyricScroll:    ui.NewScrollState(),
		lyricAt:        -1,
		lyricsRev:      ui.NewSignal(0),
		queueAt:        -1,
		volume:         ui.NewSignal(0.8),
		volumeOpen:     ui.NewSignal(false),
		underTop:       ui.NewSignal(false),
		underBottom:    ui.NewSignal(false),
		settingsRev:    ui.NewSignal(0),
		updaterRev:     ui.NewSignal(0),
		// Spotify answers in M2 and M3: until then, made-up music.
		lib: library.NewFake(),
	}
	a.ob.init()
	a.naming.init()
	a.deleting.init()
	a.barScrub.init()
	a.npScrub.init()
	a.miniScrub.init()
	a.npCoverState.init()
	a.wallState.init()
	return a
}

// post runs fn on the main thread, then shows what the player says. Without
// a window, as in tests, it drops fn, unless inline runs it.
func (a *app) post(fn func()) {
	run := func() {
		fn()
		a.redraw()
	}
	if a.win == nil {
		if a.inline != nil {
			a.inline(run)
		}
		return
	}
	a.win.Update(run)
}

// redraw shows what changed in the player and in the onboarding, kept
// apart from signals, as it is: after what a goroutine posts.
func (a *app) redraw() {
	a.syncPlayer()
	a.syncOnboarding()
}

// shotHook, when set, drives the app to check its design.
var shotHook func(a *app)

func (a *app) showMain() {
	if a.win != nil {
		if a.win.IsMinimized() {
			a.win.Restore()
		}
		a.win.Show()
		a.win.Focus()
		// From the menu bar alone the app may be inactive.
		mygo.App.Focus()
	}
}

// closing hides the window as it closes: music plays on, and the Dock
// icon or the tray's brings it back. A Linux desktop without a tray has
// neither, so there closing it quits, as it does if the listener says so.
func (a *app) closing(e *mygo.CloseEvent) {
	if a.quitting {
		return
	}
	e.PreventDefault()
	if a.agent {
		// The agent stays, with Soloist: this process goes.
		a.closed = true
		quitApp()
		return
	}
	if a.canHide() && !a.settings.CloseQuits {
		a.win.Hide()
	} else {
		quitApp()
	}
}

// canHide says whether something brings the window back once it hides.
func (a *app) canHide() bool { return runtime.GOOS == "darwin" || a.tray != nil }

// quitApp quits; a test sees it.
var quitApp = func() { mygo.App.Quit() }

// Run runs the app until it quits.
func Run() error {
	// One instance at a time: two both followed Soloist and sent it
	// commands. Another, started, brings this one's window up and quits.
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	a := newApp()
	a.useUpdater()
	mygo.App.WhenReady(func() {
		a.settings = loadSettings()
		if a.settings.Language != "" {
			mygo.App.SetLocale(a.settings.Language)
		}
		a.settings.applyAppearance()
		a.npPane.Set(a.lyricsPaneChosen())
		// Before the window: on Windows it lays out its content as it is
		// made, and the view asks the player what plays.
		a.art = newArtCache(a.post)
		fake := playback.NewFake()
		fake.Station = fakeStation(a.lib)
		a.backend = fake
		// The store chosen as the app starts, for as long as it runs.
		a.keep = secrets(a.settings.Spotify.SecretsInFiles)
		if lib, b, svc := connectSpotify(a.settings.Spotify, a.keep); lib != nil {
			a.lib, a.backend, a.svc, a.live = lib, b, svc, true
			useLyricSources()
		}
		a.pl = playback.New(a.post, a.backend)
		a.pl.Artwork = fetchArt
		// The agent shows the system what plays, beside Soloist.
		a.agent = a.svc != nil && agentExe() != ""
		a.pl.Quiet = a.agent
		a.pl.Changed = a.playbackChanged
		// While Spotify limits the app's calls, until when.
		a.pl.Explain = failed
		a.volume.Set(a.settings.Volume)
		a.pl.SetVolume(a.settings.Volume)
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:         mygo.App.Name(),
			Width:         1180,
			Height:        780,
			MinWidth:      680,
			MinHeight:     580,
			StateKey:      "main",
			TitleBarStyle: mygo.TitleBarHidden,
			// As tall as the edge over a page (Linux, Windows).
			TitleBarHeight: buttonsHeight,
			// Inset from the corner, within the sidebar, as macOS 26's
			// apps with a sidebar place them.
			TrafficLightPosition: &mygo.Point{X: 20, Y: 20},
			Vibrancy:             mygo.VibrancySidebar,
			BackgroundColor:      "light-dark(#ffffff, #141416)",
			Content:              ui.View(a.view),
		})
		// Now that post brings what the backend says to the window.
		a.pl.Follow()
		a.setMenu()
		a.boot()
		a.readSoloistVersion()
		// The notch player is macOS's, over its menu bar: elsewhere it would
		// hang at the top of the screen as a black box.
		if runtime.GOOS == "darwin" {
			a.notch = newNotch(a)
		}
		// From the menu bar alone, the Dock icon shows while the window
		// does.
		a.syncDock()
		a.win.OnShow(a.syncDock)
		a.win.OnHide(a.syncDock)
		// Shown or switched to the morning after, it shows the new day's.
		a.win.OnFocus(a.freshenHome)
		a.applyTray()
		// Started with a link, as the mini player opens the app on an
		// album or an artist, it opens that page.
		a.openArgs(os.Args[1:])
		if shotHook != nil {
			shotHook(a)
		}
		a.win.OnClose(a.closing)
	})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		a.quitting = true
		a.settings.Volume = a.volume.Peek()
		a.settings.save()
	})
	// Windows leaves an icon in the notification area after its app until
	// the pointer passes over it.
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		if a.tray != nil {
			a.tray.Destroy()
		}
	})
	// Once the windows have gone, so that quitting shows at once.
	mygo.App.OnLocaleChanged(func(string) {
		a.setMenu()
		// The menu bar's icon builds its menu as it is right-clicked.
		if a.tray != nil && !trayMini() {
			a.tray.SetMenu(a.trayMenu())
		}
		if a.settingsWin != nil {
			a.settingsWin.SetTitle(locales.Settings())
		}
	})
	mygo.App.OnQuit(a.leaveSoloist)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnActivate(func(bool) { a.showMain() })
	mygo.App.OnSecondInstance(func(args []string, _ string) {
		a.showMain()
		a.openArgs(args)
	})
	return mygo.App.Run()
}
