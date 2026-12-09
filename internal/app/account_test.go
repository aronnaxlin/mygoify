package app

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygoify/internal/music"
)

// Clicking the account row drops its menu, which takes the focus so the
// arrows walk its items, and Escape or a second click puts it away.
func TestAccountMenu(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &music.User{ID: "1", Name: "小明"}
	tt := ui.NewTester(a.view, 1000, 700)
	tt.Frame()

	if err := tt.Click("小明"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.accountOpen.Peek() || !tt.HasText("退出登录") {
		t.Fatalf("menu not open: %v", a.accountOpen.Peek())
	}
	if !tt.Focused("设置…") {
		t.Fatal("the first item has no focus")
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if !tt.Focused("退出登录") {
		t.Fatal("Down did not move to signing out")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.accountOpen.Peek() {
		t.Fatal("Escape left the menu open")
	}

	tt.Click("小明")
	tt.Frame()
	tt.Click("小明")
	tt.Frame()
	if a.accountOpen.Peek() {
		t.Fatal("a second click left the menu open")
	}
}

// With NM_FRAMES set, saves the foot of the sidebar with the account menu
// open, light and dark.
func TestAccountMenuFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, dark := range []bool{false, true} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.profile = &music.User{ID: "1", Name: "小明"}
		tt := ui.NewTester(a.view, 1000, 600)
		tt.SetDark(dark)
		tt.Frame()
		tt.Click("小明")
		tt.Advance(time.Second)
		tt.Frame()
		img := tt.Image()
		s := float32(img.Bounds().Dx()) / 1000
		crop := image.Rect(0, int(400*s), int((sidebarWidth+20)*s), img.Bounds().Dy())
		out := image.NewRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
		draw.Draw(out, out.Bounds(), img, crop.Min, draw.Src)
		name := "account-light.png"
		if dark {
			name = "account-dark.png"
		}
		f, _ := os.Create(filepath.Join(dir, name))
		png.Encode(f, out)
		f.Close()
	}
}

// Not connected to Spotify, the app starts signed out: no page shows the
// fake library's made-up music, and each offers to sign in. Before, the
// fake library's listener was signed in, and Home showed songs in Chinese
// as if they were the listener's.
func TestStartsSignedOutWithoutSpotify(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.OnboardingDismissed = true
	asked := false
	stub(a).playlist = func(string) (*music.Playlist, error) { asked = true; return nil, nil }
	a.boot()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if a.profile != nil || len(a.home.Recent) > 0 || len(a.mine) > 0 {
		t.Fatalf("signed in as %+v, with %d songs and %d playlists", a.profile, len(a.home.Recent), len(a.mine))
	}
	for _, r := range []route{{page: pageSavedAlbums}, {page: pagePlaylist, id: "liked"}, {page: pageHome}} {
		a.open(r)
		tt.Frame()
		if _, ok := tt.Find("sign-in"); !ok && !tt.HasText("未登录") {
			t.Fatalf("%v offers no way to sign in", r)
		}
	}
	if asked {
		t.Error("asked the fake library for a playlist")
	}
	if err := tt.Click("登录 Spotify"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.ob.open.Peek() {
		t.Fatal("signing in did not open the onboarding")
	}
}
