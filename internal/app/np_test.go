package app

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"mygoify/internal/lyrics"
	"mygoify/internal/music"
)

func TestNowPlayingClosesAsOneLayer(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := music.Track{ID: "1", Name: "宝船", Artists: []music.Artist{{Name: "DOUDOU"}}, Duration: 200000}
	a.pl.Cue([]music.Track{tr})
	a.setLyrics(nil)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetDark(false)
	a.nowPlaying.Set(true)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText("待播清单") {
		t.Fatal("now playing did not open")
	}
	// Mid-way out, it still covers the page and the sidebar alike.
	a.nowPlaying.Set(false)
	tt.Advance(44 * time.Millisecond)
	img := tt.Image()
	sx, sy := img.Bounds().Dx(), img.Bounds().Dy()
	dark := func(x, y float32) bool {
		r, g, b, _ := img.At(int(x*float32(sx)/1200), int(y*float32(sy)/800)).RGBA()
		return (r+g+b)/3 < 0x9000
	}
	if !dark(900, 400) || !dark(100, 400) {
		t.Errorf("page %v, sidebar %v: the closing layer should cover both", dark(900, 400), dark(100, 400))
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if tt.HasText("待播清单") {
		t.Error("now playing still shows after closing")
	}
}

func TestQueueStaysAsATrackIsPlayed(t *testing.T) {
	a := newTestApp()
	var tracks []music.Track
	for i := range 12 {
		tracks = append(tracks, music.Track{ID: fmt.Sprint(i + 1), Name: fmt.Sprintf("歌%02d", i), Duration: 200000})
	}
	a.pl.Cue(tracks)
	a.nowPlaying.Set(true)
	a.npPane.Set(paneQueue)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("歌05"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if got := a.pl.Current().Name; got != "歌05" {
		t.Fatalf("playing %q, want 歌05", got)
	}
	// The tracks before it are still listed, as they were.
	for _, s := range []string{"歌01", "歌04", "歌06", "歌09"} {
		if !tt.HasText(s) {
			t.Errorf("missing %q in %q", s, tt.Texts())
		}
	}
}

// The app chooses Now Playing's pane before it makes the player: it
// crashed on start when the choice asked the player what played.
func TestLyricsPaneBeforePlayer(t *testing.T) {
	a := &app{settings: settings{LyricsStage: true}}
	if pane := a.lyricsPaneChosen(); pane != paneStage {
		t.Errorf("pane %d", pane)
	}
}

// 上一首 plays the song before, however far this one has played: a few
// seconds in, it went back to this one's start, and took a second click.
func TestPrevGoesBackASong(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]music.Track{{ID: "1", Name: "一", Duration: 200000}, {ID: "2", Name: "二", Duration: 200000}})
	a.setLyrics(nil)
	a.pl.Hold(30 * time.Second)
	a.nowPlaying.Set(true)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("上一首"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if id := a.pl.Current().ID; id != "2" {
		t.Errorf("playing %s, want the one before, 2", id)
	}
}

// ⌘ and a number choose Now Playing's tab in that place.
func TestCmdNumberChoosesTab(t *testing.T) {
	for _, c := range []struct {
		track music.Track
		keys  []int // from 1, 0 for the last tab
		panes []int
	}{
		{music.Track{ID: "1", Name: "宝船", Duration: 200000}, []int{0, 2, 1}, []int{paneWall, paneStage, paneLyrics}},
	} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.pl.Cue([]music.Track{c.track})
		a.setLyrics(nil)
		a.nowPlaying.Set(true)
		tt := ui.NewTester(a.view, 1200, 800)
		tt.Frame()
		for i, n := range c.keys {
			if n == 0 {
				n = len(a.npTabs())
			}
			tt.Key(ui.Cmd, ui.Key1+ui.Key(n-1))
			tt.Frame()
			if a.npPane.Get() != c.panes[i] {
				t.Errorf("%s: ⌘%d chose pane %d, want %d", c.track.Name, n, a.npPane.Get(), c.panes[i])
			}
		}
	}
}

// Now Playing's tabs stay where they are going from one pane to another:
// the lyrics and the queue had them over the pane, and the stage and the
// wall at the top on the right.
func TestNowPlayingTabsStayPut(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]music.Track{{ID: "1", Name: "一", Duration: 200000}})
	a.setLyrics(nil)
	a.nowPlaying.Set(true)
	tt := ui.NewTester(a.view, 1200, 800)
	settle := func() {
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
	}
	settle()
	first, ok := tt.Find("歌词")
	if !ok {
		t.Fatal("no 歌词 tab")
	}
	for _, tab := range []string{"律动", "待播清单", "选歌", "歌词"} {
		tt.Click(tab)
		settle()
		if a.npPane.Peek() == paneLyrics && tab != "歌词" {
			t.Fatalf("%s was not chosen", tab)
		}
		if r, _ := tt.Find("歌词"); r.X != first.X || r.Y != first.Y {
			t.Errorf("on %s the 歌词 tab is at %v,%v, was at %v,%v", tab, r.X, r.Y, first.X, first.Y)
		}
	}
}

// A line's translation shows under it only in a Chinese interface: the
// sources translate into Chinese, and an English one showed a Chinese line
// under every line sung.
func TestTranslationsOnlyInChinese(t *testing.T) {
	t.Cleanup(func() { mygo.App.SetLocale("zh-Hans") })
	for _, c := range []struct {
		locale string
		shows  bool
	}{{"zh-Hans", true}, {"zh-Hant", true}, {"en", false}, {"ja", false}} {
		mygo.App.SetLocale(c.locale)
		a := newTestApp()
		a.settings = defaultSettings()
		a.pl.Cue([]music.Track{{ID: "1", Name: "Hello", Duration: 200000}})
		a.setLyrics([]lyrics.Line{{At: 0, End: 5 * time.Second, Text: "Hello from the other side", Translation: "来自另一边的问候"}})
		a.nowPlaying.Set(true)
		tt := ui.NewTester(a.view, 1200, 800)
		tt.SetLocale(c.locale)
		tt.Advance(time.Second)
		tt.Frame()
		if got := tt.HasText("来自另一边的问候"); got != c.shows {
			t.Errorf("in %s, the translation shows: %v", c.locale, got)
		}
	}
}

// A song with no lyrics has its cover in the middle of Now Playing, which
// stays there while the next song's lyrics load, and goes back beside the
// lyrics once a song has some. Before, the pane said there were none.
func TestCoverCentersWithoutLyrics(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]music.Track{{ID: "1", Name: "一"}, {ID: "2", Name: "二"}})
	a.setLyrics(nil)
	a.nowPlaying.Set(true)
	tt := ui.NewTester(a.view, 1200, 800)
	settle := func() ui.Rect {
		tt.Frame()
		tt.Advance(2 * time.Second)
		tt.Frame()
		r, ok := tt.Find("专辑封面")
		if !ok {
			t.Fatal("no cover")
		}
		return r
	}
	centered := func(r ui.Rect) bool { return math.Abs(float64(r.X+r.W/2-600)) < 2 }
	if r := settle(); !centered(r) {
		t.Fatalf("without lyrics, the cover is at %v", r)
	}
	a.pl.Next()
	a.playbackChanged()
	if r := settle(); !centered(r) {
		t.Errorf("as the next song's lyrics load, the cover moved to %v", r)
	}
	a.setLyrics([]lyrics.Line{{At: 0, Text: "春日影"}})
	if r := settle(); centered(r) {
		t.Errorf("with lyrics, the cover stays in the middle at %v", r)
	}
}
