package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygoify/internal/music"
	"mygoify/locales"
)

// artistLinks shows a track's artists as its credits read, each a link to
// their page in color, brightening to hover under the pointer, and then,
// with album, a link to its album. An artist Spotify has no page for,
// credited by name alone, is plain text.
func (a *app) artistLinks(tr *music.Track, color, hover style.Color, album ...bool) ui.Element {
	return ui.RichText(func() {
		for i, ar := range tr.Artists {
			if i > 0 {
				ui.Text(", ")
			}
			switch {
			case ar.ID != "":
				a.link(ar.Name, color, hover, route{page: pageArtist, id: ar.ID})
			default:
				ui.Text(ar.Name)
			}
		}
		if len(album) > 0 && album[0] && tr.Album.Name != "" {
			ui.Text(" — ")
			switch {
			case tr.Album.ID != "":
				a.link(tr.Album.Name, color, hover, route{page: pageAlbum, id: tr.Album.ID})
			default:
				ui.Text(tr.Album.Name)
			}
		}
	}).Style(style.TextColor(color))
}

// link is text in a RichText that opens a page.
func (a *app) link(text string, color, hover style.Color, r route) {
	ui.Link(text, "").Style(
		style.TextColor(color),
		style.Hover(style.TextColor(hover)),
	).OnClick(func() { a.openPage(r) })
}

// openPage opens a page in the main window, from wherever a link to it
// shows: over Now Playing, which closes, or the notch.
func (a *app) openPage(r route) {
	if a.mini {
		// The app opens on it, and the mini player goes.
		if uri := r.uri(); uri != "" {
			openApp(uri)
			a.closeMini()
		}
		return
	}
	// From the menu bar's mini player, which goes as the page opens.
	if a.miniFly != nil {
		a.closeMini()
	}
	a.open(r)
	a.showMain()
}

// openArtist opens an artist's page in the main window.
func (a *app) openArtist(id string) { a.openPage(route{page: pageArtist, id: id}) }

// artistData is what the app has of an artist: who they are, with their
// most popular songs, and their albums once asked for.
type artistData struct {
	profile    *music.ArtistProfile
	loading    bool
	err        string
	albums     []music.AlbumProfile
	albumsPage paged
	following  bool // a follow or unfollow is on its way
}

// What an artist's page lists: their most popular songs, or their albums.
const (
	artistHot = iota
	artistAlbums
)

// albumsPage is how many albums load at a time.
const albumsPage = 30

func (a *app) artist(id string) *artistData {
	d := a.artists[id]
	if d == nil {
		d = &artistData{}
		a.artists[id] = d
	}
	return d
}

// loadArtist loads an artist's page, and what it lists.
func (a *app) loadArtist(id string) {
	d := a.artist(id)
	if a.artistTab.Peek() == artistAlbums && !d.albumsPage.loaded {
		a.loadAlbums(id)
	}
	if d.profile != nil || d.loading {
		return
	}
	d.loading, d.err = true, ""
	bump(a.pageRev)
	go func() {
		ar, err := a.lib.Artist(id)
		a.post(func() {
			d.loading = false
			if err != nil {
				d.err = failed(err, locales.ArtistLoadFailed())
			} else {
				d.profile = ar
			}
			bump(a.pageRev)
		})
	}()
}

// loadAlbums loads the next page of an artist's albums.
func (a *app) loadAlbums(id string) {
	d := a.artist(id)
	if d.albumsPage.loading {
		return
	}
	d.albumsPage.loading, d.albumsPage.err = true, ""
	bump(a.pageRev)
	offset := len(d.albums)
	go func() {
		albums, more, err := a.lib.ArtistAlbums(id, albumsPage, offset)
		a.post(func() {
			d.albumsPage.loading = false
			if err != nil {
				d.albumsPage.err = failed(err, locales.AlbumLoadFailed())
			} else {
				d.albums = append(d.albums, albums...)
				d.albumsPage.loaded, d.albumsPage.more = true, more && len(albums) > 0
			}
			bump(a.pageRev)
		})
	}()
}

// toggleFollow follows an artist, or unfollows them, at once, going back if
// Spotify refuses. Signed out, it asks the listener to sign in.
func (a *app) toggleFollow(id string) {
	d := a.artist(id)
	if d.profile == nil || d.following {
		return
	}
	if a.profile == nil {
		a.openOnboarding()
		return
	}
	ar := d.profile
	follow := !ar.Followed
	ar.Followed, d.following = follow, true
	bump(a.pageRev)
	go func() {
		err := a.lib.FollowArtist(id, follow)
		a.post(func() {
			d.following = false
			switch {
			case err != nil:
				ar.Followed = !follow
				a.toast.Set(locales.ActionFailed())
			case follow:
				a.toast.Set(locales.Following())
			default:
				a.toast.Set(locales.Unfollowed())
			}
			bump(a.pageRev)
		})
	}()
}

