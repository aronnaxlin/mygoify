package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygoify/internal/music"
	"mygoify/locales"
)

// albumData is what the app has of an album.
type albumData struct {
	album   *music.AlbumProfile
	loading bool
	err     string
	saving  bool // a save or its undoing is on its way
}

func (a *app) loadAlbum(id string) {
	d := a.albums[id]
	if d == nil {
		d = &albumData{}
		a.albums[id] = d
	}
	if d.album != nil || d.loading {
		return
	}
	d.loading, d.err = true, ""
	bump(a.pageRev)
	go func() {
		al, err := a.lib.Album(id)
		a.post(func() {
			d.loading = false
			if err != nil {
				d.err = failed(err, locales.AlbumLoadFailed())
			} else {
				d.album = al
			}
			bump(a.pageRev)
		})
	}()
}

func (a *app) albumPage() {
	id := a.route.Peek().id
	a.loadAlbum(id)
	loaded := ui.NewMemo(func() bool {
		a.pageRev.Get()
		return a.albums[id].album != nil
	})
	ui.DynamicOn(loaded.Get, func(loaded bool) {
		d := a.albums[id]
		if !loaded {
			ui.Dynamic(func() {
				a.pageRev.Get()
				if !d.loading {
					a.centered(d.err, func() { a.loadAlbum(id) })
					return
				}
				s := a.pageShimmer()
				a.trackSkeleton(s, false, func() { a.playlistHeaderSkeleton(s) })
			})
			return
		}
		a.trackRows(d.album.Songs, false, func() { a.albumHeader(d.album) }, func() { a.albumFooter(d.album) })
	})
}

// albumKind names what an album is: an album, a single or a compilation.
func albumKind(al *music.AlbumProfile) string {
	switch al.Kind {
	case music.SingleKind:
		return locales.Single()
	case music.CompilationKind:
		return locales.Compilation()
	}
	return locales.Album()
}

// albumLength says how long an album plays, to the minute: "1 小时 2 分钟".
func albumLength(d time.Duration) string {
	m := int((d + 30*time.Second) / time.Minute)
	if m < 60 {
		return locales.LengthMinutes(fmt.Sprint(m))
	}
	return locales.LengthHoursMinutes(fmt.Sprint(m/60), fmt.Sprint(m%60))
}

// albumFooter ends an album's songs with when it came out and its
// copyrights, as small print.
func (a *app) albumFooter(al *music.AlbumProfile) {
	ui.Column().Style(style.Padding(24, 12, 8, 12), style.Gap(3)).Children(func() {
		if al.Released != "" {
			ui.Text(al.Released).Style(style.FontSize(12.5), style.FontFeatures("tnum"), style.TextColor(a.pal.muted), style.Margin(0, 0, 4, 0))
		}
		for _, cr := range al.Copyrights {
			ui.Text(cr).Style(style.FontSize(11.5), style.TextColor(a.pal.faint))
		}
	})
}

// toggleAlbumSaved saves an album to the listener's library, or takes it
// out, at once, going back if Spotify refuses. Signed out, it asks the
// listener to sign in.
func (a *app) toggleAlbumSaved(id string) {
	d := a.albums[id]
	if d == nil || d.album == nil || d.saving {
		return
	}
	if a.profile == nil {
		a.openOnboarding()
		return
	}
	al := d.album
	save := !al.Saved
	al.Saved, d.saving = save, true
	bump(a.pageRev)
	go func() {
		err := a.lib.SaveAlbum(id, save)
		a.post(func() {
			d.saving = false
			defer bump(a.pageRev)
			switch {
			case err != nil:
				al.Saved = !save
				a.toast.Set(locales.ActionFailed())
				return
			case save:
				a.toast.Set(locales.SavedToLibrary())
			default:
				a.toast.Set(locales.RemovedFromLibrary())
			}
			// Their page lists it, or doesn't, as it loads anew.
			a.savedAlbums, a.savedAlbumsPage = nil, paged{}
		})
	}()
}

