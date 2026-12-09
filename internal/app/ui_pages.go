package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygoify/internal/music"
	"mygoify/internal/playback"
	"mygoify/locales"
)

const pagePad = 40

// columns returns how many cards of at least min DIPs fit across the page;
// read in a binding, it follows the window's width.
func (a *app) columns(min float32) int {
	return columnsAt(a.mainSize().Get().Width, min)
}

// columnsPeek is columns, as the window is now.
func (a *app) columnsPeek(min float32) int {
	return columnsAt(a.mainSize().Peek().Width, min)
}

// mainSize is the size of the main window: what follows it may be worked
// out where no window is current, as a signal another window sets
// changes it.
func (a *app) mainSize() ui.Reader[ui.Size] {
	if a.size == nil {
		a.size = ui.Current().Size()
	}
	return a.size
}

func columnsAt(w, min float32) int {
	inner := w - sidebarWidth - 2*pagePad
	return max(2, int((inner+20)/(min+20)))
}

// cardGrid lays its children out in columns at least min DIPs wide.
func (a *app) cardGrid(min float32, children func()) ui.Element {
	return ui.Box().Style(
		style.Dynamic(func() style.Attr { return style.Columns(style.Repeat(a.columns(min), style.Fr(1))) }),
		style.GapX(20), style.GapY(28),
	).Children(children)
}

func (a *app) heading(title, sub string) {
	ui.Column().Style(style.Gap(4), style.Margin(0, 0, 18, 0)).Children(func() {
		if sub != "" {
			ui.Text(sub).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(a.pal.muted), style.LetterSpacing(0.4))
		}
		ui.Text(title).Style(style.FontSize(30), style.FontWeight(700), style.LetterSpacing(-0.6))
	})
}

func (a *app) section(title string) ui.Element {
	return ui.Text(title).Style(style.FontSize(19), style.FontWeight(700), style.LetterSpacing(-0.3), style.Margin(34, 0, 14, 0))
}

func (a *app) homePage() {
	c := ui.Current()
	top, bottom := a.insets()
	// What shows: 0 loading, 1 failed, 2 loaded.
	state := ui.NewMemo(func() int {
		a.homeRev.Get()
		h := &a.home
		switch {
		case len(h.Recent) > 0 || len(h.TopTracks) > 0 || len(h.TopArtists) > 0:
			return 2
		case a.homeLoading:
			return 0
		}
		return 1
	})
	ui.DynamicOn(state.Get, func(st int) {
		if st == 1 {
			a.centered(a.homeErr, a.loadHome)
			return
		}
		ui.ScrollView().Key("home").TrackScroll(a.pageScroll).Style(
			style.Grow(1),
			style.Padding(top+pageGap, pagePad, bottom+48, pagePad),
		).ScrollbarInsets(style.Pad(top, 0, bottom, 0)).Children(func() {
			ui.Dynamic(func() {
				a.accountRev.Get()
				now := c.Now()
				hello := greeting(now)
				if a.profile != nil {
					hello = locales.GreetingNamed(hello, a.profile.Name)
				}
				a.heading(hello, locales.DateWithWeekday(now))
			})
			if st == 0 {
				a.homeSkeleton(a.pageShimmer())
			} else {
				a.homeSections()
			}
		})
	})
}

// homeSections are what the home page lists, once it has loaded.
func (a *app) homeSections() {
	ui.Dynamic(func() {
		a.homeRev.Get()
		h := &a.home
		if len(h.Recent) > 0 {
			a.section(locales.RecentPlayed())
			a.trackCards(h.Recent).Key("recent")
		}
		if len(a.mixes.list) > 0 {
			a.section(locales.MadeForYou())
			a.mixCards().Key("mixes")
		}
		if len(h.TopArtists) > 0 || len(h.TopTracks) > 0 {
			a.section(locales.Radio())
			a.radioCards(h).Key("radio")
		}
		if len(h.TopArtists) > 0 {
			a.section(locales.TopArtists())
			artists := h.TopArtists
			ui.Dynamic(func() {
				n := min(len(artists), a.columns(150))
				a.cardGrid(150, func() {
					for i := range artists[:n] {
						a.artistCard(&artists[i])
					}
				}).Key("artists")
			})
		}
		if len(h.TopTracks) > 0 {
			a.section(locales.TopTracks())
			a.trackCards(h.TopTracks).Key("top")
		}
	})
	ui.Dynamic(func() {
		a.mineRev.Get()
		if lists := append(append([]music.Playlist(nil), a.mine...), a.saved...); len(lists) > 0 {
			a.section(locales.MyPlaylists())
			a.cardGrid(168, func() {
				for i := range lists {
					a.playlistCard(&lists[i])
				}
			}).Key("playlists")
		}
	})
}

