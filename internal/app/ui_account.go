package app

import (
	"runtime"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygoify/internal/music"
	"mygoify/locales"
)

// boot signs in with the login kept, if any, then loads the home page for
// whoever is listening.
func (a *app) boot() {
	// Not connected to Spotify, nobody is signed in: the made-up music
	// of the fake library is for tests, and showed signed-out listeners
	// songs as if they were theirs.
	if !a.live {
		a.signedIn(nil)
		if !a.settings.OnboardingDismissed {
			a.openOnboarding()
		}
		return
	}
	a.homeLoading = true
	bump(a.homeRev)
	go func() {
		// The fake library knows its listener; Spotify's does with a login
		// kept that still holds.
		prof, _ := a.lib.Me()
		a.post(func() {
			a.signedIn(prof)
			// Not Spotify's yet, or not signed in to: onboarding, unless
			// the listener put it off.
			if prof == nil && !a.settings.OnboardingDismissed {
				a.openOnboarding()
			}
		})
	}()
}

// signedIn shows what is personal to prof, or to nobody.
func (a *app) signedIn(prof *music.User) {
	a.profile, a.signedOut = prof, prof == nil
	a.mine, a.saved, a.liked, a.asking = nil, nil, nil, nil
	a.likedPage = paged{}
	a.home = music.Home{}
	// What the listener may play, and follows, changed: load the pages
	// again.
	a.playlists = map[string]*music.Playlist{}
	a.plErr = map[string]string{}
	a.artists, a.albums = map[string]*artistData{}, map[string]*albumData{}
	a.searches = map[route]*searchData{}
	a.mixes = mixes{}
	for _, rev := range []*ui.Signal[int]{a.accountRev, a.mineRev, a.likedRev, a.homeRev, a.plRev, a.pageRev} {
		bump(rev)
	}
	if prof == nil {
		a.homeLoading = false
		a.accountOpen.Set(false)
		return
	}
	a.load(a.route.Peek())
	a.loadMixes(prof.ID)
	a.loadHome()
	a.loadMine(prof.ID)
}

func (a *app) profileName() string {
	if a.profile == nil {
		return ""
	}
	return a.profile.Name
}

// accountRow sits at the foot of the sidebar: who is signed in, with a
// dropdown to open the settings or sign out, or a way to sign in.
func (a *app) accountRow() {
	p := a.pal
	ui.Dynamic(func() {
		a.accountRev.Get()
		prof := a.profile
		if prof == nil {
			b := ui.ButtonBase().Key("account").Style(
				style.Height(40), style.Padding(0, 8, 0, 8), style.Gap(10), style.Radius(10),
				style.Align(style.Center), style.Justify(style.Start),
				style.Hover(style.Background(p.hover)),
			).FocusRing(false).Label(locales.Login())
			b.Children(func() {
				ui.Box().Style(style.Width(26), style.Height(26), style.Radius(13), style.Background(p.press), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Icon(iconUser).Style(style.Width(14), style.Height(14), style.TextColor(p.muted))
				})
				ui.Text(locales.LoginSpotify()).Style(style.FontSize(13), style.FontWeight(500), style.TextColor(p.muted))
			})
			b.OnClick(a.openOnboarding)
			return
		}
		b := ui.ButtonBase().Key("account").Style(
			style.Height(40), style.Padding(0, 8, 0, 8), style.Gap(10), style.Radius(10),
			style.Align(style.Center), style.Justify(style.Start),
			style.Background(func() style.Color {
				if a.accountOpen.Get() {
					return p.hover
				}
				return style.Transparent
			}),
			style.Hover(style.Background(p.hover)),
		).FocusRing(false).Label(prof.Name).Expanded(a.accountOpen)
		b.Children(func() {
			a.avatar(prof.Images, 26, p.press, prof.Name)
			ui.Text(prof.Name).Style(style.FontSize(13), style.FontWeight(600), style.SingleLine(true), style.Grow(1), style.Shrink(1), style.MinWidth(0))
			ui.Icon(iconUpDown).Style(style.Width(13), style.Height(13), style.TextColor(p.faint))
		})
		b.OnClick(func() { a.accountOpen.Set(!a.accountOpen.Peek()) })
		a.accountMenu(b)
	})
}

