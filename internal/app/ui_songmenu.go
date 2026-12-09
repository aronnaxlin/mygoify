package app

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"mygoify/internal/music"
	"mygoify/locales"
)

// copyText puts text on the clipboard; tests replace it.
var copyText = func(text string) error { return mygo.Clipboard.Write(transfer.TextData(text)) }

// songMenu is three dots that open the menu of tr.
func (a *app) songMenu(tr *music.Track, size float32, color s.Color) ui.Element {
	b := iconButton(iconMore, size, color, locales.More())
	b.Menu(a.songItems(tr, ""))
	return b
}

// songItems builds the menu of what can be done with tr, behind its dots
// or a right click on its row: queueing it, playing its radio, copying its
// title, its title
// with its artists, or the link to its page, opening its artists' or
// album's, and, signed in, adding it to a playlist or taking it out of
// pid, the playlist it is listed in, if set.
func (a *app) songItems(tr *music.Track, pid string) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		m.Item(locales.AddToQueue()).OnClick(func() { a.addToQueue(tr) })
		m.Item(locales.StartRadio()).OnClick(func() { a.startRadio(tr.URI(), tr) })
		m.Separator()
		if a.profile != nil {
			label := locales.Like()
			if a.isLiked(tr) {
				label = locales.Unlike()
			}
			m.Item(label).OnClick(func() { a.toggleLike(tr) })
			m.Separator()
		}
		m.Item(locales.CopySongTitle()).OnClick(func() { copyText(tr.Name) })
		m.Item(locales.CopyTitleAndArtist()).OnClick(func() { copyText(tr.Name + " - " + tr.ArtistNames()) })
		m.Separator()
		m.Item(locales.CopyLink()).OnClick(func() { copyText(tr.URL()) })
		// Its artists' and album's pages, those Spotify has.
		linked := tr.Album.ID != ""
		for _, ar := range tr.Artists {
			linked = linked || ar.ID != ""
		}
		if linked {
			m.Separator()
		}
		for _, ar := range tr.Artists {
			if ar.ID != "" {
				m.Item(locales.ViewArtist(ar.Name)).OnClick(func() { a.openArtist(ar.ID) })
			}
		}
		if tr.Album.ID != "" {
			m.Item(locales.ViewAlbum(tr.Album.Name)).OnClick(func() {
				a.openPage(route{page: pageAlbum, id: tr.Album.ID})
			})
		}
		a.playlistItems(m, tr, pid)
	}
}

// addToQueue queues tr, and says with a toast whether it was.
func (a *app) addToQueue(tr *music.Track) {
	a.pl.AddToQueue(*tr, func(err error) {
		if err != nil {
			a.toast.Set(locales.AddToQueueFailed())
		} else {
			a.toast.Set(locales.AddedToQueue())
		}
	})
}