// trackCards shows a row of tracks' covers, as many as fit: the button on
// one plays the tracks from it, and the rest of it opens its album.
func (a *app) trackCards(tracks []music.Track) ui.Element {
	box := ui.Box()
	box.Children(func() {
		ui.Dynamic(func() {
			cols := a.columns(168)
			a.cardGrid(168, func() {
				for i := range tracks[:min(len(tracks), cols)] {
					tr := &tracks[i]
					a.coverCard(tr.Name, tr.Album.Images, tr.ArtistNames(), func() { a.pl.PlayQueue("", tracks, i) }, func() {
						if tr.Album.ID != "" {
							a.open(route{page: pageAlbum, id: tr.Album.ID})
						}
					}).Key(tr.ID)
				}
			})
		})
	})
	return box
}

func weekday(t time.Time) string {
	return locales.Weekday(t)
}

// playlistName returns the playlist's title, using the localized Liked Songs
// title when pl.Liked is true.
func playlistName(pl *music.Playlist) string {
	if pl.Liked {
		return locales.LikedSongs()
	}
	return pl.Name
}

// playlistCard is a square cover with the playlist's name below: it lifts
// under the pointer, where a play button shows on it.
func (a *app) playlistCard(pl *music.Playlist) {
	id := pl.ID
	a.coverCard(playlistName(pl), pl.Images, pl.Owner.Name, func() { a.loadPlaylist(id, true) }, func() {
		a.open(route{page: pagePlaylist, id: id})
	}).Key(id)
}

var cardLiftAnim = ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true, Shadow: true})

// coverCard is a playlist's card, or a track's: its cover over its name
// and a line under that. The button on the cover calls play; clicking the
// rest calls open.
func (a *app) coverCard(name string, cover music.Images, sub string, play, open func()) ui.Element {
	p := a.pal
	hovered := ui.NewSignal(false)
	// From the top: a grid stretches the cards of a row as tall as the
	// tallest, whose name or line under it takes two lines.
	card := ui.ButtonBase().Style(
		style.Direction(style.Vertical), style.Gap(10), style.Align(style.Stretch), style.Justify(style.Start),
	).FocusRing(false).Label(name)
	card.OnHover(func(in bool) { hovered.Set(in) })
	card.Children(func() {
		art := ui.Box().Style(
			style.AspectRatio(1), style.Radius(10),
			style.Dynamic(func() style.Attr {
				if hovered.Get() {
					return style.Of(
						style.Y(-3),
						style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 28, Spread: -6, Color: p.cardShade}),
					)
				}
				return style.Of(
					style.Y(0),
					style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: -2, Color: p.cardShade}),
				)
			}),
			cardLiftAnim,
		)
		art.Children(func() {
			a.coverFill(cover, 400, 10)
			a.coverPlayButton(hovered, play)
		})
		ui.Text(name).Style(style.FontSize(13), style.FontWeight(500), style.MaxLines(2), style.LineHeight(1.35))
		if sub != "" {
			ui.Text(sub).Style(style.FontSize(12), style.TextColor(p.muted), style.SingleLine(true), style.Margin(-6, 0, 0, 0))
		}
	})
	card.OnClick(open)
	return card
}

// coverFill fills its parent with a cover, its corners rounded by radius.
// The cover rounds itself rather than its parent clipping it: a clip moved
// by a transform, as a card lifting under the pointer, is drawn on the CPU.
func (a *app) coverFill(cover music.Images, px int, radius float32) {
	box := ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(radius))
	key := cover.URL(px)
	if key == "" {
		box.Style(style.Background(a.pal.hover))
		return
	}
	if art := a.art.get(key, false); art != nil {
		if art.bmp != nil {
			box.Children(func() { artImage(art.bmp, radius) })
			return
		}
		box.Style(style.Background(a.pal.hover))
		return
	}
	bmp := ui.NewMemo(func() *ui.Bitmap { return bitmap(a.art.watch(key, false)) })
	in := ui.AnimateTo(func() float32 {
		if bmp.Get() != nil {
			return 1
		}
		return 0
	}, artFade)
	box.Style(style.Background(func() style.Color {
		if in.Get() < 1 {
			return a.pal.hover
		}
		return style.Transparent
	})).Children(func() {
		ui.Show(func() bool { return bmp.Get() != nil }, func() {
			ui.Image(func() ui.ImageSource { return bmp.Get() }).Fit(ui.Cover).Style(
				style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
				style.Radius(radius),
				ui.LiveOpacity(in),
			)
		})
	})
}