// artistPage shows who an artist is over their most popular songs, or
// their albums.
func (a *app) artistPage() {
	id := a.route.Peek().id
	a.loadArtist(id)
	// The page is made again as what it shows comes, or the tab changes.
	type artistView struct {
		loaded bool
		tab    int
	}
	view := ui.NewMemo(func() artistView {
		a.pageRev.Get()
		return artistView{a.artist(id).profile != nil, a.artistTab.Get()}
	})
	ui.DynamicOn(view.Get, func(v artistView) {
		d := a.artist(id)
		if !v.loaded {
			ui.Dynamic(func() {
				a.pageRev.Get()
				if !d.loading && d.profile == nil {
					a.centered(d.err, func() { a.loadArtist(id) })
					return
				}
				s := a.pageShimmer()
				a.trackSkeleton(s, true, func() { a.artistHeaderSkeleton(s) })
			})
			return
		}
		header := func() { a.artistHeader(d) }
		if v.tab == artistAlbums {
			a.scrollPage(func() {
				header()
				ui.Dynamic(func() {
					a.pageRev.Get()
					a.albumGrid(d.albums)
				})
				a.pageFoot(func() paged { a.pageRev.Get(); return d.albumsPage }, func() { a.loadAlbums(id) })
				ui.Show(func() bool {
					a.pageRev.Get()
					return d.albumsPage.loaded && len(d.albums) == 0
				}, func() { a.empty(locales.NoAlbums()) })
			})
			return
		}
		a.trackRows(d.profile.Songs, true, header)
	})
}

// scrollPage scrolls a page of cards and rows, inset as one of tracks is:
// a tab of a page that lists tracks puts its header in the same place.
func (a *app) scrollPage(content func()) {
	top, bottom := a.insets()
	ui.ScrollView().Key(a.route.Peek()).TrackScroll(a.pageScroll).Style(
		style.Grow(1),
		style.Padding(top+pageGap, pagePad-12, bottom+32, pagePad-12),
	).ScrollbarInsets(style.Pad(top, 0, bottom, 0)).Children(content)
}

// empty says a list has nothing in it.
func (a *app) empty(msg string) {
	ui.Text(msg).Style(style.FontSize(13), style.TextColor(a.pal.muted), style.Padding(40, 0), style.AlignSelf(style.Center))
}

func (a *app) artistHeader(d *artistData) {
	p := a.pal
	ar := d.profile
	// What the buttons play: the most popular songs.
	songs := ar.Songs
	ui.Row().Style(style.Gap(28), style.Align(style.End), style.Padding(0, 0, 8, 0)).Children(func() {
		photo := a.headerArt()
		ui.Box().Style(style.Width(photo), style.Height(photo), style.Radius(photo/2), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: p.cardShade})).Children(func() {
			a.coverFill(ar.Images, 600, photo/2)
		})
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
			ui.Text(locales.Artist()).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.muted))
			ui.Text(ar.Name).Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.MaxLines(2), style.LineHeight(1.2))
			if len(ar.Genres) > 0 {
				ui.Text(strings.Join(ar.Genres, " · ")).Style(style.FontSize(13), style.TextColor(p.muted))
			}
			ui.Row().Style(style.Gap(10), style.Wrap(true), style.Margin(10, 0, 0, 0)).Children(func() {
				pillButton(iconPlay, locales.Play(), p.accent, p.onAccent).Key("play").OnClick(func() {
					if a.pl.Shuffle() {
						a.pl.ToggleShuffle()
					}
					a.pl.PlayQueue("", songs, firstPlayable(songs))
				})
				pillButton(iconShuffle, locales.Shuffle(), p.subtle, p.text).Key("shuffle").OnClick(func() {
					if !a.pl.Shuffle() {
						a.pl.ToggleShuffle()
					}
					a.pl.PlayQueue("", songs, randomPlayable(songs))
				})
				pillButton(iconRadio, locales.Radio(), p.subtle, p.text).Key("radio").OnClick(func() {
					a.startRadio(ar.URI(), nil)
				})
				pillButtonDyn(
					func() *ui.SVG {
						a.pageRev.Get()
						if ar.Followed {
							return iconCheck
						}
						return iconPlus
					},
					func() string {
						a.pageRev.Get()
						if ar.Followed {
							return locales.Following()
						}
						return locales.Follow()
					},
					p.subtle, p.text,
				).Key("follow").OnClick(func() { a.toggleFollow(ar.ID) })
			})
		})
	})
	ui.Row().Style(style.Align(style.Center), style.Margin(34, 0, 14, 0)).Children(func() {
		ui.Text(func() string {
			if a.artistTab.Get() == artistAlbums {
				return locales.Albums()
			}
			return locales.PopularSongs()
		}).Style(style.FontSize(19), style.FontWeight(700), style.LetterSpacing(-0.3))
		ui.Spacer()
		segmented(a.artistTab, func(v int) {
			a.artistTab.Set(v)
			a.loadArtist(ar.ID)
		}, locales.Popular(), locales.Albums())
	})
}

func (a *app) artistHeaderSkeleton(s shimmer) {
	art := a.headerArt()
	ui.Row().Style(style.Gap(28), style.Align(style.End), style.Padding(0, 0, 8, 0)).Children(func() {
		s.bone(art/2).Style(style.Width(art), style.Height(art))
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
			s.text(12, 1.3).Style(style.Width(24))
			s.text(30, 1.2).Style(style.Width(style.Percent(32)))
			s.text(13, 1.3).Style(style.Width(160))
			ui.Column().Style(style.Margin(2, 0, 0, 0)).Children(func() {
				s.text(12.5, 1.45).Style(style.Width(style.Percent(78)))
				s.text(12.5, 1.45).Style(style.Width(style.Percent(52)))
			})
			ui.Row().Style(style.Gap(10), style.Wrap(true), style.Margin(10, 0, 0, 0)).Children(func() {
				s.bone(18).Style(style.Width(92), style.Height(36))
				s.bone(18).Style(style.Width(120), style.Height(36))
			})
		})
	})
	a.section(locales.Songs())
}
