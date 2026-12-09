package app

import (
	"errors"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygoify/internal/library"
	"mygoify/internal/music"
	"mygoify/locales"
)

// The listener's own playlists: making them, renaming them, deleting them,
// and adding songs to them or taking songs out.

// nameDialog asks for a playlist's name: a new one's, or one's new name.
type nameDialog struct {
	open   *ui.Signal[bool]
	name   *ui.Signal[string]
	rev    *ui.Signal[int] // bumped as rename or busy change
	rename string          // the playlist renamed, or 0 to make one
	add    *music.Track    // the song to add to the playlist made, if any
	busy   bool            // Spotify is making the playlist
}

// deleteDialog asks whether to delete one of the listener's playlists.
type deleteDialog struct {
	open *ui.Signal[bool]
	rev  *ui.Signal[int]
	id   string
	name string
}

func (d *nameDialog) init() {
	d.open, d.name, d.rev = ui.NewSignal(false), ui.NewSignal(""), ui.NewSignal(0)
}

func (d *deleteDialog) init() {
	d.open, d.rev = ui.NewSignal(false), ui.NewSignal(0)
}

// dialogAnim is how a dialog's panel comes and goes.
var dialogAnim = ui.Animate(&ui.Transition{Animation: ui.Snappy, Colors: true, Pose: true, Opacity: true})

// editable returns the listener's playlist id if they may edit its songs
// and name, or nil: the liked songs' are their hearts'.
func (a *app) editable(id string) *music.Playlist {
	for i := range a.mine {
		if a.mine[i].ID == id && !a.mine[i].Liked {
			return &a.mine[i]
		}
	}
	return nil
}

// loadMine loads the playlists the listener uid made and saved.
func (a *app) loadMine(uid string) {
	go func() {
		made, saved, err := a.lib.MyPlaylists()
		a.post(func() {
			if err == nil && a.profile != nil && a.profile.ID == uid {
				a.mine, a.saved = made, saved
				bump(a.mineRev)
			}
		})
	}()
}

// playlistChanged forgets what was loaded of playlist id, which Spotify
// changed: loaded anew if shown, and the sidebar's covers with it.
func (a *app) playlistChanged(id string) {
	delete(a.playlists, id)
	bump(a.plRev)
	if r := a.route.Peek(); r.page == pagePlaylist && r.id == id {
		a.loadPlaylist(id, false)
	}
	if a.profile != nil {
		a.loadMine(a.profile.ID)
	}
}

// newPlaylist asks for the name of a playlist to make, then adds tr to it
// if set. Signed out, it asks the listener to sign in.
func (a *app) newPlaylist(tr *music.Track) {
	if a.profile == nil {
		a.showMain()
		a.openOnboarding()
		return
	}
	a.naming.rename, a.naming.add, a.naming.busy = "", tr, false
	a.naming.name.Set("")
	bump(a.naming.rev)
	a.naming.open.Set(true)
}

// startRename asks for a new name for the listener's playlist pl.
func (a *app) startRename(pl *music.Playlist) {
	a.naming.rename, a.naming.add, a.naming.busy = pl.ID, nil, false
	a.naming.name.Set(pl.Name)
	bump(a.naming.rev)
	a.naming.open.Set(true)
}

// submitName makes the playlist named, or renames one: at once in the app,
// as Spotify may refuse, when renaming.
func (a *app) submitName() {
	d := &a.naming
	name := strings.TrimSpace(d.name.Peek())
	if name == "" || d.busy {
		return
	}
	if d.rename != "" {
		id := d.rename
		d.open.Set(false)
		pl := a.editable(id)
		if pl == nil || pl.Name == name {
			return
		}
		old := pl.Name
		a.setPlaylistName(id, name)
		go func() {
			err := a.lib.RenamePlaylist(id, name)
			a.post(func() {
				if err != nil {
					a.setPlaylistName(id, old)
					a.toast.Set(locales.RenamePlaylistFailed())
				}
			})
		}()
		return
	}
	d.busy = true
	bump(d.rev)
	add := d.add
	go func() {
		pl, err := a.lib.CreatePlaylist(name)
		a.post(func() {
			a.naming.busy = false
			bump(a.naming.rev)
			if err != nil {
				a.toast.Set(locales.CreatePlaylistFailed())
				return
			}
			a.naming.open.Set(false)
			// Under the liked songs, the newest first.
			at := 0
			if len(a.mine) > 0 && a.mine[0].Liked {
				at = 1
			}
			a.mine = slices.Insert(a.mine, at, *pl)
			bump(a.mineRev)
			pl.Tracks = nil
			a.playlists[pl.ID] = pl
			a.open(route{page: pagePlaylist, id: pl.ID})
			if add != nil {
				a.addTo(pl.ID, add)
			}
		})
	}()
}