var coverPlayAnim = ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true, Opacity: true})

// coverPlayButton plays a playlist or a track from its card, without
// opening it.
func (a *app) coverPlayButton(cardHovered *ui.Signal[bool], play func()) {
	btnHovered := ui.NewSignal(false)
	b := ui.ButtonBase().Key("play").Style(
		style.Position(style.Absolute), style.Bottom(10), style.Right(10),
		style.Width(38), style.Height(38), style.Radius(999),
		style.Align(style.Center), style.Justify(style.Center),
		style.Background(a.pal.accent), style.TextColor(a.pal.onAccent),
		style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 12, Spread: 0, Color: style.RGBA(0, 0, 0, 0.3)}),
		style.Dynamic(func() style.Attr {
			bh := btnHovered.Get()
			if cardHovered.Get() || bh {
				sc := float32(1)
				if bh {
					sc = 1.08
				}
				return style.Of(style.Opacity(1), style.Scale(sc), style.Y(0))
			}
			return style.Of(style.Opacity(0), style.Scale(0.8), style.Y(6))
		}),
		coverPlayAnim,
	).Label(locales.Play()).FocusRing(false)
	b.OnHover(func(in bool) { btnHovered.Set(in) })
	b.Children(func() { ui.Icon(iconPlay).Style(style.Width(15), style.Height(15), style.Margin(0, 0, 0, 2)) })
	b.OnClick(play)
}

func (a *app) playlistPage() {
	id := a.route.Peek().id
	// The page is made again as the playlist comes, or changes.
	type shown struct {
		pl  *music.Playlist
		rev int
	}
	view := ui.NewMemo(func() shown {
		rev := a.plRev.Get()
		pl := a.playlists[id]
		if pl == nil {
			rev = 0
		}
		return shown{pl, rev}
	})
	ui.DynamicOn(view.Get, func(v shown) {
		pl := v.pl
		if pl == nil {
			ui.Dynamic(func() {
				a.plRev.Get()
				if !a.loadingPl[id] {
					a.centered(a.plErr[id], func() { a.loadPlaylist(id, false) })
					return
				}
				s := a.pageShimmer()
				a.trackSkeleton(s, true, func() { a.playlistHeaderSkeleton(s) })
			})
			return
		}
		header := func() { a.playlistHeader(pl) }
		switch {
		case pl.Hidden:
			// Spotify lists none of its tracks: it plays as a whole.
			a.trackRows(nil, true, header, func() {
				ui.Text(locales.PlaylistTracksNotProvided()).Style(style.FontSize(13), style.TextColor(a.pal.muted), style.Margin(8, 12))
			})
		case pl.Liked:
			a.trackRows(pl.Tracks, true, header, a.likedFoot)
		default:
			a.trackRows(pl.Tracks, true, header)
		}
	})
}

// likedFoot ends the liked songs shown, loading the page after them as it
// comes near, with rows of the skeleton in their place while it loads.
func (a *app) likedFoot() {
	ui.Dynamic(func() {
		a.likedRev.Get()
		pg := a.likedPage
		switch {
		case pg.loading:
			a.trackRowSkeletons(a.pageShimmer(), true, 4)
		case pg.more || pg.err != "":
			a.pageFoot(func() paged { a.likedRev.Get(); return a.likedPage }, a.moreLiked)
		}
	})
}

// pageContext names what the page shown plays its tracks within, as
// Spotify plays an album or a playlist, or "" for a list of tracks alone.
func (a *app) pageContext() string {
	r := a.route.Peek()
	switch r.page {
	case pagePlaylist:
		if pl := a.playlists[r.id]; pl != nil {
			return pl.URI()
		}
	case pageAlbum:
		return "spotify:album:" + r.id
	}
	return ""
}

