package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygoify/internal/music"
	"mygoify/locales"
)

// searchLimit is how many results load at a time: as many as Spotify
// gives, in Development Mode.
const searchLimit = 10

// searchKinds are the kinds of search, as their tabs show them.
func searchKinds() []struct {
	kind  music.SearchType
	label string
} {
	return []struct {
		kind  music.SearchType
		label string
	}{
		{music.SearchTracks, locales.SearchTracks()},
		{music.SearchArtists, locales.SearchArtists()},
		{music.SearchAlbums, locales.SearchAlbums()},
		{music.SearchPlaylists, locales.SearchPlaylists()},
	}
}

// searchData is what a search found, as far as its pages have loaded.
type searchData struct {
	res  music.SearchResult
	page paged
}

// search searches for q, of the kind last searched for, or opens what q
// names, a link to Spotify.
func (a *app) search(q string) {
	q = strings.TrimSpace(q)
	if q == "" || a.openLink(q) {
		return
	}
	a.searchFor(route{page: pageSearch, query: q, kind: a.searched.kind})
}

// searchFor opens the page of a search, remembering its query. Searched
// for again, it loads anew.
func (a *app) searchFor(r route) {
	a.rememberSearch(r.query)
	if r == a.route.Peek() {
		a.nowPlaying.Set(false)
		a.loadSearch(r, true)
		return
	}
	a.open(r)
}

// loadSearch loads the first page of a search, unless it has, or again.
func (a *app) loadSearch(r route, again bool) {
	if a.searches[r] != nil && !again {
		return
	}
	d := &searchData{}
	a.searches[r] = d
	bump(a.pageRev)
	a.moreResults(r, d)
}

// moreResults loads the next page of a search. A search done again has
// new data, so the last one's pages land where nothing shows them.
func (a *app) moreResults(r route, d *searchData) {
	if d.page.loading {
		return
	}
	d.page.loading, d.page.err = true, ""
	bump(a.pageRev)
	offset := d.res.Len() + d.res.Skipped
	go func() {
		res, err := a.lib.Search(r.query, r.kind, searchLimit, offset)
		a.post(func() {
			d.page.loading = false
			if err != nil {
				d.page.err = failed(err, locales.SearchFailed())
				bump(a.pageRev)
				return
			}
			d.res.Append(res)
			d.page.loaded, d.page.more = true, res.Len() > 0 && res.More
			bump(a.pageRev)
		})
	}()
}

// searchHistoryLimit is how many searches the history keeps.
const searchHistoryLimit = 20

// rememberSearch puts q first in the history of searches, once.
func (a *app) rememberSearch(q string) {
	history := []string{q}
	for _, s := range a.settings.SearchHistory {
		if s != q && len(history) < searchHistoryLimit {
			history = append(history, s)
		}
	}
	a.settings.SearchHistory = history
	a.settings.save()
	bump(a.settingsRev)
}

func (a *app) clearSearchHistory() {
	a.settings.SearchHistory = nil
	a.settings.save()
	bump(a.settingsRev)
}

func (a *app) searchPage() {
	r := a.route.Peek()
	if a.searches[r] == nil {
		a.loadSearch(r, false)
	}
	ui.Dynamic(func() {
		a.pageRev.Get()
		d := a.searches[r]
		if d == nil {
			return
		}
		header := func() { a.searchHeader(r) }
		more := func() { a.moreResults(r, d) }
		if r.kind == music.SearchTracks {
			if !d.page.loaded && d.page.loading {
				a.trackSkeleton(a.pageShimmer(), true, header)
				return
			}
			a.trackRows(d.res.Tracks, true, header, func() {
				a.pageFoot(func() paged { a.pageRev.Get(); return d.page }, more)
				a.searchEmpty(d)
			})
			return
		}
		a.scrollPage(func() {
			header()
			res := &d.res
			switch r.kind {
			case music.SearchArtists:
				ui.Box().Style(
					style.Dynamic(func() style.Attr { return style.Columns(style.Repeat(a.columns(132), style.Fr(1))) }),
					style.GapX(20), style.GapY(28),
				).Children(func() {
					for i := range res.Artists {
						a.artistCard(&res.Artists[i])
					}
				})
			case music.SearchAlbums:
				a.albumGrid(res.Albums)
			case music.SearchPlaylists:
				ui.Box().Style(
					style.Dynamic(func() style.Attr { return style.Columns(style.Repeat(a.columns(156), style.Fr(1))) }),
					style.GapX(20), style.GapY(28),
				).Children(func() {
					for i := range res.Playlists {
						a.playlistCard(&res.Playlists[i])
					}
				})
			}
			if !d.page.loaded && d.page.loading {
				a.playlistCardsSkeleton(a.pageShimmer(), a.columnsPeek(156), 156)
				return
			}
			a.pageFoot(func() paged { a.pageRev.Get(); return d.page }, more)
			a.searchEmpty(d)
		})
	})
}

func (a *app) searchEmpty(d *searchData) {
	if d.page.loaded && d.res.Len() == 0 {
		a.empty(locales.NoResultsFound())
	}
}

// searchHeader is what was searched for, and the tabs of what it may look
// for instead. Spotify says not how many it found.
func (a *app) searchHeader(r route) {
	kinds := searchKinds()
	at := 0
	labels := make([]string, len(kinds))
	for i, k := range kinds {
		if k.kind == r.kind {
			at = i
		}
		labels[i] = k.label
	}
	a.heading("“"+r.query+"”", locales.Search())
	ui.Row().Style(style.Margin(0, 0, 18, 0)).Children(func() {
		sel := ui.NewSignal(at)
		segmented(sel, func(v int) {
			next := r
			next.kind = kinds[v].kind
			a.show(next)
		}, labels...)
	})
}

// artistCard is an artist's round photo over their name, opening their page.
func (a *app) artistCard(ar *music.ArtistProfile) {
	p := a.pal
	id := ar.ID
	hovered := ui.NewSignal(false)
	card := ui.ButtonBase().Key(id).Style(style.Direction(style.Vertical), style.Gap(10), style.Align(style.Stretch)).FocusRing(false).Label(ar.Name)
	card.OnHover(func(in bool) { hovered.Set(in) })
	card.Children(func() {
		art := ui.Box().Style(
			style.AspectRatio(1), style.Radius(999),
			style.Dynamic(func() style.Attr {
				if hovered.Get() {
					return style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 28, Spread: -6, Color: p.cardShade})
				}
				return style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: -2, Color: p.cardShade})
			}),
		)
		art.Children(func() { a.coverFill(ar.Images, 400, 999) })
		ui.Text(ar.Name).Style(style.FontSize(13), style.FontWeight(500), style.SingleLine(true), style.AlignSelf(style.Center))
	})
	card.OnClick(func() {
		a.open(route{page: pageArtist, id: id})
	})
}
