package app

import (
	"image"
	"os"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygoify/internal/library"
	"mygoify/internal/music"
	"mygoify/internal/playback"
)

func init() {
	// Tests look elements up by their Chinese labels: fix the language
	// to Simplified Chinese so tests pass regardless of host system locale.
	if os.Getenv("MYGO_LOCALE") == "" {
		_ = os.Setenv("MYGO_LOCALE", "zh-Hans")
	}
}

func newTestApp() *app {
	a := newApp()
	a.lib = &stubLib{Fake: library.NewFake()}
	a.art = newArtCache(func(func()) {})
	a.pl = playback.New(func(func()) {}, playback.NewFake())
	a.pl.Changed = a.syncPlayer
	a.pl.SetVolume(0.5)
	a.volume.Set(0.5)
	a.syncPlayer()
	return a
}

// stubLib answers as the fake library does, but for what a test sets
// here, to see what the app asks or to answer otherwise.
type stubLib struct {
	*library.Fake
	like      func(id string, like bool) error
	album     func(id string) (*music.AlbumProfile, error)
	artist    func(id string) (*music.ArtistProfile, error)
	follow    func(id string, follow bool) error
	saveAlbum func(id string, save bool) error
	search    func(q string, kind music.SearchType, limit, offset int) (music.SearchResult, error)
	playlist  func(id string) (*music.Playlist, error)
	likedMore func() ([]music.Track, bool, error)
	likes     func(ids []string) (map[string]bool, error)
	create    func(name string) (*music.Playlist, error)
	rename    func(id, name string) error
	add       func(id string, tracks ...string) error
	remove    func(id string, tracks ...string) error
	delete    func(id string) error
}

// stub returns the stub library of a test's app.
func stub(a *app) *stubLib { return a.lib.(*stubLib) }

func (s *stubLib) Like(id string, like bool) error {
	if s.like != nil {
		return s.like(id, like)
	}
	return s.Fake.Like(id, like)
}

func (s *stubLib) Album(id string) (*music.AlbumProfile, error) {
	if s.album != nil {
		return s.album(id)
	}
	return s.Fake.Album(id)
}

func (s *stubLib) Artist(id string) (*music.ArtistProfile, error) {
	if s.artist != nil {
		return s.artist(id)
	}
	return s.Fake.Artist(id)
}

func (s *stubLib) FollowArtist(id string, follow bool) error {
	if s.follow != nil {
		return s.follow(id, follow)
	}
	return s.Fake.FollowArtist(id, follow)
}

func (s *stubLib) SaveAlbum(id string, save bool) error {
	if s.saveAlbum != nil {
		return s.saveAlbum(id, save)
	}
	return s.Fake.SaveAlbum(id, save)
}

func (s *stubLib) Search(q string, kind music.SearchType, limit, offset int) (music.SearchResult, error) {
	if s.search != nil {
		return s.search(q, kind, limit, offset)
	}
	return s.Fake.Search(q, kind, limit, offset)
}

func (s *stubLib) Playlist(id string) (*music.Playlist, error) {
	if s.playlist != nil {
		return s.playlist(id)
	}
	return s.Fake.Playlist(id)
}

func (s *stubLib) LikedMore() ([]music.Track, bool, error) {
	if s.likedMore != nil {
		return s.likedMore()
	}
	return s.Fake.LikedMore()
}

func (s *stubLib) Likes(ids []string) (map[string]bool, error) {
	if s.likes != nil {
		return s.likes(ids)
	}
	return s.Fake.Likes(ids)
}

func (s *stubLib) CreatePlaylist(name string) (*music.Playlist, error) {
	if s.create != nil {
		return s.create(name)
	}
	return s.Fake.CreatePlaylist(name)
}

func (s *stubLib) RenamePlaylist(id, name string) error {
	if s.rename != nil {
		return s.rename(id, name)
	}
	return s.Fake.RenamePlaylist(id, name)
}

func (s *stubLib) AddToPlaylist(id string, tracks ...string) error {
	if s.add != nil {
		return s.add(id, tracks...)
	}
	return s.Fake.AddToPlaylist(id, tracks...)
}

func (s *stubLib) RemoveFromPlaylist(id string, tracks ...string) error {
	if s.remove != nil {
		return s.remove(id, tracks...)
	}
	return s.Fake.RemoveFromPlaylist(id, tracks...)
}

func (s *stubLib) DeletePlaylist(id string) error {
	if s.delete != nil {
		return s.delete(id)
	}
	return s.Fake.DeletePlaylist(id)
}

// searchFake finds tracks in the fake library, for the tests that look at
// covers: what it lacks, it stands in for with a track of its own.
func searchFake(q string, n int) ([]music.Track, error) {
	f := library.NewFake()
	res, err := f.Search(q, music.SearchTracks, n, 0)
	if err != nil || len(res.Tracks) > 0 {
		return res.Tracks, err
	}
	all, err := f.Search("", music.SearchTracks, 50, 0)
	if err != nil || len(all.Tracks) == 0 {
		return nil, err
	}
	return all.Tracks[len(q)%len(all.Tracks):][:1], nil
}

// settled shows a view once what it set going has come to rest.
func settled(tt *ui.Tester) {
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
}

// coverImage is a cover of its own, top to bottom from one color to another.
func coverImage(from, to style.Color) *image.RGBA {
	const size = 96
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		c := from.Mix(to, float32(y)/size)
		for x := range size {
			i := img.PixOffset(x, y)
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, 255
		}
	}
	return img
}

// images are the pictures of a cover at url, of no size given, which every
// size asked of them is.
func images(url string) music.Images { return music.Images{{URL: url}} }

// giveCover makes img the cover at url, as if it had loaded, its backdrop
// with it.
func giveCover(a *app, url string, img *image.RGBA) {
	art := &artwork{bmp: ui.NewBitmap(img), tint: dominantColor(img), used: a.art.now()}
	a.art.put(url, art)
	bd := *art
	bd.backdrop = ui.NewBitmap(blurImage(img))
	a.art.put(url+"#backdrop", &bd)
}