func (a *app) playlistHeader(pl *music.Playlist) {
	p := a.pal
	art := a.headerArt()
	ui.Row().Style(style.Gap(28), style.Align(style.End), style.Padding(0, 0, 26, 0)).Children(func() {
		ui.Box().Style(style.Width(art), style.Height(art), style.Radius(14), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: p.cardShade})).Children(func() {
			a.coverFill(pl.Images, 600, 14)
		})
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
			ui.Text(locales.Playlist()).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.muted))
			ui.Text(playlistName(pl)).Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.MaxLines(2), style.LineHeight(1.2))
			var meta []string
			if pl.Owner.Name != "" {
				meta = append(meta, pl.Owner.Name)
			}
			meta = append(meta, locales.TrackCount(pl.TrackCount))
			ui.Text(strings.Join(meta, " · ")).Style(style.FontSize(13), style.TextColor(p.muted))
			if d := strings.TrimSpace(pl.Description); d != "" {
				ui.Text(strings.ReplaceAll(d, "\n", " ")).Style(style.FontSize(12.5), style.TextColor(p.muted), style.MaxLines(2), style.LineHeight(1.45), style.Margin(2, 0, 0, 0))
			}
			ui.Row().Style(style.Gap(10), style.Wrap(true), style.Margin(10, 0, 0, 0)).Children(func() {
				pillButton(iconPlay, locales.Play(), p.accent, p.onAccent).Key("play").OnClick(func() {
					if a.pl.Shuffle() {
						a.pl.ToggleShuffle()
					}
					a.pl.PlayQueue(pl.URI(), pl.Tracks, firstPlayable(pl.Tracks))
				})
				pillButton(iconShuffle, locales.Shuffle(), p.subtle, p.text).Key("shuffle").OnClick(func() {
					if !a.pl.Shuffle() {
						a.pl.ToggleShuffle()
					}
					a.pl.PlayQueue(pl.URI(), pl.Tracks, randomPlayable(pl.Tracks))
				})
				ui.Dynamic(func() {
					a.mineRev.Get()
					if mine := a.editable(pl.ID); mine != nil {
						more := iconButton(iconMore, 18, p.muted, locales.More()).Key("more")
						more.Menu(func(m *ui.Menu) {
							m.Item(locales.RenamePlaylistEllipsis()).OnClick(func() { a.startRename(mine) })
							m.Separator()
							m.Item(locales.DeletePlaylistEllipsis()).OnClick(func() { a.confirmDelete(mine) })
						})
					}
				})
			})
		})
	})
}

type trackListItem struct {
	kind int // 0 header, 1 track, 2 footer
	idx  int
	id   string
}

// trackRows lists tracks under a header, which scrolls with them; a click
// plays the list from the track clicked.
func (a *app) trackRows(tracks []music.Track, covers bool, header func(), footer ...func()) {
	// A song's menu can take it out of the playlist it is listed in.
	var pid string
	if r := a.route.Peek(); r.page == pagePlaylist {
		pid = r.id
	}
	top, bottom := a.insets()
	items := make([]trackListItem, 0, len(tracks)+1+len(footer))
	items = append(items, trackListItem{kind: 0})
	for i := range tracks {
		items = append(items, trackListItem{kind: 1, idx: i, id: tracks[i].ID})
	}
	for i := range footer {
		items = append(items, trackListItem{kind: 2, idx: i})
	}
	ui.List(items, func(it trackListItem) trackListItem { return it }, func(it trackListItem, _ ui.ListRow) {
		switch it.kind {
		case 0:
			ui.Column().Children(header)
		case 1:
			a.trackRow(tracks, it.idx, covers, pid)
		case 2:
			footer[it.idx]()
		}
	}).Style(
		style.Grow(1),
		style.Padding(top+pageGap, pagePad-12, bottom+32, pagePad-12),
	).Key(a.route.Peek()).TrackScroll(a.pageScroll).ScrollbarInsets(style.Pad(top, 0, bottom, 0))
}

// sameTrack reports whether two tracks are one.
func sameTrack(x, y *music.Track) bool {
	return x != nil && y != nil && x.ID == y.ID
}

