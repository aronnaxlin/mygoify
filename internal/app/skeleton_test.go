package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygoify/internal/music"
)

// skeletonScenes are the views that load, as they show while they do.
var skeletonScenes = []struct {
	name string
	set  func(a *app)
}{
	{"home", func(a *app) {}},
	{"playlist", func(a *app) {
		a.route.Set(route{page: pagePlaylist, id: "7"})
		a.loadingPl["7"] = true
	}},
	{"liked", func(a *app) {
		var tracks []music.Track
		for i := range 5 {
			tracks = append(tracks, music.Track{ID: fmt.Sprint("t", i), Name: "一首喜欢的歌", Duration: 200000})
		}
		a.route.Set(route{page: pagePlaylist, id: "liked"})
		a.playlists["liked"] = &music.Playlist{ID: "liked", Name: "喜欢的歌曲", Liked: true, Tracks: tracks, TrackCount: 120, More: true}
		a.likedPage = paged{more: true, loading: true}
	}},
	{"search", func(a *app) {
		a.route.Set(route{page: pageSearch, query: "春日影", kind: music.SearchTracks})
		a.searches[a.route.Peek()] = &searchData{page: paged{loading: true}}
	}},
	{"artists", func(a *app) {
		a.route.Set(route{page: pageSearch, query: "春日影", kind: music.SearchArtists})
		a.searches[a.route.Peek()] = &searchData{page: paged{loading: true}}
	}},
	{"onboarding", func(a *app) { a.ob.open.Set(true) }},
	{"lyrics", func(a *app) { a.nowPlaying.Set(true); a.npPane.Set(paneLyrics) }},
	{"stage", func(a *app) { a.nowPlaying.Set(true); a.npPane.Set(paneStage) }},
}

func skeletonApp(set func(a *app)) *app {
	a := newTestApp()
	a.settings = defaultSettings()
	a.homeLoading = true
	a.pl.Cue([]music.Track{{ID: "1", Name: "春日影"}})
	set(a)
	return a
}

// With NM_FRAMES set, saves each skeleton in the light and the dark, the
// shimmer partway across.
func TestSkeletonFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, s := range skeletonScenes {
		for _, dark := range []bool{false, true} {
			a := skeletonApp(s.set)
			tt := ui.NewTester(a.view, 1200, 800)
			tt.SetDark(dark)
			tt.Advance(450 * time.Millisecond)
			tt.Frame()
			name := s.name
			if dark {
				name += "-dark"
			}
			f, _ := os.Create(filepath.Join(dir, "skeleton-"+name+".png"))
			png.Encode(f, tt.Image())
			f.Close()
		}
	}
}
