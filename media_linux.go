package main

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

// ---- lecteurs de musique (MPRIS) ----

const mpris = "org.mpris.MediaPlayer2"
const mprisPath = "/org/mpris/MediaPlayer2"

func meta(o dbus.BusObject) map[string]dbus.Variant {
	v, err := o.GetProperty(mpris + ".Player.Metadata")
	if err != nil {
		return nil
	}
	d, _ := v.Value().(map[string]dbus.Variant)
	return d
}

// micros lit une durée ; selon les lecteurs, le type du nombre varie.
func micros(v dbus.Variant) time.Duration {
	switch n := v.Value().(type) {
	case int64:
		return time.Duration(n) * time.Microsecond
	case uint64:
		return time.Duration(n) * time.Microsecond
	case int32:
		return time.Duration(n) * time.Microsecond
	case uint32:
		return time.Duration(n) * time.Microsecond
	case float64:
		return time.Duration(n) * time.Microsecond
	}
	return 0
}

func sysPlayers() []Player {
	c, err := dbus.SessionBus()
	if err != nil {
		return nil
	}
	var names []string
	if c.BusObject().Call("org.freedesktop.DBus.ListNames", 0).Store(&names) != nil {
		return nil
	}
	var out []Player
	for _, n := range names {
		// playerctld ne fait que répéter les autres lecteurs.
		if !strings.HasPrefix(n, mpris+".") || strings.HasSuffix(n, ".playerctld") {
			continue
		}
		o := c.Object(n, mprisPath)
		v, err := o.GetProperty(mpris + ".Player.PlaybackStatus")
		if err != nil {
			continue
		}
		p := Player{ID: n, App: strings.ToLower(strings.Split(n[len(mpris)+1:], ".")[0])}
		st, _ := v.Value().(string)
		d := meta(o)
		p.Media.App, p.Media.Playing = p.App, st == "Playing"
		p.Media.Title, _ = d["xesam:title"].Value().(string)
		if a, ok := d["xesam:artist"].Value().([]string); ok {
			p.Media.Artist = strings.Join(a, ", ")
		}
		p.Len = micros(d["mpris:length"])
		if v, err := o.GetProperty(mpris + ".Player.Position"); err == nil && p.Len > 0 {
			p.Pos = micros(v)
		}
		p.Cover, _ = d["mpris:artUrl"].Value().(string)
		out = append(out, p)
	}
	return out
}

func sysPlayerDo(id, cmd string) error {
	c, err := dbus.SessionBus()
	if err != nil {
		return err
	}
	m := map[string]string{"play": "PlayPause", "next": "Next", "prev": "Previous", "stop": "Stop"}[cmd]
	if m == "" {
		return errors.New("commande média inconnue")
	}
	return c.Object(id, mprisPath).Call(mpris+".Player."+m, 0).Err
}

func sysMedia(v string) error {
	p := pickPlayer(sysPlayers(), false)
	if p == nil {
		return errors.New("aucun lecteur ouvert")
	}
	return sysPlayerDo(p.ID, v)
}

// coverAddr n'accepte que les serveurs d'images de Spotify : l'adresse vient d'un autre programme.
func coverAddr(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Port() != "" {
		return ""
	}
	h := strings.ToLower(u.Hostname())
	if h == "open.spotify.com" && strings.HasPrefix(u.Path, "/image/") { // vieille adresse, morte
		return "https://i.scdn.co" + u.Path
	}
	if strings.HasSuffix(h, ".scdn.co") || strings.HasSuffix(h, ".spotifycdn.com") {
		return u.String()
	}
	return ""
}

var coverHTTP = &http.Client{Timeout: 4 * time.Second, CheckRedirect: func(r *http.Request, _ []*http.Request) error {
	if coverAddr(r.URL.String()) == "" {
		return errors.New("redirection refusée")
	}
	return nil
}}

func sysPlayerArt(id string) []byte {
	c, err := dbus.SessionBus()
	if err != nil {
		return nil
	}
	a, _ := meta(c.Object(id, mprisPath))["mpris:artUrl"].Value().(string)
	if u, err := url.Parse(a); err == nil && u.Scheme == "file" {
		if st, err := os.Stat(u.Path); err != nil || !st.Mode().IsRegular() || st.Size() > maxCover {
			return nil
		}
		b, _ := os.ReadFile(u.Path)
		return b
	}
	if a = coverAddr(a); a == "" {
		return nil
	}
	r, err := coverHTTP.Get(a)
	if err != nil {
		return nil
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil
	}
	b, _ := io.ReadAll(io.LimitReader(r.Body, maxCover+1))
	return b
}