// confirmDelete asks whether to delete the listener's playlist pl.
func (a *app) confirmDelete(pl *music.Playlist) {
	a.deleting.id, a.deleting.name = pl.ID, pl.Name
	bump(a.deleting.rev)
	a.deleting.open.Set(true)
}

// deleteChosen deletes the playlist the dialog asked about: at once from
// the sidebar, leaving its page, and then with Spotify, which may refuse:
// it comes back then.
func (a *app) deleteChosen() {
	id := a.deleting.id
	a.deleting.open.Set(false)
	i := slices.IndexFunc(a.mine, func(pl music.Playlist) bool { return pl.ID == id })
	if i < 0 || a.mine[i].Liked {
		return
	}
	pl := a.mine[i]
	a.mine = slices.Delete(slices.Clone(a.mine), i, i+1)
	bump(a.mineRev)
	// Leave no way back to its page, and leave it for the page before.
	gone := func(r route) bool { return r.page == pagePlaylist && r.id == id }
	a.history = slices.DeleteFunc(a.history, gone)
	a.forward = slices.DeleteFunc(a.forward, gone)
	if gone(a.route.Peek()) {
		r := route{page: pageHome}
		if n := len(a.history); n > 0 {
			r, a.history = a.history[n-1], a.history[:n-1]
		}
		a.show(r)
	}
	bump(a.historyRev)
	go func() {
		err := a.lib.DeletePlaylist(id)
		a.post(func() {
			if err != nil {
				a.mine = slices.Insert(a.mine, min(i, len(a.mine)), pl)
				bump(a.mineRev)
				a.toast.Set(locales.DeletePlaylistFailed())
				return
			}
			delete(a.playlists, id)
			a.toast.Set(locales.PlaylistDeleted())
		})
	}()
}

func (a *app) setPlaylistName(id string, name string) {
	if pl := a.editable(id); pl != nil {
		pl.Name = name
	}
	if pl := a.playlists[id]; pl != nil {
		pl.Name = name
	}
	bump(a.mineRev)
	bump(a.plRev)
}

// addTo adds tr to the listener's playlist pid; a toast says how it went.
func (a *app) addTo(pid string, tr *music.Track) {
	id := tr.ID
	go func() {
		err := a.lib.AddToPlaylist(pid, id)
		a.post(func() {
			switch {
			case errors.Is(err, library.ErrInPlaylist):
				a.toast.Set(locales.SongAlreadyInPlaylist())
			case err != nil:
				a.toast.Set(locales.AddToPlaylistFailed())
			default:
				a.toast.Set(locales.AddedToPlaylist())
				a.playlistChanged(pid)
			}
		})
	}()
}

// removeFrom takes tr out of the listener's playlist pid, at once in the
// app and then with Spotify, which may refuse: the song comes back then.
func (a *app) removeFrom(pid string, tr *music.Track) {
	id := tr.ID
	pl := a.playlists[pid]
	var before []music.Track
	if pl != nil {
		// A new list: the player may be playing the old one.
		before = pl.Tracks
		pl.Tracks = slices.DeleteFunc(slices.Clone(before), func(t music.Track) bool { return t.ID == id })
		bump(a.plRev)
	}
	go func() {
		err := a.lib.RemoveFromPlaylist(pid, id)
		a.post(func() {
			if err != nil {
				if pl != nil && a.playlists[pid] == pl {
					pl.Tracks = before
					bump(a.plRev)
				}
				a.toast.Set(locales.RemoveFromPlaylistFailed())
				return
			}
			// The songs listed are right: only the sidebar's covers may
			// have changed.
			if a.profile != nil {
				a.loadMine(a.profile.ID)
			}
		})
	}()
}

