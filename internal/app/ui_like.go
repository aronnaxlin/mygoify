package app

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygoify/internal/music"
	"mygoify/locales"
)

// likes are the songs the listener likes, which hearts show filled: the
// app asks about those it shows, a batch at a time, and keeps the answers
// while it runs. The player bar and the notch, which are there whatever
// plays, only show what is known: asking as songs come and go would spend
// the app's calls while the listener does nothing (DESIGN.md §4.2).

// wantLike notes a song shown, to ask about once the songs being shown
// with it are.
func (a *app) wantLike(id string) {
	if id == "" || a.profile == nil {
		return
	}
	if _, known := a.liked[id]; known || a.asking[id] {
		return
	}
	a.want = append(a.want, id)
	if a.likesQueued {
		return
	}
	// Asked together, once what wants them has been made: the rows of a
	// page ask one by one as they are.
	a.likesQueued = true
	ask := func() {
		a.likesQueued = false
		a.askLikes()
	}
	if a.ctx == nil {
		ask()
		return
	}
	a.ctx.Post(ask)
}

// askLikes asks which of the songs shown the listener likes, those not
// asked about yet, and keeps the answers. Songs a call fails for stay
// unknown, and are not asked about again until the listener signs in: a
// call while Spotify limits the app fails at once, and asking each frame
// would not help.
func (a *app) askLikes() {
	want := a.want
	a.want = want[:0]
	if len(want) == 0 {
		return
	}
	if a.asking == nil {
		a.asking = map[string]bool{}
	}
	var ids []string
	for _, id := range want {
		if _, known := a.liked[id]; known || a.asking[id] {
			continue
		}
		a.asking[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return
	}
	if a.liked == nil {
		a.liked = map[string]bool{}
	}
	go func() {
		likes, err := a.lib.Likes(ids)
		a.post(func() {
			for _, id := range ids {
				if !a.asking[id] {
					// Liked or unliked while the answer was coming: what
					// the listener did stands, not the answer.
					continue
				}
				if liked, ok := likes[id]; ok {
					a.liked[id] = liked
				}
				if err == nil {
					delete(a.asking, id)
				}
			}
			bump(a.likedRev)
		})
	}()
}

// setLikes marks the songs of a page shown as the listener likes them, as
// the liked songs' own page does.
func (a *app) setLikes(tracks []music.Track) {
	for i := range tracks {
		a.setLiked(tracks[i].ID, true)
	}
}

// toggleLike likes a song, or unlikes it, at once in the app
// and then with Spotify, which may refuse: the heart goes back then. Signed
// out, it asks the listener to sign in.
func (a *app) toggleLike(tr *music.Track) {
	if a.profile == nil {
		a.showMain()
		a.openOnboarding()
		return
	}
	id, like := tr.ID, !a.liked[tr.ID]
	a.setLiked(id, like)
	go func() {
		err := a.lib.Like(id, like)
		a.post(func() {
			if err != nil {
				a.setLiked(id, !like)
				a.toast.Set(locales.ActionFailed())
				return
			}
			// The liked songs' playlist changed: load it anew when shown.
			for _, pl := range a.mine {
				if pl.Liked {
					delete(a.playlists, pl.ID)
					bump(a.plRev)
					if r := a.route.Peek(); r.page == pagePlaylist && r.id == pl.ID {
						a.loadPlaylist(pl.ID, false)
					}
				}
			}
		})
	}()
}

// isLiked reports whether the listener likes tr: a song not asked about
// yet shows as not liked until the answer comes.
func (a *app) isLiked(tr *music.Track) bool {
	return a.liked[tr.ID]
}

// likeCurrent likes the song playing, or unlikes it, from the
// keyboard (⌘D), which shows no heart: a toast says which it did.
func (a *app) likeCurrent() {
	tr := a.pl.Current()
	if tr == nil {
		return
	}
	a.toggleLike(tr)
	switch {
	case a.profile == nil:
		return // asked to sign in
	case !a.isLiked(tr):
		a.toast.Set(locales.RemovedFromLiked())
	default:
		a.toast.Set(locales.AddedToLiked())
	}
}

func (a *app) setLiked(id string, like bool) {
	if a.liked == nil {
		a.liked = map[string]bool{}
	}
	a.liked[id] = like
	delete(a.asking, id)
	bump(a.likedRev)
}

// likeButton is a heart that likes tr: filled in red once liked. Liking
// pops it in on a spring while a ring swells around it and confetti flies
// out; unliking lets it give a little.
func (a *app) likeButton(tr *music.Track, size float32, color s.Color) ui.Element {
	c := ui.Current()
	isLiked := ui.NewMemo(func() bool {
		a.likedRev.Get()
		return a.isLiked(tr)
	})
	// The burst goes on a wrapper, which the heart's pop does not scale.
	wrap := ui.Box().Style(s.Align(s.Center), s.Justify(s.Center))
	pop := ui.NewAnimated(1, ui.Animation{Spring: ui.SpringOptions{Duration: 550 * time.Millisecond, Bounce: 0.55}})
	var burst time.Time
	accent := a.pal.accent
	wrap.Children(func() {
		b := iconButtonDyn(
			func() *ui.SVG {
				if isLiked.Get() {
					return iconHeartFill
				}
				return iconHeart
			},
			size,
			func() s.Color {
				if isLiked.Get() {
					return accent
				}
				return color
			},
			func() string {
				if isLiked.Get() {
					return locales.Unlike()
				}
				return locales.Like()
			},
		).Style(ui.LivePose(ui.AnimatedPose{Scale: pop}))
		b.OnClick(func() {
			switch {
			case a.profile == nil:
			case isLiked.Peek():
				pop.Jump(0.8)
				pop.Set(1)
			default:
				pop.Jump(0.2)
				pop.Set(1)
				burst = c.Now()
				wrap.Repaint()
			}
			a.toggleLike(tr)
		})
	})
	wrap.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if !burst.IsZero() && drawBurst(p, r, size, p.Now().Sub(burst), p.Theme().Resolve(accent)) {
			p.AnimationFrame()
		}
	})
	return wrap
}

