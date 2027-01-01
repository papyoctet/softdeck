package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// Faux serveur adb : vérifie qu'un branchement déclenche bien le passage du port par le câble.
func TestUSB(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	adbAddr = l.Addr().String()
	got, plug := make(chan string, 4), make(chan string)
	block := func(c net.Conn, s string) { fmt.Fprintf(c, "%04x%s", len(s), s) }
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				for {
					h := make([]byte, 4)
					if _, err := io.ReadFull(c, h); err != nil {
						return
					}
					n, _ := strconv.ParseInt(string(h), 16, 32)
					b := make([]byte, n)
					io.ReadFull(c, b)
					c.Write([]byte("OKAY"))
					switch s := string(b); {
					case s == "host:track-devices":
						block(c, "")
						for s := range plug {
							block(c, s)
						}
						return
					case s != "host:transport:KL1":
						c.Write([]byte("OKAY"))
						got <- s
						return
					}
				}
			}()
		}
	}()
	u := newUSB(t.TempDir(), 9000)
	go u.loop()
	is := func(want string) {
		t.Helper()
		for i := 0; i < 100; i++ {
			if u.status()["state"] == want {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("état %v, attendu %s", u.status(), want)
	}
	is("waiting")
	plug <- "KL1\tunauthorized\n"
	is("unauthorized")
	plug <- "KL1\tdevice\n192.168.1.5:5555\tdevice\n"
	if s := <-got; s != "reverse:forward:tcp:8787;tcp:9000" {
		t.Fatal(s)
	}
	is("ready")
	plug <- ""
	is("waiting")
}

func TestHosts(t *testing.T) {
	s := &Server{port: 8787}
	for h, want := range map[string]bool{"localhost:8787": true, "127.0.0.1:8787": true, "evil.com:8787": false, "localhost:3000": false, "localhost": false, "localhost.evil.com:8787": false} {
		if s.goodHost(h, true) != want {
			t.Error(h)
		}
	}
}

func TestDeck(t *testing.T) {
	d := defaultDeck()
	d.normalize()
	if n := len(d.Pages[0].Keys); n != 32 {
		t.Fatal(n)
	}
	for _, k := range d.Pages[0].Keys {
		if k.Action.Type == "keys" {
			if _, err := parseCombo(k.Action.Value); err != nil {
				t.Error(k.Label, err)
			}
		}
	}
	// Réglages abîmés : gardés de côté, jamais perdus.
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "config.json"), []byte("{"), 0o600)
	if _, err := openStore(dir); err != nil {
		t.Fatal(err)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "*.casse")); len(m) != 1 {
		t.Error("sauvegarde du fichier abîmé absente")
	}
}

func TestUnpack(t *testing.T) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, n := range []string{"platform-tools/adb", "platform-tools/adb.exe", "../../evil.sh"} {
		w, _ := z.Create(n)
		w.Write([]byte("x"))
	}
	z.Close()
	d := t.TempDir()
	if err := unpackADB(b.Bytes(), d); err != nil {
		t.Fatal(err)
	}
	if m, _ := filepath.Glob(d + "/*"); len(m) != 2 {
		t.Error(m)
	}
}

func TestMix(t *testing.T) {
	for m, want := range map[int][2]float64{0: {1, 1}, -100: {1, 0}, 100: {0, 1}, 40: {.6, 1}} {
		l, r := mixFactors(m)
		if !near(l, want[0]) || !near(r, want[1]) {
			t.Error(m, l, r)
		}
	}
	if !inList("DiscordPTB.exe", "TeamSpeak, discord.exe") || inList("jeu.exe", "Discord,") {
		t.Error("liste d'applis")
	}
}