// playlistItems are the items of a song's menu that put it in the
// listener's playlists, or take it out of pid, the one it is listed in, if
// set.
func (a *app) playlistItems(m *ui.Menu, tr *music.Track, pid string) {
	if a.profile == nil {
		return
	}
	m.Separator()
	m.Submenu(locales.AddToPlaylist(), func(m *ui.Menu) {
		m.Item(locales.NewPlaylistEllipsis()).OnClick(func() { a.newPlaylist(tr) })
		var to []*music.Playlist
		for i := range a.mine {
			if pl := &a.mine[i]; !pl.Liked && pl.ID != pid {
				to = append(to, pl)
			}
		}
		if len(to) > 0 {
			m.Separator()
		}
		for _, pl := range to {
			m.Item(pl.Name).OnClick(func() { a.addTo(pl.ID, tr) })
		}
	})
	if a.editable(pid) != nil {
		m.Item(locales.RemoveFromPlaylist()).OnClick(func() { a.removeFrom(pid, tr) })
	}
}

// playlistNameDialog asks for the name of a playlist to make, or a new
// name for one.
func (a *app) playlistNameDialog() {
	p := a.pal
	d := &a.naming
	ui.DialogBase(d.open, func(backdrop, panel ui.Element) {
		backdrop.Style(style.Background(style.RGBA(0, 0, 0, 0.35)))
		panel.Key("playlist-name").Style(
			style.Width(360), style.Padding(24), style.Radius(18), style.Gap(16),
			style.Background(p.bg), style.BorderWidth(1), style.BorderColor(p.hairline),
			style.Shadow(style.BoxShadow{X: 0, Y: 24, Blur: 60, Spread: -12, Color: style.RGBA(0, 0, 0, 0.4)}),
			dialogAnim,
			style.Enter(style.Opacity(0), style.Scale(0.94)),
			style.Exit(style.Opacity(0), style.Scale(0.96)),
		)
		ui.Text(func() string {
			d.rev.Get()
			if d.rename != "" {
				return locales.RenamePlaylist()
			}
			return locales.NewPlaylist()
		}).Style(style.FontSize(17), style.FontWeight(700))
		ui.TextInput(d.name).Placeholder(locales.PlaylistName()).OnSubmit(a.submitName).
			Key("name").Label(locales.PlaylistName()).Style(style.FontSize(14)).AutoFocus()
		ui.Row().Style(style.Gap(10), style.Justify(style.End)).Children(func() {
			pillButton(nil, locales.Cancel(), p.subtle, p.text).Key("cancel").OnClick(func() {
				d.open.Set(false)
			})
			blank := ui.NewMemo(func() bool { return strings.TrimSpace(d.name.Get()) == "" })
			pillButtonDyn(nil, func() string {
				d.rev.Get()
				switch {
				case d.busy:
					return locales.Creating()
				case d.rename != "":
					return locales.Save()
				}
				return locales.Create()
			}, p.accent, p.onAccent).Key("ok").Disabled(blank).Style(
				ui.LiveOpacity(func() float32 {
					if blank.Get() {
						return 0.5
					}
					return 1
				}),
			).OnClick(a.submitName)
		})
	})
}

// deletePlaylistDialog asks whether to delete a playlist, which can't be
// undone.
func (a *app) deletePlaylistDialog() {
	p := a.pal
	d := &a.deleting
	ui.DialogBase(d.open, func(backdrop, panel ui.Element) {
		backdrop.Style(style.Background(style.RGBA(0, 0, 0, 0.35)))
		panel.Key("playlist-delete").Style(
			style.Width(360), style.Padding(24), style.Radius(18), style.Gap(8),
			style.Background(p.bg), style.BorderWidth(1), style.BorderColor(p.hairline),
			style.Shadow(style.BoxShadow{X: 0, Y: 24, Blur: 60, Spread: -12, Color: style.RGBA(0, 0, 0, 0.4)}),
			dialogAnim,
			style.Enter(style.Opacity(0), style.Scale(0.94)),
			style.Exit(style.Opacity(0), style.Scale(0.96)),
		)
		ui.Text(locales.DeletePlaylistTitle()).Style(style.FontSize(17), style.FontWeight(700))
		ui.Text(func() string {
			d.rev.Get()
			return locales.DeletePlaylistConfirm(d.name)
		}).Style(style.FontSize(13), style.TextColor(p.muted), style.LineHeight(1.45))
		ui.Row().Style(style.Gap(10), style.Justify(style.End), style.Margin(8, 0, 0, 0)).Children(func() {
			pillButton(nil, locales.Cancel(), p.subtle, p.text).Key("cancel").OnClick(func() {
				d.open.Set(false)
			})
			pillButton(nil, locales.Delete(), p.danger, white).Key("ok").OnClick(a.deleteChosen)
		})
	})
}
