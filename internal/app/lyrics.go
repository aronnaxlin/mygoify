package app

import (
	"context"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"mygoify/internal/lyrics"
	"mygoify/internal/music"
)

// lyricsState is what the app has of the lyrics of the track playing.
type lyricsState struct {
	track  string // the track they are of
	lines  []lyrics.Line
	loaded bool
	// noneBefore says the track before showed as having no lyrics.
	noneBefore bool
}

// lyricsSources is what the settings say of where a track's lyrics are
// asked: the LRCLIB server to ask, and the sources the listener turned on.
type lyricsSources struct {
	Server  string
	NetEase bool
	QQ      bool
}

// fetchLyrics finds a track's timed lyrics, or none, on the lyrics
// sources chosen in the settings; tests replace it. Made-up music has
// none: Spotify's, from them (useLyricSources).
var fetchLyrics = func(tr music.Track, src lyricsSources) ([]lyrics.Line, error) { return nil, nil }

// lyricsLater runs f after d, off the main thread; tests run it by hand.
var lyricsLater = func(d time.Duration, f func()) { time.AfterFunc(d, f) }

// lyricsWait is how long lyrics show as loading before they show as none:
// LRCLIB may take a quarter of a minute to say it is busy (DESIGN.md §7),
// and lyrics found later show then.
const lyricsWait = 4 * time.Second

// lyricsRetries are how long the app waits, one after another, to ask
// again for the lyrics of the track playing that LRCLIB couldn't be asked
// for.
var lyricsRetries = []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute}

// useLyricSources has fetchLyrics ask the lyrics sources, keeping what
// they find in the cache directory.
func useLyricSources() {
	client := &http.Client{Timeout: 20 * time.Second}
	var cache string
	if c, err := os.UserCacheDir(); err == nil {
		cache = filepath.Join(c, "mygoify", "lyrics")
	}
	fetchLyrics = func(tr music.Track, src lyricsSources) ([]lyrics.Line, error) {
		// NetEase first: it has word-timed lines, and translations, where
		// LRCLIB has neither (DESIGN.md §7).
		s := &lyrics.Sources{Cache: cache}
		if src.NetEase {
			s.All = append(s.All, &lyrics.NetEase{HTTP: client})
		}
		s.All = append(s.All, &lyrics.LRCLIB{HTTP: client, Base: strings.TrimRight(strings.TrimSpace(src.Server), "/")})
		if src.QQ {
			s.All = append(s.All, &lyrics.QQ{HTTP: client})
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		q := lyrics.Query{ID: tr.ID, Name: tr.Name, Album: tr.Album.Name, Duration: time.Duration(tr.Duration) * time.Millisecond}
		if len(tr.Artists) > 0 {
			q.Artist = tr.Artists[0].Name
		}
		return s.Find(ctx, q)
	}
}

// lyricsSourceChanged saves a change of the sources lyrics are asked of,
// and asks again for those of the track playing if none show: the source
// turned on may have them.
func (a *app) lyricsSourceChanged() {
	a.changed()
	a.askLyricsIfNone()
}

// askLyricsIfNone asks again for the lyrics of the track playing, if none
// show.
func (a *app) askLyricsIfNone() {
	if tr := a.pl.Current(); tr != nil && len(a.lyr.lines) == 0 {
		a.askLyrics(*tr, 0)
	}
}

// currentLyrics returns the lyrics of the track playing, and whether they
// have loaded.
func (a *app) currentLyrics() ([]lyrics.Line, bool) {
	tr := a.pl.Current()
	if tr == nil || a.lyr.track != tr.ID {
		return nil, false
	}
	return a.lyr.lines, a.lyr.loaded
}

// lyricsNone reports whether the track playing shows as having no lyrics:
// it has none, or while they load, the track before had none, so that Now
// Playing keeps its cover in the middle going from one song of an
// instrumental album to the next.
func (a *app) lyricsNone() bool {
	// Until the new track's lyrics are asked for, a.lyr is the last's.
	l := &a.lyr
	return len(l.lines) == 0 && (l.loaded || l.noneBefore)
}

// playbackChanged hears that what plays, or how, changed: a mix of
// Spotify's is kept, and a new track's lyrics load, and the next one's, to
// be at hand as it plays.
func (a *app) playbackChanged() {
	// A mix of Spotify's for the listener, played from anywhere.
	if uri, name := a.pl.Context(); music.IsMix(uri) {
		a.seeMix(uri, name, time.Now())
	}
	tr := a.pl.Current()
	if tr == nil || tr.ID == a.lyr.track {
		return
	}
	a.lyr = lyricsState{track: tr.ID, noneBefore: a.lyricsNone()}
	bump(a.lyricsRev)
	a.askLyrics(*tr, 0)
	id := tr.ID
	lyricsLater(lyricsWait, func() {
		a.post(func() {
			if a.lyr.track == id {
				a.lyr.loaded = true
				bump(a.lyricsRev)
			}
		})
	})
	if order, at := a.pl.PlayOrder(); at >= 0 && at+1 < len(order) {
		a.askLyrics(a.pl.Queue()[order[at+1]], 0)
	}
}

// askLyrics fetches t's lyrics, unless they are being fetched already, and
// shows them if t plays as they come. Of a track playing that no source
// could be asked for, it asks again later, the retry'th time.
func (a *app) askLyrics(t music.Track, retry int) {
	if a.lyrAsking[t.ID] {
		return
	}
	if a.lyrAsking == nil {
		a.lyrAsking = map[string]bool{}
	}
	a.lyrAsking[t.ID] = true
	src := lyricsSources{Server: a.settings.LyricsServer, NetEase: a.settings.LyricsNetEase, QQ: a.settings.LyricsQQ}
	go func() {
		lines, err := fetchLyrics(t, src)
		a.post(func() {
			delete(a.lyrAsking, t.ID)
			if err != nil {
				log.Printf("lyrics of %s: %v", t.ID, err)
			}
			// Of another track, they were fetched for the cache.
			if a.lyr.track != t.ID {
				return
			}
			// Unfound shows as none, not as loading still.
			a.lyr.loaded = true
			if err == nil {
				a.lyr.lines = lines
			}
			bump(a.lyricsRev)
			if err == nil {
				return
			}
			if retry < len(lyricsRetries) {
				lyricsLater(lyricsRetries[retry], func() {
					a.post(func() {
						if a.lyr.track == t.ID && len(a.lyr.lines) == 0 {
							a.askLyrics(t, retry+1)
						}
					})
				})
			}
		})
	}()
}

// showsTranslation says whether the lyrics' translations show. The
// sources that have them translate into Chinese only, so only a Chinese
// interface shows them: an English or a Japanese one showed a Chinese
// line under every line sung.
func showsTranslation() bool { return strings.HasPrefix(ui.Current().Locale(), "zh") }

// setLyrics gives the track playing lines, as loaded, for tests.
func (a *app) setLyrics(lines []lyrics.Line) {
	if tr := a.pl.Current(); tr != nil {
		a.lyr = lyricsState{track: tr.ID, lines: lines, loaded: true}
		bump(a.lyricsRev)
	}
}
