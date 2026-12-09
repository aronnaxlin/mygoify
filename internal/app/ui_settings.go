package app

import (
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygoify/locales"
)

// openSettings shows the settings window, opening it the first time.
func (a *app) openSettings() {
	if a.settingsWin != nil {
		a.settingsWin.Show()
		a.settingsWin.Focus()
		return
	}
	a.settingsWin = mygo.NewWindow(mygo.WindowOptions{
		Title:           locales.Settings(),
		Width:           560,
		Height:          720,
		MinWidth:        480,
		MinHeight:       420,
		StateKey:        "settings",
		DisableMaximize: true,
		DisableMinimize: true,
		// The app's menu has nothing for this window: on Linux and
		// Windows it stays out of sight until Alt shows it.
		AutoHideMenuBar: true,
		BackgroundColor: "light-dark(#f4f4f6, #1c1c1f)",
		Content:         ui.View(a.settingsView),
	})
	a.settingsWin.OnClosed(func() {
		a.settingsWin = nil
		a.syncDock()
	})
	a.syncDock()
}

// changed applies the settings everywhere and keeps them.
func (a *app) changed() {
	a.settings.save()
	a.settings.applyAppearance()
	if a.notch != nil {
		a.notch.setEnabled(a.settings.Notch)
	}
	bump(a.settingsRev)
}

func (a *app) changeLanguage() {
	tag := a.settings.Language
	if mygo.App.IsReady() {
		mygo.App.SetLocale(tag)
	}
	if tag != "" {
		_ = os.Setenv("MYGO_LOCALE", tag)
	} else {
		_ = os.Unsetenv("MYGO_LOCALE")
	}
	saveLocaleFile(tag)
	a.setMenu()
	// The menu bar's icon builds its menu as it is right-clicked.
	if a.tray != nil && !trayMini() {
		a.tray.SetMenu(a.trayMenu())
	}
	if a.settingsWin != nil {
		a.settingsWin.SetTitle(locales.Settings())
	}
	bump(a.settingsRev)
}

func saveLocaleFile(tag string) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return
	}
	path := filepath.Join(dir, "locale")
	if tag == "" {
		_ = os.Remove(path)
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	_ = os.WriteFile(path, []byte(tag+"\n"), 0o644)
}

// choice is a select of labels, calling onChange with the index chosen
// when the listener picks another.
func choice(key, label string, width float32, labels []string, at func() int, onChange func(int)) {
	chosen := ui.NewSignal(labels[max(ui.Untrack(at), 0)])
	ui.Watch(at, func(i, _ int) { chosen.Set(labels[max(i, 0)]) })
	ui.Select(chosen, labels).Key(key).Label(label).Style(style.Width(width)).OnChange(func() {
		v := chosen.Peek()
		for i, n := range labels {
			if n == v {
				onChange(i)
				return
			}
		}
	})
}

// settingsSwitch is a switch kept in step with get, calling onChange as
// the listener turns it.
func settingsSwitch(key, label string, get func() bool, disabled func() bool, onChange func(bool)) {
	on := ui.NewSignal(ui.Untrack(get))
	ui.Watch(get, func(v, _ bool) { on.Set(v) })
	sw := ui.Switch(on, "").Key(key).Label(label).OnChange(func() { onChange(on.Peek()) })
	if disabled != nil {
		sw.Disabled(disabled)
	}
}

// settingsText is a field of text kept in *v, calling onChange as the
// listener types.
func settingsText(key, label, placeholder string, v *string, onChange func()) {
	text := ui.NewSignal(*v)
	ui.Watch(text.Get, func(t, _ string) {
		if t != *v {
			*v = t
			onChange()
		}
	})
	ui.TextInput(text).Placeholder(placeholder).Key(key).Label(label).Style(style.FontSize(13), style.Width(200))
}