// burstColors are the confetti's colors, around the heart's red.
var burstColors = []s.Color{
	s.Hex("#ff4d6d"), s.Hex("#ff9f1c"), s.Hex("#ffd166"),
	s.Hex("#c77dff"), s.Hex("#4cc9f0"), s.Hex("#ff70a6"),
}

const burstTime = 750 * time.Millisecond

// drawBurst draws the burst of a heart of size in r, at elapsed since the
// like, and reports whether it goes on.
func drawBurst(p *ui.Painter, r ui.Rect, size float32, elapsed time.Duration, accent s.Color) bool {
	t := float32(elapsed) / float32(burstTime)
	if t >= 1 || t < 0 {
		return false
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	out := func(x float32) float32 { return 1 - (1-x)*(1-x)*(1-x) } // ease out

	// The ring swells from the heart and thins away, in the first half.
	if rt := t * 2; rt < 1 {
		radius := size * (0.35 + 0.65*out(rt))
		width := size * 0.22 * (1 - rt)
		ring := (&ui.Path{}).Circle(cx, cy, radius)
		p.StrokePath(ring, width, accent.Alpha(0.9*(1-rt)))
	}

	// Two rings of confetti fly out, slowing, shrinking and fading; the
	// inner one a little behind and turned, as if thrown at once.
	for ring := range 2 {
		lag := float32(ring) * 0.08
		pt := (t - 0.12 - lag) / (0.88 - lag)
		if pt <= 0 {
			continue
		}
		pt = min(pt, 1)
		const n = 7
		dist := size * (0.55 + (1.15-0.25*float32(ring))*out(pt))
		dot := size * (0.16 - 0.04*float32(ring)) * (1 - pt*pt)
		alpha := 1 - pt*pt
		for i := range n {
			angle := (float64(i)/n + float64(ring)*0.5/n - 0.25) * 2 * math.Pi
			x := cx + dist*float32(math.Cos(angle))
			y := cy + dist*float32(math.Sin(angle))
			color := burstColors[(i+ring*3)%len(burstColors)].Alpha(alpha)
			p.Fill(ui.Rect{X: x - dot, Y: y - dot, W: 2 * dot, H: 2 * dot}, color, dot)
		}
	}
	return true
}