// trackRow is a row of the list tracks, its track i, which plays the list
// from there as it's clicked: twice, as in Spotify's own app, or once if
// the listener chose so.
func (a *app) trackRow(tracks []music.Track, i int, covers bool, pid string) {
	sz := ui.Current().Size()
	p := a.pal
	tr := &tracks[i]
	hovered := ui.NewSignal(false)
	playing := ui.NewMemo(func() bool {
		return sameTrack(a.ps.track.Get(), tr)
	})
	liked := ui.NewMemo(func() bool {
		a.likedRev.Get()
		return a.isLiked(tr)
	})
	// An album's page has no column of the album its songs are on.
	isAlbumPage := a.route.Peek().page == pageAlbum
	wide := ui.NewMemo(func() bool {
		return !isAlbumPage && sz.Get().Width-sidebarWidth > 820
	})

	row := ui.ButtonBase().Key(tr.ID).Style(
		style.Height(54), style.Padding(0, 12, 0, 12), style.Gap(14), style.Radius(10), style.Align(style.Center),
		style.Background(func() style.Color {
			if playing.Get() {
				return p.accent.Alpha(0.09)
			}
			return style.Transparent
		}),
		style.Hover(style.Background(p.hover)),
		hoverColor100,
	).FocusRing(false).Label(tr.Name).ContextMenu(a.songItems(tr, pid))
	row.OnHover(func(in bool) { hovered.Set(in) })
	if !tr.Playable() {
		row.Style(style.Opacity(0.42))
	}
	a.wantLike(tr.ID)
	row.Children(func() {
		ui.Box().Style(style.Width(26), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Dynamic(func() {
				switch {
				case playing.Get():
					a.nowPlayingBars()
				case hovered.Get() && tr.Playable():
					ui.Icon(iconPlay).Style(style.Width(13), style.Height(13), style.TextColor(p.text))
				default:
					ui.Textf("%d", i+1).Style(style.FontSize(13), style.FontFeatures("tnum"), style.TextColor(p.faint))
				}
			})
		})
		if covers {
			a.cover(tr.Album.Images, 96, 38, 6)
		}
		ui.Column().Style(style.Grow(3), style.Basis(0), style.MinWidth(0), style.Gap(3)).Children(func() {
			ui.Text(tr.Name).Style(style.FontSize(14), style.FontWeight(500), style.SingleLine(true))
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				if tr.Explicit {
					ui.Text("E").Style(style.FontSize(9), style.FontWeight(800), style.TextColor(p.muted), style.Padding(0, 4), style.Radius(3), style.Background(p.hover)).Label(locales.ExplicitContent())
				}
				a.artistLinks(tr, p.muted, p.text).Style(style.FontSize(12.5), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
			})
		})
		ui.Show(wide, func() {
			ui.RichText(func() {
				if tr.Album.ID == "" {
					ui.Text(tr.Album.Name)
				} else {
					a.link(tr.Album.Name, p.muted, p.text, route{page: pageAlbum, id: tr.Album.ID})
				}
			}).Style(style.Grow(2), style.Basis(0), style.MinWidth(0), style.FontSize(12.5), style.TextColor(p.muted), style.SingleLine(true))
		})
		// A liked song's heart shows; the others' as the pointer is on them.
		ui.Box().Style(style.Width(32), style.Height(32), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Show(func() bool { return liked.Get() || hovered.Get() }, func() {
				a.likeButton(tr, 15, p.muted).Key("like")
			})
		})
		ui.Text(clock(tr.Length())).Style(style.FontSize(12.5), style.FontFeatures("tnum"), style.TextColor(p.faint), style.Width(44), style.TextAlign(style.End))
	})
	play := func() {
		if tr.Playable() {
			a.pl.PlayQueue(a.pageContext(), tracks, i)
		}
	}
	a.onRowPlay(row, play)
}

// onRowPlay calls play as a song's row is clicked to play it: twice, as in
// Spotify's own app, or once if the listener chose so.
func (a *app) onRowPlay(row ui.Element, play func()) {
	row.OnClick(func() {
		if a.settings.ClickPlays {
			play()
		}
	})
	row.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 && !a.settings.ClickPlays {
			play()
		}
	})
}

// nowPlayingBars dance in the row of the track playing.
func (a *app) nowPlayingBars() {
	color := a.pal.accent
	el := ui.Box().Style(style.Width(16), style.Height(14)).Draw(func(p *ui.Painter, r ui.Rect) {
		lv, live := a.pl.Levels()
		a.rowBars.step(p.Now(), lv, live)
		drawBars(p, r, &a.rowBars, 4, p.Theme().Resolve(color), 2.5)
		if live || a.rowBars.group(0, playback.Bands) > 0.01 {
			p.AnimationFrame()
		}
	})
	ui.Effect(func() {
		a.ps.playing.Get()
		el.Repaint()
	})
}
