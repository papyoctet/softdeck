package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// loadSessionEnv récupère l'affichage courant : lancé au démarrage par systemd, SoftDeck
// existe avant le bureau et ne le connaît pas encore.
func loadSessionEnv() {
	for _, l := range strings.Split(output("systemctl", "--user", "show-environment"), "\n") {
		k, v, ok := strings.Cut(l, "=")
		if !ok {
			continue
		}
		switch k {
		case "DISPLAY", "WAYLAND_DISPLAY", "XAUTHORITY", "XDG_CURRENT_DESKTOP", "XDG_SESSION_TYPE", "KDE_FULL_SESSION", "KDE_SESSION_VERSION", "PATH", "XDG_DATA_DIRS":
			if strings.HasPrefix(v, "$'") {
				continue
			}
			os.Setenv(k, strings.Trim(v, `"`))
		}
	}
}

func desktop() string {
	d := strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP"))
	for _, n := range []string{"kde", "gnome", "gamescope"} {
		if strings.Contains(d, n) {
			return n
		}
	}
	return d
}

func runStdin(in, n string, a ...string) error {
	if !has(n) {
		return fmt.Errorf("il manque « %s » sur ce Linux", n)
	}
	c := exec.Command(n, a...)
	c.Stdin = strings.NewReader(in)
	return c.Run()
}

// ---- identité des applis (Flatpak comprises) ----

var (
	namesMu sync.Mutex
	names   = map[string][]string{}
)

// appNames : noms sous lesquels la fenêtre d'une appli peut se présenter.
func appNames(id string) []string {
	namesMu.Lock()
	defer namesMu.Unlock()
	if n, ok := names[id]; ok {
		return n
	}
	m := readDesktop(id)
	base := strings.ToLower(strings.TrimSuffix(filepath.Base(id), ".desktop"))
	n := []string{base}
	if c := strings.ToLower(m["StartupWMClass"]); c != "" && c != base {
		n = append(n, c)
	}
	if i := strings.LastIndex(base, "."); i >= 0 {
		n = append(n, base[i+1:])
	}
	names[id] = n
	return n
}

func actionNames(a Action) []string {
	var n []string
	if a.Proc != "" {
		n = append(n, strings.ToLower(a.Proc))
	}
	if a.Path != "" {
		b := strings.ToLower(filepath.Base(a.Path))
		return append(n, b, strings.TrimSuffix(b, filepath.Ext(b)))
	}
	id := a.AppID
	if id == "" {
		if app := findApp(a.Value); app != nil {
			id = app.ID
		}
	}
	if id != "" {
		n = append(n, appNames(id)...)
	}
	return n
}

func sysAppRunning(a Action) bool { return kwin.match(actionNames(a)) }
func sysAppFocus(a Action) bool   { return kwin.focus(actionNames(a)) }

// ---- installation et démarrage automatique ----

func unitFile() string {
	d, _ := os.UserConfigDir()
	return filepath.Join(d, "systemd", "user", "softdeck.service")
}

func hasSystemd() bool { return exec.Command("systemctl", "--user", "show-environment").Run() == nil }

func unit(exe string) string {
	q := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `%`, `%%`, `$`, `$$`).Replace(exe)
	return `[Unit]
Description=SoftDeck, touches sur tablette

[Service]
ExecStart="` + q + `" -quiet
Restart=on-failure
RestartSec=3
# Les applis lancées par une touche restent ouvertes si SoftDeck s'arrête.
KillMode=process

[Install]
WantedBy=default.target
`
}

func setUnit(exe string) error {
	p := unitFile()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(p, []byte(unit(exe)), 0o644); err != nil {
		return err
	}
	if err := runCmd("systemctl", "--user", "daemon-reload"); err != nil {
		return err
	}
	return runCmd("systemctl", "--user", "enable", "softdeck.service")
}

// sysInstall range SoftDeck dans le dossier personnel : rien n'est posé dans le système,
// ce qui convient aux Linux « immuables » comme Bazzite.
func sysInstall() (string, error) {
	h, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if os.Geteuid() == 0 {
		return "", errors.New("lance l'installation sans sudo")
	}
	src, err := os.Executable()
	if err != nil {
		return "", err
	}
	dst := filepath.Join(h, ".local", "bin", "softdeck")
	b, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	icon := filepath.Join(h, ".local", "share", "icons", "hicolor", "32x32", "apps", "softdeck.png")
	menu := filepath.Join(h, ".local", "share", "applications", "softdeck.desktop")
	for _, p := range []string{dst, icon, menu} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return "", err
		}
	}
	if src != dst {
		if err := os.WriteFile(dst+".new", b, 0o755); err != nil {
			return "", err
		}
		if err := os.Rename(dst+".new", dst); err != nil { // marche même si l'ancien tourne
			return "", err
		}
	}
	os.WriteFile(icon, trayIcon(), 0o644)
	if err := os.WriteFile(menu, []byte("[Desktop Entry]\nType=Application\nName=SoftDeck\nComment=Régler mes touches\nIcon=softdeck\nExec=\""+dst+"\"\nCategories=Utility;\n"), 0o644); err != nil {
		return "", err
	}
	if !hasSystemd() {
		return dst, sysAutostartFile(dst)
	}
	os.Remove(autostartFile())
	if err := setUnit(dst); err != nil {
		return "", err
	}
	return dst, runCmd("systemctl", "--user", "restart", "softdeck.service")
}
