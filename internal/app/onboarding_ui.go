package app

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygoify/locales"
)

// obView is what the onboarding dialog shows of a.ob and the app: it is
// made again as this changes, which syncOnboarding finds after each change
// posted or clicked. What the fields hold are signals of their own, and
// the download's progress too, which changes often.
type obView struct {
	step                   int
	have                   struct{ app, login, bin, key bool }
	paired, dirty, live    bool
	profile                string
	appErr, loginErr       string
	binErr                 string
	loginWaiting           bool
	keyState               keyState
	downloading, confirm   bool
	clientID, soloist, dev string
}

// syncOnboarding sets what the onboarding dialog shows from a.ob.
func (a *app) syncOnboarding() {
	if a.obView == nil {
		return
	}
	ob := &a.ob
	cfg := a.settings.Spotify.withEnv()
	v := obView{
		step: ob.step, have: ob.have, paired: ob.paired, dirty: ob.dirty, live: a.live,
		appErr: ob.appErr, loginErr: ob.loginErr, binErr: ob.binErr,
		loginWaiting: ob.loginWaiting, keyState: ob.keyState,
		downloading: ob.dl.busy, confirm: ob.dl.confirm,
		clientID: cfg.ClientID, soloist: cfg.SoloistBin, dev: cfg.DeviceName,
	}
	if a.profile != nil {
		v.profile = a.profile.Name
	}
	a.obView.Set(v)
	a.obProgress.Set([2]int64{ob.dl.done, ob.dl.total})
}

// then is fn, and the dialog showing what it changed.
func (a *app) then(fn func()) func() {
	return func() {
		fn()
		a.syncOnboarding()
	}
}

// onboardingDialog walks the listener through connecting Spotify: each
// step shows what it has set up, and can be done again alone.
func (a *app) onboardingDialog() {
	p := a.pal
	ob := &a.ob
	size := ui.Current().Size()
	// Closed by Escape or a click outside: what was under way is dropped.
	ui.Watch(ob.open.Get, func(open, was bool) {
		if was && !open {
			a.stopOnboarding()
		}
		a.syncOnboarding()
	})
	ui.DialogBase(ob.open, func(backdrop, panel ui.Element) {
		backdrop.Style(style.Background(style.RGBA(0, 0, 0, 0.35)))
		panel.Key("onboarding").Style(
			style.Width(460), style.Padding(26, 26, 22, 26), style.Radius(22), style.Gap(4),
			style.Background(p.bg), style.BorderWidth(1), style.BorderColor(p.hairline),
			style.Shadow(style.BoxShadow{X: 0, Y: 24, Blur: 60, Spread: -12, Color: style.RGBA(0, 0, 0, 0.4)}),
			dialogAnim,
			style.Enter(style.Opacity(0), style.Scale(0.94)),
			style.Exit(style.Opacity(0), style.Scale(0.96)),
		)
		ui.Text(locales.OnboardingTitle()).Style(style.FontSize(20), style.FontWeight(700))
		ui.Text(locales.OnboardingSubtitle()).Style(style.FontSize(13), style.TextColor(p.muted), style.Margin(0, 0, 10, 0))
		// In a window as short as the app allows, the steps scroll.
		ui.ScrollView().Style(style.MaxHeight(func() float32 { return max(size.Get().Height-230, 200) })).Children(func() {
			ui.Column().Dividers(style.Rule{Width: 1, Color: p.hairline}).Children(func() {
				a.stepApp()
				a.stepLogin()
				a.stepSoloist()
				a.stepKey()
				a.stepPair()
			})
		})
		ui.DynamicOn(a.obView.Get, func(obView) { a.onboardingFoot() })
	})
}