func (a *app) settingsView() {
	c := ui.Current()
	c.SetThemes(appThemes())
	p := appPalette
	c.Root().Style(style.Background(p.sidebar))
	ui.Shortcut(ui.Cmd, ui.KeyW, func() {
		if a.settingsWin != nil {
			a.settingsWin.Close()
		}
	})
	s := &a.settings
	// set is a setting's value, followed as the settings change.
	set := func(v func() bool) func() bool {
		return func() bool { a.settingsRev.Get(); return v() }
	}

	lang := ui.NewMemo(func() string {
		a.settingsRev.Get()
		return s.Language
	})
	// In another language, everything says it anew.
	ui.DynamicOn(lang.Get, func(string) {
		ui.ScrollView().TrackScroll(a.settingsScroll).Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(24, 28, 32, 28), style.Gap(8)).Children(func() {
			// group is a card of settings, and under it a note of what isn't
			// plain from their names, if anything is, as macOS's settings do.
			group := func(title, note string, rows func()) {
				ui.Text(title).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.muted), style.Margin(14, 4, 4, 4))
				ui.Column().Style(style.Radius(12), style.Background(p.bg), style.BorderWidth(1), style.BorderColor(p.hairline)).
					Dividers(style.Rule{Width: 1, Color: p.hairline}).Children(rows)
				if note != "" {
					ui.Text(note).Style(style.FontSize(12), style.TextColor(p.muted), style.LineHeight(1.45), style.Margin(6, 16, 0, 16))
				}
			}
			row := func(label string, control func()) {
				ui.Row().Style(style.Padding(12, 16), style.Gap(16), style.Align(style.Center), style.MinHeight(48)).Children(func() {
					ui.Text(label).Style(style.FontSize(13.5), style.FontWeight(500), style.Grow(1), style.Shrink(1), style.MinWidth(0))
					control()
				})
			}

			// Only on macOS: elsewhere the icon is always in the
			// notification area.
			if runtime.GOOS == "darwin" {
				group(locales.General(), "", func() {
					row(locales.AppIcon(), func() {
						icons := appIcons()
						labels := make([]string, len(icons))
						for i, ic := range icons {
							labels[i] = ic.label
						}
						choice("app-icon", locales.AppIcon(), 150, labels, func() int {
							a.settingsRev.Get()
							for i, ic := range icons {
								if ic.id == s.AppIcon {
									return i
								}
							}
							return 0
						}, func(i int) {
							s.AppIcon = icons[i].id
							a.changed()
							a.changeAppIcon()
						})
					})
				})
			}

			// What happens to the music as the app goes (DESIGN.md §4.2):
			// Soloist plays apart from the window. Soloist has no quality
			// to set: Spotify keeps one for each Connect device, chosen in
			// its own apps but not on the web, and Soloist played at 160
			// kbps until it was (2026-11-02).
			device := s.Spotify.withEnv().DeviceName
			group(locales.Playback(), locales.PlaybackQualityNote(device), func() {
				row(locales.Quality(), func() {
					ui.Text(locales.SelectInOfficialApp()).Style(style.FontSize(12.5), style.TextColor(p.muted))
				})
				row(locales.WhenQuittingApp(), func() {
					modes := quitModes()
					labels := make([]string, len(modes))
					for i, m := range modes {
						labels[i] = m.label
					}
					choice("quit", locales.WhenQuittingApp(), 170, labels, func() int {
						a.settingsRev.Get()
						for i, m := range modes {
							if m.id == s.Quit {
								return i
							}
						}
						return 0
					}, func(i int) {
						s.Quit = modes[i].id
						a.changed()
					})
				})
				row(locales.ClickPlaysSong(), func() {
					settingsSwitch("click-plays", locales.ClickPlaysSong(), set(func() bool { return s.ClickPlays }), nil, func(v bool) {
						s.ClickPlays = v
						a.changed()
					})
				})
				if a.canHide() {
					row(locales.CloseWindowQuits(), func() {
						settingsSwitch("close-quits", locales.CloseWindowQuits(), set(func() bool { return s.CloseQuits }), nil, func(v bool) {
							s.CloseQuits = v
							a.changed()
						})
					})
				}
				row(locales.StartSoloistAtLogin(), func() {
					settingsSwitch("soloist-at-login", locales.StartSoloistAtLogin(), set(func() bool { return s.Spotify.SoloistAtLogin }), nil, func(v bool) {
						s.Spotify.SoloistAtLogin = v
						a.changed()
						a.changeAtLogin()
					})
				})
			})

			group(locales.Lyrics(), locales.LyricsSourcesNote(), func() {
				row(locales.LyricsServer(), func() {
					settingsText("lyrics-server", locales.LyricsServer(), "https://lrclib.net", &s.LyricsServer, a.changed)
				})
				row(locales.NeteaseCloudMusic(), func() {
					settingsSwitch("lyrics-netease", locales.NeteaseCloudMusic(), set(func() bool { return s.LyricsNetEase }), nil, func(v bool) {
						s.LyricsNetEase = v
						a.lyricsSourceChanged()
					})
				})
				row(locales.QqMusic(), func() {
					settingsSwitch("lyrics-qq", locales.QqMusic(), set(func() bool { return s.LyricsQQ }), nil, func(v bool) {
						s.LyricsQQ = v
						a.lyricsSourceChanged()
					})
				})
			})

			// Only on macOS, the one with a notch player.
			if a.notch != nil {
				notchOff := set(func() bool { return !s.Notch })
				group(locales.NotchPlayer(), "", func() {
					row(locales.NotchPlayer(), func() {
						settingsSwitch("notch", locales.NotchPlayer(), set(func() bool { return s.Notch }), nil, func(v bool) {
							s.Notch = v
							a.changed()
						})
					})
					row(locales.ShowActivityWhilePlaying(), func() {
						settingsSwitch("activity", locales.ShowActivityWhilePlaying(), set(func() bool { return s.NotchActivity }), notchOff, func(v bool) {
							s.NotchActivity = v
							a.changed()
						})
					})
					row(locales.PersistentOnNotchlessScreens(), func() {
						settingsSwitch("virtual", locales.PersistentOnNotchlessScreens(), set(func() bool { return s.NotchVirtual }), notchOff, func(v bool) {
							s.NotchVirtual = v
							a.changed()
						})
					})
				})
			}

			group(locales.Appearance(), "", func() {
				row(locales.Appearance(), func() {
					modes := []string{"system", "light", "dark"}
					at := 0
					for k, m := range modes {
						if m == s.Appearance {
							at = k
						}
					}
					segmented(ui.NewSignal(at), func(i int) {
						s.Appearance = modes[i]
						a.changed()
					}, locales.FollowSystem(), locales.Light(), locales.Dark())
				})
				row(locales.Language(), func() {
					options := []struct{ id, label string }{
						{"", locales.FollowSystem()},
						{"zh-Hans", "简体中文"},
						{"zh-Hant", "繁體中文"},
						{"en", "English"},
						{"ja", "日本語"},
					}
					labels := make([]string, len(options))
					at := 0
					for k, opt := range options {
						labels[k] = opt.label
						if opt.id == s.Language {
							at = k
						}
					}
					choice("language", locales.SelectLanguage(), 150, labels, func() int { return at }, func(i int) {
						s.Language = options[i].id
						a.changed()
						a.changeLanguage()
					})
				})
			})

			group(locales.ExperimentalFeatures(), locales.ExperimentalNote(), func() {
				row(locales.ProgressBarSmoke(), func() {
					settingsSwitch("smoke", locales.ProgressBarSmoke(), set(func() bool { return s.Smoke }), nil, func(v bool) {
						s.Smoke = v
						a.changed()
					})
				})
				row(locales.FogBackdrop(), func() {
					settingsSwitch("fog", locales.FogBackdrop(), set(func() bool { return s.Fog }), nil, func(v bool) {
						s.Fog = v
						a.changed()
					})
				})
			})

			// What Soloist is, and what its version has left: renaming it
			// takes the next start of the app, for the service file carries
			// the name.
			note := a.soloistAbout() + locales.DeviceNameNote() + locales.SecretsNote()
			group(locales.Account(), note, func() {
				row(locales.ConnectSpotify(), func() {
					ui.Button(locales.SettingsEllipsis()).Key("onboarding").OnClick(func() {
						a.showMain()
						a.openOnboarding()
					})
				})
				row(locales.DeviceName(), func() {
					settingsText("device-name", locales.FillDeviceName(), defaultDeviceName(), &s.Spotify.DeviceName, a.keepSettings)
				})
				row(locales.SecretsKeptIn(), func() {
					labels := []string{locales.SystemKeychain(), locales.LocalFiles()}
					choice("secrets", locales.SecretsKeptIn(), 170, labels, func() int {
						a.settingsRev.Get()
						if s.Spotify.SecretsInFiles {
							return 1
						}
						return 0
					}, func(i int) {
						s.Spotify.SecretsInFiles = i == 1
						a.keepSettings()
					})
				})
				ui.Dynamic(func() {
					a.accountRev.Get()
					prof := a.profile
					if prof == nil {
						row(locales.NotSignedIn(), func() {
							ui.PrimaryButton(locales.Login()).Key("login").OnClick(func() {
								a.showMain()
								a.openOnboarding()
							})
						})
						return
					}
					ui.Row().Style(style.Padding(12, 16), style.Gap(12), style.Align(style.Center)).Children(func() {
						a.avatar(prof.Images, 36, p.press, prof.Name)
						ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
							ui.Text(prof.Name).Style(style.FontSize(13.5), style.FontWeight(600))
							ui.Text(locales.SignedInSpotify()).Style(style.FontSize(12), style.TextColor(p.muted))
						})
						ui.Button(locales.SignOut()).Key("logout").OnClick(a.signOut)
					})
				})
			})

			if a.updates {
				ui.Dynamic(func() {
					a.updaterRev.Get()
					var checked string
					if t := lastUpdateCheck(); !t.IsZero() {
						checked = locales.LastChecked(relativeTime(t, time.Now()))
					}
					group(locales.Updates(), checked, func() {
						row(locales.AutomaticallyCheckForUpdates(), func() {
							settingsSwitch("update-checks", locales.AutomaticallyCheckForUpdates(),
								func() bool { a.updaterRev.Get(); return updateChecks() }, nil,
								func(v bool) { setUpdateChecks(v); bump(a.updaterRev) })
						})
						row(locales.AutomaticallyDownloadAndInstall(), func() {
							settingsSwitch("update-downloads", locales.AutomaticallyDownloadAndInstall(),
								func() bool { a.updaterRev.Get(); return updateDownloads() },
								func() bool { a.updaterRev.Get(); return !updateChecks() },
								func(v bool) { setUpdateDownloads(v); bump(a.updaterRev) })
						})
						row(locales.CurrentVersion(mygo.App.Version()), func() {
							ui.Button(locales.CheckForUpdates()).Key("check-updates").OnClick(checkForUpdates)
						})
					})
				})
			}
		})
	})
}
