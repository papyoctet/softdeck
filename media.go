package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"strings"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// Player est un lecteur ouvert, tel que le système l'annonce (SMTC sous Windows, MPRIS sous Linux).
type Player struct {
	ID    string // à rendre à sysPlayerDo et sysPlayerArt
	App   string // nom en minuscules
	Cover string // change quand la pochette change
	Media Media
	Pos   time.Duration // position dans le morceau, au moment de la lecture
	Len   time.Duration // 0 si inconnue
}

// Progress : position P (ms) à l'heure At du PC. La tablette avance seule entre deux messages.
type Progress struct {
	P  int64 `json:"p"`
	D  int64 `json:"d"`
	At int64 `json:"at"`
}

type progressTracker struct {
	last   Progress
	key    string
	play   bool
	raw    time.Duration
	frozen bool
}

// next ne renvoie un nouveau repère que si le morceau, la lecture ou la position a vraiment changé.
func (t *progressTracker) next(p *Player, now int64) Progress {
	if p == nil || p.Len <= 0 {
		*t = progressTracker{}
		return Progress{}
	}
	key := p.ID + "|" + p.Media.Title + "|" + p.Media.Artist
	pos, d := p.Pos.Milliseconds(), p.Len.Milliseconds()
	want := t.last.P
	if t.play {
		want += now - t.last.At
	}
	same := key == t.key
	// Certaines versions de Spotify sous Linux annoncent toujours 0 : on compte alors nous-mêmes.
	t.frozen = same && p.Pos == 0 && t.raw == 0 && (t.play || t.frozen)
	if t.frozen {
		pos = want
	}
	pos = max(0, min(pos, d))
	if !same || p.Media.Playing != t.play || d != t.last.D || max(pos-want, want-pos) > 1200 && want < d {
		t.last = Progress{pos, d, now}
	}
	t.key, t.play, t.raw = key, p.Media.Playing, p.Pos
	return t.last
}

type Media struct {
	Title   string `json:"title"`
	Artist  string `json:"artist"`
	Playing bool   `json:"playing"`
	App     string `json:"app"`
}

// pickPlayer : le lecteur qui joue ; pour la tuile, Spotify passe devant dès qu'il est ouvert.
func pickPlayer(l []Player, tile bool) *Player {
	var best *Player
	score := -1
	for i := range l {
		n := 0
		if l[i].Media.Playing {
			n += 2
		}
		if strings.Contains(l[i].App, "spotify") {
			n++
			if tile {
				n += 4
			}
		}
		if n > score {
			best, score = &l[i], n
		}
	}
	return best
}

// music exécute un bouton de la tuile ; sans lecteur ouvert, elle ouvre Spotify.
func (s *Server) music(cmd string) error {
	spotify := Action{Type: "app", Value: "Spotify"}
	if isWindows {
		spotify.Proc = "Spotify.exe"
	}
	if cmd == "" || cmd == "open" {
		return s.launch(spotify)
	}
	if cmd != "play" && cmd != "next" && cmd != "prev" {
		return errors.New("commande média inconnue")
	}
	p := pickPlayer(sysPlayers(), true)
	if p == nil {
		return s.launch(spotify)
	}
	err := sysPlayerDo(p.ID, cmd)
	s.kickMedia()
	return err
}

func (s *Server) kickMedia() {
	select {
	case s.mediaKick <- struct{}{}:
	default:
	}
}

// mediaLoop suit la musique à part : un lecteur lent ne doit jamais retarder les touches.
func (s *Server) mediaLoop() {
	var cover string
	var tries int
	var since time.Time
	var track progressTracker
	for {
		if s.hasClients() {
			l := sysPlayers()
			now, tile := Media{}, Media{}
			if p := pickPlayer(l, false); p != nil {
				now = p.Media
			}
			p := pickPlayer(l, true)
			c := ""
			if p != nil {
				tile, c = p.Media, p.ID+"|"+p.Cover
			}
			s.setState(map[string]any{"media": now, "music": tile, "prog": track.next(p, localMillis())})
			if c != cover {
				cover, tries, since = c, 0, time.Now()
			}
			// Windows annonce parfois le titre avant la bonne pochette : on relit deux fois.
			if tries < 3 && time.Since(since) >= []time.Duration{0, 1200 * time.Millisecond, 4 * time.Second}[tries] {
				tries++
				art := ""
				if p != nil {
					art = coverURL(sysPlayerArt(p.ID), p.App)
				}
				if art != "" && !isWindows {
					tries = 3
				}
				if art != "" || tries == 1 {
					s.setState(map[string]any{"art": art})
				}
			}
		}
		select {
		case <-s.mediaKick:
			time.Sleep(120 * time.Millisecond) // le temps que le lecteur réagisse
		case <-time.After(700 * time.Millisecond):
		}
	}
}

const maxCover = 8 << 20

// coverURL réduit la pochette à 360 px : nette sur la tuile, légère pour la tablette.
func coverURL(b []byte, app string) string {
	if len(b) == 0 || len(b) > maxCover {
		return ""
	}
	if c, _, err := image.DecodeConfig(bytes.NewReader(b)); err != nil || c.Width < 1 || c.Height < 1 || c.Width > 5000 || c.Height > 5000 {
		return ""
	}
	im, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return ""
	}
	r := im.Bounds()
	if strings.Contains(app, "spotify") {
		r = unbrand(im)
	}
	n := min(r.Dx(), r.Dy()) // carré centré
	r = image.Rect(0, 0, n, n).Add(image.Pt(r.Min.X+(r.Dx()-n)/2, r.Min.Y+(r.Dy()-n)/2))
	out := min(n, 360)
	dst := image.NewRGBA(image.Rect(0, 0, out, out))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.RGBA{17, 25, 48, 255}), image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), im, r, draw.Over, nil)
	var o bytes.Buffer
	if jpeg.Encode(&o, dst, &jpeg.Options{Quality: 85}) != nil {
		return ""
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(o.Bytes())
}

// unbrand : certaines versions de Spotify donnent à Windows une image de 300 px où la pochette
// n'occupe que 234 px, avec des marges unies et leur logo dessous. On ne garde que la pochette.
func unbrand(im image.Image) image.Rectangle {
	r := im.Bounds()
	if r.Dx() != 300 || r.Dy() != 300 {
		return r
	}
	ref := im.At(r.Min.X+2, r.Min.Y+2)
	for _, x := range []int{2, 15, 28, 271, 284, 297} {
		for y := 2; y < 300; y += 9 {
			if !same(ref, im.At(r.Min.X+x, r.Min.Y+y)) {
				return r
			}
		}
	}
	return image.Rect(33, 0, 267, 234).Add(r.Min)
}

func same(a, b color.Color) bool {
	r1, g1, b1, a1 := a.RGBA()
	r2, g2, b2, a2 := b.RGBA()
	d := func(x, y uint32) bool { return max(x, y)-min(x, y) < 0x0600 }
	return d(r1, r2) && d(g1, g2) && d(b1, b2) && d(a1, a2)
}