// onboardStep is one step: its number, or a check once it is done, its
// title and, as it is not the one open, what it has set up with a button
// to do it again; as it is, its controls. It is made again as the dialog's
// state changes, but for its fields, which keep what is typed.
func (a *app) onboardStep(i int, title string, summary func() string, body func()) {
	p := a.pal
	type shown struct {
		open, done bool
		summary    string
	}
	st := ui.NewMemo(func() shown {
		a.obView.Get()
		return shown{a.ob.step == i, a.done(i), summary()}
	})
	ui.Row().Key(title).Style(style.Gap(12), style.Padding(12, 0), style.Align(style.Start)).Children(func() {
		ui.Box().Style(
			style.Width(24), style.Height(24), style.Radius(12), style.Align(style.Center), style.Justify(style.Center), style.Margin(1, 0, 0, 0),
			style.Background(func() style.Color {
				if st.Get().done {
					return p.accent
				}
				return p.press
			}),
		).Children(func() {
			ui.Show(func() bool { return st.Get().done }, func() {
				ui.Icon(iconCheck).Style(style.Width(13), style.Height(13), style.TextColor(p.onAccent))
			}, func() {
				ui.Text(strconv.Itoa(i+1)).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.muted))
			})
		})
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			ui.Row().Style(style.Align(style.Center), style.MinHeight(26)).Children(func() {
				ui.Text(title).Style(style.FontSize(14), style.FontWeight(600), style.Grow(1), style.TextColor(func() style.Color {
					if s := st.Get(); !s.open && !s.done {
						return p.muted
					}
					return p.text
				}))
				ui.Show(func() bool { s := st.Get(); return !s.open && s.done }, func() {
					b := ui.ButtonBase().Key("redo").Label(locales.ModifyStep(title)).Style(
						style.Height(24), style.Padding(0, 8), style.Radius(6), style.Align(style.Center), style.Justify(style.Center),
						style.Hover(style.Background(p.hover)),
					)
					b.Children(func() { ui.Text(locales.Modify()).Style(style.FontSize(12.5), style.TextColor(p.muted)) })
					b.OnClick(a.then(func() { a.redo(i) }))
				})
			})
			ui.Show(func() bool { return st.Get().open }, body, func() {
				ui.Show(func() bool { s := st.Get(); return s.done && s.summary != "" }, func() {
					ui.Text(func() string { return st.Get().summary }).Style(style.FontSize(12.5), style.TextColor(p.muted), style.SingleLine(true), style.MinWidth(0))
				})
			})
		})
	})
}

// note is a few lines of explanation under a step's title.
func (a *app) note(s string) {
	ui.Text(s).Style(style.FontSize(12.5), style.TextColor(a.pal.muted), style.LineHeight(1.45))
}

// fieldLabel names a field.
func (a *app) fieldLabel(s string) {
	ui.Text(s).Style(style.FontSize(12), style.FontWeight(500), style.TextColor(a.pal.muted), style.Margin(6, 0, 0, 0))
}

// problem says what went wrong, under what went wrong.
func (a *app) problem(s func() string) {
	ui.Show(func() bool { return s() != "" }, func() {
		ui.Text(s).Style(style.FontSize(12.5), style.TextColor(a.pal.danger), style.Margin(2, 0, 0, 0))
	})
}

// action is a button of a step: the one that goes on in the accent's
// fill, the others beside it plain. A click does fn, and the dialog shows
// what it changed.
func (a *app) action(key string, label string, main bool, fn func()) ui.Element {
	p := a.pal
	bg, fg := p.subtle, p.text
	if main {
		bg, fg = p.accent, p.onAccent
	}
	return pillButton(nil, label, bg, fg).Key(key).Style(style.Height(32)).OnClick(a.then(fn))
}

// off dims a button that can't be pressed yet.
func off(b ui.Element, disabled func() bool) ui.Element {
	return b.Disabled(disabled).Style(ui.LiveOpacity(func() float32 {
		if disabled() {
			return 0.5
		}
		return 1
	}))
}

// obField is a field of a step, kept in v, which submit is called on as
// Enter is pressed in it.
func (a *app) obField(key, label string, v *ui.Signal[string], password bool, placeholder string, submit func()) {
	in := ui.TextInput(v).Placeholder(placeholder)
	if password {
		in.Password(true)
	}
	in.OnSubmit(a.then(submit)).Key(key).Label(label).Style(style.FontSize(13))
}

func (a *app) stepApp() {
	ob := &a.ob
	a.onboardStep(stepApp, locales.StepAppTitle(), func() string {
		id := a.obView.Get().clientID
		if len(id) > 8 {
			id = id[:8] + "…"
		}
		return "Client ID " + id
	}, func() {
		a.note(locales.StepAppNote())
		ui.Row().Style(style.Margin(4, 0, 2, 0)).Children(func() {
			a.action("dashboard", locales.OpenDeveloperDashboard(), false, func() { openURL(developerDashboardURL) })
		})
		a.fieldLabel("Client ID")
		a.obField("client-id", locales.FillClientID(), ob.clientID, false, locales.ClientIDPlaceholder(), a.saveApp)
		a.fieldLabel(locales.RedirectURI())
		a.obField("redirect", locales.FillRedirectURI(), ob.redirect, false, "", a.saveApp)
		a.problem(func() string { return a.obView.Get().appErr })
		ui.Row().Style(style.Justify(style.End), style.Margin(8, 0, 0, 0)).Children(func() {
			off(a.action("save-app", locales.Save(), true, a.saveApp), func() bool { return strings.TrimSpace(ob.clientID.Get()) == "" })
		})
	})
}

