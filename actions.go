package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

type App struct {
	Name string `json:"name"`
	ID   string `json:"id"`
}

type Window struct {
	Title string `json:"title"`
	Path  string `json:"path"`
	Proc  string `json:"proc"`
}

// AudioState : -1 pour un volume inconnu.
type AudioState struct {
	Vol      int
	Muted    bool
	HasMic   bool
	MicMuted bool
}

var apps struct {
	sync.Mutex
	list []App
	at   time.Time
}

func appList(refresh bool) []App {
	apps.Lock()
	defer apps.Unlock()
	if apps.list == nil || refresh && time.Since(apps.at) > 10*time.Second {
		l := sysApps()
		sort.Slice(l, func(i, j int) bool { return strings.ToLower(l[i].Name) < strings.ToLower(l[j].Name) })
		apps.list, apps.at = l, time.Now()
		if apps.list == nil {
			apps.list = []App{}
		}
	}
	return apps.list
}

// findApp cherche une appli installée : nom exact, puis début du nom, puis mot contenu.
func findApp(name string) *App {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" {
		return nil
	}
	list := appList(false)
	tests := []func(string) bool{
		func(s string) bool { return s == n },
		func(s string) bool { return strings.HasPrefix(s, n+" ") },
		func(s string) bool { return strings.HasSuffix(s, " "+n) || strings.Contains(s, " "+n+" ") },
	}
	for _, t := range tests {
		for i := range list {
			if t(strings.ToLower(list[i].Name)) {
				return &list[i]
			}
		}
	}
	return nil
}

// resolvePath développe %VAR%, $VAR, ~ et les jokers.
func resolvePath(p string) (string, error) {
	p = strings.Trim(strings.TrimSpace(p), `"`)
	p = expandEnv(p)
	if strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(h, p[2:])
		}
	}
	if strings.ContainsAny(p, "*?") {
		m, _ := filepath.Glob(p)
		if len(m) == 0 {
			return "", fmt.Errorf("introuvable : %s", p)
		}
		return m[0], nil
	}
	if !strings.ContainsAny(p, `/\`) {
		q, err := exec.LookPath(p)
		if err != nil {
			return "", fmt.Errorf("introuvable : %s", p)
		}
		return q, nil
	}
	if _, err := os.Stat(p); err != nil {
		return "", fmt.Errorf("introuvable : %s", p)
	}
	return p, nil
}

var squirrel = regexp.MustCompile(`(?i)^(.*)\\app-[^\\]+\\([^\\]+\.exe)$`)

// stablePath évite les dossiers de version (Discord & co) qui changent à chaque mise à jour.
func stablePath(p string) (string, string) {
	if m := squirrel.FindStringSubmatch(p); m != nil {
		up := m[1] + `\Update.exe`
		if _, err := os.Stat(up); err == nil {
			return up, "--processStart " + m[2]
		}
	}
	return p, ""
}

func (a Action) procName() string {
	if a.Proc != "" {
		return a.Proc
	}
	if a.Path != "" {
		if p, err := resolvePath(a.Path); err == nil {
			b := filepath.Base(p)
			if !strings.EqualFold(b, "Update.exe") {
				return b
			}
		}
	}
	return ""
}

var webApps = map[string]string{"claude": "https://claude.ai", "discord": "https://discord.com/app", "spotify": "https://open.spotify.com"}

func (s *Server) launch(a Action) error {
	// Un lancement avec options doit toujours partir ; sinon on ramène la fenêtre ouverte.
	if pn := a.procName(); pn != "" && a.Args == "" && sysFocus(pn) {
		return nil
	}
	if a.Args == "" && sysAppFocus(a) {
		return nil
	}
	if a.Path != "" {
		p, err := resolvePath(a.Path)
		if err != nil {
			return err
		}
		cwd := a.Cwd
		if cwd == "" {
			cwd = filepath.Dir(p)
		}
		return sysStart(p, a.Args, cwd)
	}
	id := a.AppID
	if id == "" {
		app := findApp(a.Value)
		if app == nil {
			if u := webApps[strings.ToLower(a.Value)]; u != "" {
				return openURL(u) // pas d'appli ici : le site fait l'affaire
			}
			return fmt.Errorf("« %s » n'est pas installé ici : choisis le programme dans l'éditeur", a.Value)
		}
		id = app.ID
	}
	return sysStartApp(id)
}

func (s *Server) run(k *Key, usb bool) error {
	a := k.Action
	switch a.Type {
	case "volume":
		d := a.Amount
		if d == 0 {
			d = 4
		}
		return sysVolume(d)
	case "mute":
		return sysMute()
	case "mic":
		return sysMic()
	case "media":
		defer s.kickMedia()
		return sysMedia(a.Value)
	case "music":
		return s.music("")
	case "keys":
		return sysKeys(a.Value)
	case "app":
		return s.launch(a)
	case "url":
		u, err := url.Parse(a.Value)
		if err != nil || u.Scheme != "http" && u.Scheme != "https" {
			return errors.New("l'adresse doit commencer par http:// ou https://")
		}
		return openURL(u.String())
	case "text":
		return sysType(a.Value)
	case "lock":
		return sysLock()
	case "sleep":
		return sysSleep()
	case "command":
		if strings.TrimSpace(a.Value) == "" {
			return errors.New("commande vide")
		}
		return sysCommand(a.Value)
	case "airplane":
		return s.airplane(usb)
	case "page", "stat", "mix", "level", "":
		return nil
	}
	return fmt.Errorf("action inconnue : %s", a.Type)
}

func (s *Server) airplane(usb bool) error {
	s.store.mu.RLock()
	off, names := s.store.c.NetOff, s.store.c.NetNames
	s.store.mu.RUnlock()
	if !off && !usb {
		return errors.New("branche la tablette en USB d'abord : sans réseau, elle perdrait le PC")
	}
	names, err := sysNetwork(off, names)
	if err != nil {
		return err
	}
	return s.store.update(func(c *Config) { c.NetOff = !off; c.NetNames = names })
}

func openURL(u string) error {
	if runtime.GOOS == "windows" {
		return sysStart(u, "", "")
	}
	return startDetached(exec.Command("xdg-open", u))
}

func startDetached(c *exec.Cmd) error {
	if err := c.Start(); err != nil {
		return err
	}
	go c.Wait()
	return nil
}
