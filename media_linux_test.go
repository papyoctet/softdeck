package main

import (
	"bufio"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/prop"
)

type fakePlayer struct{ got chan string }

func (f *fakePlayer) PlayPause() *dbus.Error { f.got <- "play"; return nil }
func (f *fakePlayer) Next() *dbus.Error      { f.got <- "next"; return nil }
func (f *fakePlayer) Previous() *dbus.Error  { f.got <- "prev"; return nil }

func TestMPRIS(t *testing.T) {
	d := exec.Command("dbus-daemon", "--session", "--print-address", "--nofork")
	o, _ := d.StdoutPipe()
	if d.Start() != nil {
		t.Skip("dbus-daemon absent")
	}
	defer d.Process.Kill()
	addr, _ := bufio.NewReader(o).ReadString('\n')
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", strings.TrimSpace(addr))
	c, err := dbus.Connect(strings.TrimSpace(addr))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	img := filepath.Join(t.TempDir(), "po chette.png")
	os.WriteFile(img, solid(64, 64, func(x, y int) color.Color { return color.White }), 0o600)
	f := &fakePlayer{make(chan string, 9)}
	c.Export(f, mprisPath, mpris+".Player")
	prop.Export(c, mprisPath, prop.Map{mpris + ".Player": {
		"Position":       {Value: int64(30e6)},
		"PlaybackStatus": {Value: "Playing"},
		"Metadata":       {Value: map[string]dbus.Variant{"mpris:length": dbus.MakeVariant(uint64(200e6)), "xesam:title": dbus.MakeVariant("Titre"), "xesam:artist": dbus.MakeVariant([]string{"A", "B"}), "mpris:artUrl": dbus.MakeVariant("file://" + strings.ReplaceAll(img, " ", "%20"))}}}})
	c.RequestName(mpris+".spotify", 0)
	l := sysPlayers()
	if len(l) != 1 || l[0].App != "spotify" || l[0].Media != (Media{"Titre", "A, B", true, "spotify"}) || l[0].Pos != 30*time.Second || l[0].Len != 200*time.Second {
		t.Fatalf("%+v", l)
	}
	if coverURL(sysPlayerArt(l[0].ID), "spotify") == "" {
		t.Error("pochette locale non lue")
	}
	for _, b := range []string{"play", "next", "prev"} {
		if err := sysPlayerDo(l[0].ID, b); err != nil {
			t.Error(err)
		} else if g := <-f.got; g != b {
			t.Error(b, g)
		}
	}
}

func TestCoverAddr(t *testing.T) {
	for a, want := range map[string]string{"https://i.scdn.co/image/ab": "https://i.scdn.co/image/ab", "https://open.spotify.com/image/ab": "https://i.scdn.co/image/ab",
		"http://i.scdn.co/image/ab": "", "https://192.168.1.1/x": "", "https://evil-scdn.co/x": "", "https://i.scdn.co:8443/x": ""} {
		if g := coverAddr(a); g != want {
			t.Error(a, g)
		}
	}
}