func (a *app) stepLogin() {
	p := a.pal
	a.onboardStep(stepLogin, locales.StepLoginTitle(), func() string {
		if v := a.obView.Get(); v.live && v.profile != "" {
			return locales.LoggedInAs(v.profile)
		}
		return locales.LoggedIn()
	}, func() {
		a.note(locales.StepLoginNote())
		ui.Show(func() bool { return a.obView.Get().loginWaiting }, func() {
			ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Margin(6, 0, 0, 0)).Children(func() {
				ui.Spinner().Style(style.FontSize(16))
				ui.Text(locales.CompleteLoginInBrowser()).Style(style.FontSize(13), style.TextColor(p.muted), style.Grow(1))
				a.action("cancel-login", locales.Cancel(), false, a.cancelLogin)
			})
		}, func() {
			a.problem(func() string { return a.obView.Get().loginErr })
			ui.Row().Style(style.Margin(6, 0, 0, 0)).Children(func() {
				off(pillButton(iconUser, locales.LoginInBrowser(), p.accent, p.onAccent).Key("log-in").Style(style.Height(32)).OnClick(a.then(a.startLogin)),
					func() bool { return !a.obView.Get().have.app })
			})
		})
	})
}

func (a *app) stepSoloist() {
	p := a.pal
	dl := &a.ob.dl
	a.onboardStep(stepSoloist, locales.StepSoloistTitle(), func() string { return a.obView.Get().soloist }, func() {
		a.note(locales.StepSoloistNote())
		a.problem(func() string { return a.obView.Get().binErr })
		file := soloistArchive()
		type mode struct{ busy, confirm bool }
		m := ui.NewMemo(func() mode { v := a.obView.Get(); return mode{v.downloading, v.confirm} })
		ui.DynamicOn(m.Get, func(m mode) {
			switch {
			case m.busy:
				a.downloadProgress()
				return
			case m.confirm:
				a.note(locales.DownloadSoloistConfirm(file))
				ui.Row().Style(style.Gap(10), style.Justify(style.End), style.Margin(6, 0, 0, 0)).Children(func() {
					a.action("download-no", locales.Cancel(), false, func() { dl.confirm = false })
					a.action("download-yes", locales.Download(), true, a.startDownload)
				})
				return
			}
			ui.Row().Style(style.Gap(10), style.Wrap(true), style.Margin(6, 0, 0, 0)).Children(func() {
				if file != "" {
					a.action("download", locales.DownloadSoloist(), true, a.askDownload)
				}
				a.action("choose", locales.ChooseDownloadedFile(), false, a.pickSoloist)
			})
			// For a browser to download it, or to see Spotify's own page.
			ui.Row().Style(style.Gap(14), style.Margin(2, 0, 0, 0)).Children(func() {
				link := func(key, label, url string) {
					b := ui.ButtonBase().Key(key).Label(label).Style(
						style.Height(24), style.Padding(0, 6), style.Radius(6), style.Align(style.Center), style.Justify(style.Center),
						style.Hover(style.Background(p.hover)),
					)
					b.Children(func() { ui.Text(label).Style(style.FontSize(12.5), style.TextColor(p.muted)) })
					b.OnClick(func() { openURL(url) })
				}
				if file != "" {
					link("browser", locales.DownloadInBrowser(), soloistCDN+file)
				}
				link("official", locales.OfficialDownloadPage(), soloistDownloadsURL)
			})
		})
	})
}

// downloadProgress shows how much of Soloist has come, with a way to give
// up, in the accent's fill.
func (a *app) downloadProgress() {
	p := a.pal
	frac := func() float32 {
		if pr := a.obProgress.Get(); pr[1] > 0 {
			return min(float32(pr[0])/float32(pr[1]), 1)
		}
		return 0
	}
	ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Margin(6, 0, 0, 0)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Gap(6)).Children(func() {
			bar := ui.Box().Style(style.Height(6), style.Radius(3))
			ui.Effect(func() {
				frac()
				bar.Repaint()
			})
			bar.Draw(func(pt *ui.Painter, r ui.Rect) {
				pt.Fill(r, pt.Theme().Resolve(p.press), 3)
				if f := ui.Untrack(frac); f > 0 {
					pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * f, H: r.H}, pt.Theme().Resolve(p.accent), 3)
				}
			})
			ui.Text(func() string {
				pr := a.obProgress.Get()
				switch {
				case pr[1] > 0:
					return fmt.Sprintf("%.1f / %.1f MB", float64(pr[0])/1e6, float64(pr[1])/1e6)
				case pr[0] > 0:
					return fmt.Sprintf("%.1f MB", float64(pr[0])/1e6)
				}
				return locales.PreparingDownload()
			}).Style(style.FontSize(12), style.TextColor(p.muted))
		})
		a.action("cancel-download", locales.Cancel(), false, a.cancelDownload)
	})
}

