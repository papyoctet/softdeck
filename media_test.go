package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"time"
)

func solid(w, h int, f func(x, y int) color.Color) []byte {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			m.Set(x, y, f(x, y))
		}
	}
	var b bytes.Buffer
	png.Encode(&b, m)
	return b.Bytes()
}

func TestCover(t *testing.T) {
	size := func(u string) int {
		b, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(u, "data:image/jpeg;base64,"))
		c, _, err := image.DecodeConfig(bytes.NewReader(b))
		if err != nil || c.Width != c.Height {
			t.Fatal(err, c)
		}
		return c.Width
	}
	art := func(x, y int) color.Color { return color.RGBA{uint8(x), uint8(y), 90, 255} }
	framed := solid(300, 300, func(x, y int) color.Color {
		if x < 33 || x >= 267 || y >= 234 {
			return color.Black
		}
		return art(x, y)
	})
	if n := size(coverURL(framed, "spotify.exe")); n != 234 {
		t.Error("cadre Spotify gardé", n)
	}
	if n := size(coverURL(framed, "vlc")); n != 300 {
		t.Error("autre lecteur rogné", n)
	}
	if n := size(coverURL(solid(300, 300, art), "spotify.exe")); n != 300 {
		t.Error("vraie pochette rognée", n)
	}
	if n := size(coverURL(solid(800, 500, art), "x")); n != 360 {
		t.Error(n)
	}
	if coverURL([]byte("<svg/>"), "x") != "" {
		t.Error("fichier qui n'est pas une image accepté")
	}
}

func TestPickPlayer(t *testing.T) {
	l := []Player{{ID: "s", App: "spotify"}, {ID: "f", App: "firefox", Media: Media{Playing: true}}}
	if pickPlayer(l, true).ID != "s" || pickPlayer(l, false).ID != "f" || pickPlayer(l[1:], true).ID != "f" || pickPlayer(nil, true) != nil {
		t.Error("mauvais lecteur choisi")
	}
}

func TestProgress(t *testing.T) {
	var k progressTracker
	at := func(title string, play bool, pos, now int64) int64 {
		p := &Player{Media: Media{Title: title, Playing: play}, Pos: time.Duration(pos) * time.Millisecond, Len: 200 * time.Second}
		return k.next(p, now).At
	}
	for i, c := range []struct {
		title    string
		play     bool
		pos, now int64
		at       int64
	}{
		{"a", true, 10000, 1000, 1000},
		{"a", true, 10700, 1700, 1000},  // avance normale : rien à envoyer
		{"a", true, 60000, 2400, 2400},  // avance rapide
		{"a", false, 60500, 2900, 2900}, // pause
		{"a", false, 60500, 9000, 2900}, // toujours en pause
		{"a", true, 60500, 9500, 9500},  // reprise
		{"b", true, 0, 10000, 10000},    // morceau suivant
		{"b", true, 0, 15000, 10000},    // lecteur qui annonce toujours 0
		{"b", false, 0, 16000, 16000},   // sa pause garde la position comptée
		{"b", false, 0, 17000, 16000},
	} {
		if g := at(c.title, c.play, c.pos, c.now); g != c.at {
			t.Error(i, g, c.at)
		}
	}
	if k.last.P != 6000 {
		t.Error(k.last)
	}
	if k.next(nil, 1) != (Progress{}) {
		t.Error("sans lecteur")
	}
}