// accountMenu drops up from the account row, as wide as it, in the colors
// of the volume popover: the settings, then signing out.
func (a *app) accountMenu(row ui.Element) {
	ui.PopoverBase(row, a.accountOpen, func(panel ui.Element) {
		panel.Key("account-menu").Style(
			style.Padding(5), style.Gap(1),
			style.Radius(12), style.Background(popColors.fill),
			style.BorderWidth(0.5), style.BorderColor(popColors.edge),
			style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: -4, Color: style.RGBA(0, 0, 0, 0.2)}),
			style.Dynamic(func() style.Attr {
				if w := row.Bounds().W; w > 0 {
					return style.Width(w)
				}
				return style.Attr{}
			}),
		).Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label(locales.Account())
		shortcut := "Ctrl+,"
		if runtime.GOOS == "darwin" {
			shortcut = "⌘,"
		}
		a.menuItem(iconSettings, locales.SettingsEllipsis(), shortcut).AutoFocus().OnClick(func() {
			a.accountOpen.Set(false)
			a.openSettings()
		})
		ui.Box().Style(style.Height(0.5), style.Margin(4, 8), style.Background(popColors.edge))
		a.menuItem(iconSignOut, locales.SignOut(), "").OnClick(func() {
			a.accountOpen.Set(false)
			a.signOut()
		})
	}, ui.Placement{Side: ui.SideTop, Align: style.Start, Offset: 6})
}

// menuItem is an item of a dropdown: an icon, its label, and the shortcut
// that does the same, if any.
func (a *app) menuItem(icon *ui.SVG, label, shortcut string) ui.Element {
	p := a.pal
	b := ui.ButtonBase().Key(label).Role(ui.RoleMenuItem).Label(label).Style(
		style.Height(30), style.Padding(0, 8, 0, 8), style.Gap(9), style.Radius(7),
		style.Align(style.Center), style.Justify(style.Start),
		style.Hover(style.Background(p.press)),
		style.FocusVisible(style.Background(p.press)),
	).FocusRing(false)
	b.Children(func() {
		ui.Icon(icon).Style(style.Width(15), style.Height(15), style.TextColor(p.muted))
		ui.Text(label).Style(style.FontSize(13), style.Grow(1))
		if shortcut != "" {
			ui.Text(shortcut).Style(style.FontSize(12), style.TextColor(p.faint))
		}
	})
	return b
}

// myPlaylists lists the listener's playlists under a header that opens
// and closes them: those they made, if mine, with a button to make one
// and a menu to rename them.
func (a *app) myPlaylists(title string, mine bool, collapsed *ui.Signal[bool]) {
	p := a.pal
	ui.Dynamic(func() {
		a.mineRev.Get()
		lists := a.saved
		if mine {
			lists = a.mine
		}
		if len(lists) == 0 {
			return
		}
		ui.Row().Key(title).Style(style.Align(style.Center), style.Margin(18, 4, 6, 6)).Children(func() {
			b := ui.ButtonBase().Key("toggle").Style(
				style.Grow(1), style.Height(26), style.Padding(0, 4, 0, 4), style.Gap(6),
				style.Radius(6), style.Align(style.Center), style.Justify(style.Start),
				style.Hover(style.Background(p.hover)),
			).Role(ui.RoleDisclosure).Label(title).Expanded(func() bool { return !collapsed.Get() })
			b.OnClick(func() { collapsed.Set(!collapsed.Peek()) })
			b.Children(func() {
				ui.Text(title).Style(style.FontSize(11.5), style.FontWeight(600), style.TextColor(p.faint), style.Grow(1))
				ui.Icon(func() *ui.SVG {
					if collapsed.Get() {
						return iconForward
					}
					return iconDown
				}).Style(style.Width(12), style.Height(12), style.TextColor(p.faint))
			})
			if mine {
				iconButton(iconPlus, 13, p.faint, locales.NewPlaylist()).Key("new").Style(style.Width(26), style.Height(26), style.Radius(6)).OnClick(func() {
					a.newPlaylist(nil)
				})
			}
		})
		ui.Show(func() bool { return !collapsed.Get() }, func() {
			for i := range lists {
				pl := &lists[i]
				name := playlistName(pl)
				selected := ui.NewMemo(func() bool {
					r := a.route.Get()
					return r.page == pagePlaylist && r.id == pl.ID && !a.nowPlaying.Get()
				})
				b := ui.ButtonBase().Key(pl.ID).Style(
					style.Height(34), style.Padding(0, 8, 0, 8), style.Gap(10), style.Radius(8),
					style.Align(style.Center), style.Justify(style.Start),
					style.Background(func() style.Color {
						if selected.Get() {
							return p.press
						}
						return style.Transparent
					}),
					style.Hover(style.Background(p.hover)),
				).FocusRing(false).Label(name)
				b.Children(func() {
					a.cover(pl.Images, 80, 22, 5)
					ui.Text(name).Style(style.FontSize(13), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				})
				if mine && !pl.Liked {
					b.ContextMenu(func(m *ui.Menu) {
						m.Item(locales.RenamePlaylistEllipsis()).OnClick(func() { a.startRename(pl) })
						m.Separator()
						m.Item(locales.DeletePlaylistEllipsis()).OnClick(func() { a.confirmDelete(pl) })
					})
				}
				b.OnClick(func() { a.open(route{page: pagePlaylist, id: pl.ID}) })
			}
		})
	})
}