func (a *app) stepKey() {
	p := a.pal
	ob := &a.ob
	a.onboardStep(stepKey, locales.StepKeyTitle(), func() string {
		switch a.obView.Get().keyState {
		case keyValid:
			return locales.KeyValidSaved()
		case keyUnverified:
			return locales.KeyUnverifiedSaved()
		}
		return locales.KeySaved()
	}, func() {
		a.note(locales.StepKeyNote())
		ui.Row().Style(style.Margin(4, 0, 0, 0)).Children(func() {
			a.action("key-page", locales.OpenKeyPage(), false, func() { openURL(soloistKeyURL) })
		})
		ui.Box().Style(style.Margin(4, 0, 0, 0)).Children(func() {
			a.obField("api-key", locales.FillAPIKey(), ob.key, true, "API key", a.submitKey)
		})
		ks := ui.NewMemo(func() keyState { return a.obView.Get().keyState })
		ui.DynamicOn(ks.Get, func(k keyState) {
			ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Margin(6, 0, 0, 0)).Children(func() {
				switch k {
				case keyChecking:
					ui.Spinner().Style(style.FontSize(16))
					ui.Text(locales.VerifyingMaxWait()).Style(style.FontSize(13), style.TextColor(p.muted), style.Grow(1))
					a.action("cancel-key", locales.Cancel(), false, a.cancelKey)
					return
				case keyInvalid:
					ui.Text(locales.KeyInvalid()).Style(style.FontSize(13), style.TextColor(p.danger))
				case keyFailed:
					ui.Text(locales.KeyFailed()).Style(style.FontSize(13), style.TextColor(p.danger))
				case keyValid:
					ui.Text(locales.KeyValid()).Style(style.FontSize(13), style.TextColor(p.muted))
				case keyUnverified:
					ui.Text(locales.KeyUnverifiedSaved()).Style(style.FontSize(13), style.TextColor(p.muted))
				}
				ui.Box().Style(style.Grow(1))
				off(a.action("verify", locales.Verify(), true, a.submitKey), func() bool {
					return strings.TrimSpace(ob.key.Get()) == "" || !a.obView.Get().have.bin
				})
			})
		})
	})
}

func (a *app) stepPair() {
	p := a.pal
	a.onboardStep(stepPair, locales.StepPairTitle(), locales.SoloistLoggedIn, func() {
		ready := ui.NewMemo(func() bool { h := a.obView.Get().have; return h.bin && h.key })
		ui.Show(ready.Get, func() {
			a.note(locales.PairInstructions(a.obView.Peek().dev))
			ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Margin(6, 0, 0, 0)).Children(func() {
				ui.Spinner().Style(style.FontSize(16))
				ui.Text(locales.WaitingForSoloistLogin()).Style(style.FontSize(13), style.TextColor(p.muted), style.Grow(1))
				a.action("redo-key", locales.RedoKey(), false, func() { a.redo(stepKey) })
			})
			ui.Text(locales.PairKeyMayBeWrong()).Style(style.FontSize(12), style.TextColor(p.faint))
		}, func() {
			a.note(locales.CompletePriorSteps())
		})
	})
}

// onboardingFoot closes the dialog, or starts the app again to play
// through what was set up.
func (a *app) onboardingFoot() {
	p := a.pal
	note := ""
	switch {
	case a.restartNeeded():
		note = locales.PlayWithYourSpotifyAfterRestart()
	case !a.live:
		note = locales.SampleMusicBeforeConnected()
	}
	ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Margin(12, 0, 0, 0)).Children(func() {
		ui.Text(note).Style(style.FontSize(12), style.TextColor(p.faint), style.Grow(1), style.Shrink(1))
		switch {
		case a.restartNeeded():
			a.action("later", locales.Later(), false, a.closeOnboarding)
			a.action("restart", locales.Restart(), true, func() {
				// The app comes back at once: Soloist plays on.
				a.relaunching = true
				relaunch()
			})
		case a.complete():
			a.action("done", locales.Done(), true, a.closeOnboarding)
		default:
			a.action("dismiss", locales.Dismiss(), false, a.dismiss)
		}
	})
}
