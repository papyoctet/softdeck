package main

import (
	"fmt"
	"io"
	"net"
	"testing"
	"time"
)

// Faux serveur adb : note les commandes reçues.
func TestPresenceWakesTablet(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	old := adbAddr
	adbAddr = l.Addr().String()
	defer func() { adbAddr = old }()
	got := make(chan string, 8)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				for i := 0; i < 2; i++ {
					h := make([]byte, 4)
					if _, err := io.ReadFull(c, h); err != nil {
						return
					}
					var n int
					fmt.Sscanf(string(h), "%04x", &n)
					b := make([]byte, n)
					io.ReadFull(c, b)
					got <- string(b)
					c.Write([]byte("OKAY"))
				}
			}()
		}
	}()
	st, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := newServer(st, 8787)
	s.usb.set("ready", "", []string{"TAB"})
	s.presence(-1) // inconnu : jamais d'extinction
	s.presence(599)
	if s.away {
		t.Fatal("absent trop tôt")
	}
	s.presence(600)
	if !s.away || s.state["away"] != true {
		t.Fatal("absence non signalée")
	}
	s.presence(0)
	for _, want := range []string{"host:transport:TAB", "shell:input keyevent 224"} {
		select {
		case g := <-got:
			if g != want {
				t.Fatalf("reçu %q, attendu %q", g, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("pas de réveil")
		}
	}
}