func (a *app) albumHeader(al *music.AlbumProfile) {
	p := a.pal
	art := a.headerArt()
	ui.Row().Style(style.Gap(28), style.Align(style.End), style.Padding(0, 0, 26, 0)).Children(func() {
		ui.Box().Style(style.Width(art), style.Height(art), style.Radius(14), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: p.cardShade})).Children(func() {
			a.coverFill(al.Images, 600, 14)
		})
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
			ui.Text(albumKind(al)).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.muted))
			ui.Text(al.Name).Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.MaxLines(2), style.LineHeight(1.2))
			ui.RichText(func() {
				for i, ar := range al.Artists {
					if i > 0 {
						ui.Text(", ")
					}
					a.link(ar.Name, p.muted, p.text, route{page: pageArtist, id: ar.ID})
				}
				meta := locales.TrackCountDot(len(al.Songs))
				if al.Released != "" {
					meta = " · " + al.Released + meta
				}
				if n := al.Length(); n > 0 {
					meta += " · " + albumLength(n)
				}
				ui.Text(meta)
			}).Style(style.FontSize(13), style.TextColor(p.muted))
			if al.Label != "" {
				ui.Text(al.Label).Style(style.FontSize(12.5), style.TextColor(p.muted), style.SingleLine(true), style.Margin(2, 0, 0, 0))
			}
			ui.Row().Style(style.Gap(10), style.Wrap(true), style.Margin(10, 0, 0, 0)).Children(func() {
				pillButton(iconPlay, locales.Play(), p.accent, p.onAccent).Key("play").OnClick(func() {
					if a.pl.Shuffle() {
						a.pl.ToggleShuffle()
					}
					a.pl.PlayQueue(al.URI(), al.Songs, firstPlayable(al.Songs))
				})
				pillButtonDyn(
					func() *ui.SVG {
						a.pageRev.Get()
						if al.Saved {
							return iconCheck
						}
						return iconPlus
					},
					func() string {
						a.pageRev.Get()
						if al.Saved {
							return locales.AlbumSaved()
						}
						return locales.SaveAlbum()
					},
					p.subtle, p.text,
				).Key("save").OnClick(func() { a.toggleAlbumSaved(al.ID) })
			})
		})
	})
}

// albumGrid shows albums as cards, each opening its page.
func (a *app) albumGrid(albums []music.AlbumProfile) {
	ui.Box().Style(
		style.Dynamic(func() style.Attr { return style.Columns(style.Repeat(a.columns(156), style.Fr(1))) }),
		style.GapX(20), style.GapY(28),
	).Children(func() {
		for i := range albums {
			a.albumCard(&albums[i])
		}
	})
}

// albumCard is an album's cover, lifting under the pointer, over its name
// and the year it came out.
func (a *app) albumCard(al *music.AlbumProfile) {
	p := a.pal
	id := al.ID
	hovered := ui.NewSignal(false)
	card := ui.ButtonBase().Key(id).Style(style.Direction(style.Vertical), style.Gap(10), style.Align(style.Stretch)).FocusRing(false).Label(al.Name)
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
		art.Children(func() { a.coverFill(al.Images, 400, 10) })
		ui.Text(al.Name).Style(style.FontSize(13), style.FontWeight(500), style.MaxLines(2), style.LineHeight(1.35))
		var meta []string
		if a.route.Peek().page != pageArtist {
			meta = append(meta, al.ArtistNames())
		}
		if y := al.Year(); y != "" {
			meta = append(meta, y)
		}
		ui.Text(strings.Join(meta, " · ")).Style(style.FontSize(12), style.TextColor(p.muted), style.SingleLine(true), style.Margin(-6, 0, 0, 0))
	})
	card.OnClick(func() { a.open(route{page: pageAlbum, id: id}) })
}

// savedAlbumsPage is how many of the listener's saved albums load at a time.
const savedAlbumsPage = 50

// loadSavedAlbums loads the next page of the albums the listener saved.
func (a *app) loadSavedAlbums() {
	if a.savedAlbumsPage.loading {
		return
	}
	a.savedAlbumsPage.loading, a.savedAlbumsPage.err = true, ""
	bump(a.pageRev)
	offset := len(a.savedAlbums)
	go func() {
		albums, more, err := a.lib.SavedAlbums(savedAlbumsPage, offset)
		a.post(func() {
			a.savedAlbumsPage.loading = false
			if err != nil {
				a.savedAlbumsPage.err = failed(err, locales.SavedAlbumsLoadFailed())
			} else {
				a.savedAlbums = append(a.savedAlbums, albums...)
				a.savedAlbumsPage.loaded, a.savedAlbumsPage.more = true, more && len(albums) > 0
			}
			bump(a.pageRev)
		})
	}()
}

// savedAlbumsView lists the albums the listener saved, the latest first.
func (a *app) savedAlbumsView() {
	a.scrollPage(func() {
		ui.Text(locales.SavedAlbums()).Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.Margin(0, 0, 20, 0))
		ui.Dynamic(func() {
			a.pageRev.Get()
			a.albumGrid(a.savedAlbums)
			if a.savedAlbumsPage.loaded && len(a.savedAlbums) == 0 {
				a.empty(locales.NoSavedAlbums())
			}
		})
		a.pageFoot(func() paged { a.pageRev.Get(); return a.savedAlbumsPage }, a.loadSavedAlbums)
	})
}
