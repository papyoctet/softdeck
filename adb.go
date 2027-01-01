package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Liaison USB : on parle directement au serveur adb (port 5037). « track-devices »
// prévient à l'instant où la tablette est branchée, puis « reverse » fait passer
// notre port par le câble : la tablette joint le PC sur 127.0.0.1.

type usbLink struct {
	mu      sync.Mutex
	port    int
	dir     string
	state   string // absent | waiting | unauthorized | ready | error
	detail  string
	serials []string
	kick    chan struct{}
}

var adbAddr = "127.0.0.1:5037"

func newUSB(dir string, port int) *usbLink {
	return &usbLink{dir: dir, port: port, state: "absent", kick: make(chan struct{}, 1)}
}

func exeName(n string) string {
	if runtime.GOOS == "windows" {
		return n + ".exe"
	}
	return n
}

func (u *usbLink) bin() string {
	c := []string{filepath.Join(u.dir, "adb", exeName("adb"))}
	if e, err := os.Executable(); err == nil {
		c = append(c, filepath.Join(filepath.Dir(e), "platform-tools", exeName("adb")))
	}
	for _, p := range c {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	p, _ := exec.LookPath("adb")
	return p
}

func (u *usbLink) set(state, detail string, serials []string) {
	u.mu.Lock()
	if u.state != state || u.detail != detail {
		log.Printf("câble : %s %s", state, detail)
	}
	u.state, u.detail, u.serials = state, detail, serials
	u.mu.Unlock()
}

func (u *usbLink) status() map[string]any {
	u.mu.Lock()
	defer u.mu.Unlock()
	return map[string]any{"state": u.state, "detail": u.detail, "devices": len(u.serials)}
}

func (u *usbLink) loop() {
	for {
		if err := u.track(); err != nil && u.bin() == "" {
			u.set("absent", "", nil)
		} else if err != nil {
			u.set("error", err.Error(), nil)
		}
		select {
		case <-u.kick:
		case <-time.After(3 * time.Second):
		}
	}
}

func adbSend(c net.Conn, cmd string) error {
	c.SetDeadline(time.Now().Add(6 * time.Second))
	if _, err := fmt.Fprintf(c, "%04x%s", len(cmd), cmd); err != nil {
		return err
	}
	return adbStatus(c)
}

func adbStatus(c net.Conn) error {
	b := make([]byte, 4)
	if _, err := io.ReadFull(c, b); err != nil {
		return err
	}
	if string(b) == "OKAY" {
		return nil
	}
	m, err := adbBlock(c)
	if err != nil {
		return err
	}
	return errors.New("adb : " + m)
}

func adbBlock(c net.Conn) (string, error) {
	b := make([]byte, 4)
	if _, err := io.ReadFull(c, b); err != nil {
		return "", err
	}
	n, err := strconv.ParseUint(string(b), 16, 16)
	if err != nil {
		return "", err
	}
	d := make([]byte, n)
	_, err = io.ReadFull(c, d)
	return string(d), err
}

func (u *usbLink) track() error {
	c, err := net.DialTimeout("tcp", adbAddr, time.Second)
	if err != nil {
		bin := u.bin()
		if bin == "" {
			return errors.New("adb absent")
		}
		cmd := exec.Command(bin, "start-server")
		hideWindow(cmd)
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("adb ne démarre pas : %w", err)
		}
		if c, err = net.DialTimeout("tcp", adbAddr, 2*time.Second); err != nil {
			return err
		}
	}
	defer c.Close()
	if err := adbSend(c, "host:track-devices"); err != nil {
		return err
	}
	u.set("waiting", "", nil)
	lines := make(chan string)
	fail := make(chan error, 1)
	done := make(chan struct{})
	defer close(done)
	c.SetDeadline(time.Time{})
	go func() {
		for {
			s, err := adbBlock(c)
			if err != nil {
				fail <- err
				return
			}
			select {
			case lines <- s:
			case <-done:
				return
			}
		}
	}()
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	last := ""
	for {
		select {
		case last = <-lines:
		case <-tick.C: // au cas où la tablette aurait redémarré son service USB
		case err := <-fail:
			return err
		}
		u.apply(last)
	}
}

func (u *usbLink) apply(list string) {
	state, detail := "waiting", ""
	var ok []string
	for _, l := range strings.Split(list, "\n") {
		f := strings.Split(strings.TrimSpace(l), "\t")
		if len(f) > 1 && strings.HasPrefix(f[1], "no permissions") && len(ok) == 0 {
			state, detail = "error", "Linux n'autorise pas l'accès à la tablette. Débranche-la, rebranche-la, puis redémarre le PC si ça continue."
			continue
		}
		if len(f) != 2 || strings.Contains(f[0], ":") { // « ip:port » = adb par le réseau, ignoré
			continue
		}
		switch f[1] {
		case "device":
			if err := u.reverse(f[0]); err != nil {
				detail = err.Error()
				state = "error"
			} else {
				ok = append(ok, f[0])
			}
		case "offline":
			detail = "bloqué : Android ne répond plus par le câble"
		case "unauthorized", "authorizing":
			if len(ok) == 0 {
				state = "unauthorized"
			}
		}
	}
	if len(ok) > 0 {
		state, detail = "ready", ""
	}
	u.mu.Lock()
	old := u.serials
	u.mu.Unlock()
	u.set(state, detail, ok)
	for _, s := range ok {
		if !slices.Contains(old, s) { // tablette branchée ou PC qui vient de démarrer
			go u.wake(s)
		}
	}
}

// wake rallume l'écran de la tablette. Sans effet s'il l'est déjà.
func (u *usbLink) wake(serial string) error {
	c, err := net.DialTimeout("tcp", adbAddr, time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := adbSend(c, "host:transport:"+serial); err != nil {
		return err
	}
	if err := adbSend(c, "shell:input keyevent 224"); err != nil {
		return err
	}
	_, err = io.Copy(io.Discard, c)
	return err
}

func (u *usbLink) wakeAll() {
	u.mu.Lock()
	l := slices.Clone(u.serials)
	u.mu.Unlock()
	for _, s := range l {
		go u.wake(s)
	}
}

func (u *usbLink) reverse(serial string) error {
	c, err := net.DialTimeout("tcp", adbAddr, time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := adbSend(c, "host:transport:"+serial); err != nil {
		return err
	}
	// Côté tablette le port est toujours 8787 ; côté PC c'est le nôtre.
	if err := adbSend(c, fmt.Sprintf("reverse:forward:tcp:%d;tcp:%d", defaultPort, u.port)); err != nil {
		return err
	}
	return adbStatus(c)
}

func adbURL() string {
	p := map[string]string{"windows": "windows", "linux": "linux", "darwin": "darwin"}[runtime.GOOS]
	return "https://dl.google.com/android/repository/platform-tools-latest-" + p + ".zip"
}

// install récupère l'outil officiel de Google (adb), à la demande de l'utilisateur.
func (u *usbLink) install() error {
	cl := http.Client{Timeout: 3 * time.Minute}
	r, err := cl.Get(adbURL())
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("téléchargement refusé : %s", r.Status)
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	if err != nil {
		return err
	}
	if err := unpackADB(b, filepath.Join(u.dir, "adb")); err != nil {
		return err
	}
	select {
	case u.kick <- struct{}{}:
	default:
	}
	return nil
}

func unpackADB(b []byte, dst string) error {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, 0o700); err != nil {
		return err
	}
	want := map[string]bool{"adb": true, "adb.exe": true, "AdbWinApi.dll": true, "AdbWinUsbApi.dll": true}
	n := 0
	for _, f := range z.File {
		base := filepath.Base(f.Name)
		if f.FileInfo().IsDir() || !want[base] {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return err
		}
		d, err := io.ReadAll(io.LimitReader(r, 64<<20))
		r.Close()
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dst, base), d, 0o755); err != nil {
			return err
		}
		n++
	}
	if n == 0 {
		return errors.New("adb introuvable dans l'archive")
	}
	return nil
}

// installAPK pose l'appli sur la tablette branchée puis l'ouvre.
func (u *usbLink) installAPK(apk []byte) error {
	u.mu.Lock()
	n := len(u.serials)
	serial := ""
	if n > 0 {
		serial = u.serials[0]
	}
	u.mu.Unlock()
	if n != 1 {
		return fmt.Errorf("il faut une seule tablette branchée et autorisée (%d vue)", n)
	}
	bin := u.bin()
	if bin == "" {
		return errors.New("outil USB non installé")
	}
	p := filepath.Join(u.dir, "SoftDeck.apk")
	if err := os.WriteFile(p, apk, 0o600); err != nil {
		return err
	}
	run := func(a ...string) (string, error) {
		c := exec.Command(bin, append([]string{"-s", serial}, a...)...)
		hideWindow(c)
		o, err := c.CombinedOutput()
		return strings.TrimSpace(string(o)), err
	}
	if o, err := run("install", "-r", p); err != nil || strings.Contains(o, "Failure") {
		return fmt.Errorf("installation refusée : %s", o)
	}
	// Permet à l'appli de relancer le débogage USB quand il se bloque. Sans elle, il faut rebrancher le câble.
	if o, err := run("shell", "pm", "grant", "fr.softdeck", "android.permission.WRITE_SECURE_SETTINGS"); err != nil || o != "" {
		log.Printf("câble : relance automatique indisponible : %s", o)
	}
	if o, err := run("shell", "am", "start", "-n", "fr.softdeck/.Main"); err != nil {
		return fmt.Errorf("installée, mais pas ouverte : %s", o)
	}
	return nil
}
