package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

func hideWindow(*exec.Cmd)      {}
func sysInit(dir string)        { go openKeyboard(); go kwin.loop(dir) }
func sysAlert(string)           {}
func expandEnv(s string) string { return os.ExpandEnv(s) }

func has(n string) bool { _, err := exec.LookPath(n); return err == nil }

func runCmd(n string, a ...string) error {
	if !has(n) {
		return fmt.Errorf("il manque le paquet « %s » sur ce Linux", n)
	}
	if o, err := exec.Command(n, a...).CombinedOutput(); err != nil {
		return fmt.Errorf("%s : %s", n, strings.TrimSpace(string(o)+" "+err.Error()))
	}
	return nil
}

func output(n string, a ...string) string {
	c := exec.Command(n, a...)
	c.Env = append(os.Environ(), "LC_ALL=C")
	b, _ := c.Output()
	return string(b)
}

// ---- son (PulseAudio / PipeWire) ----

var pct = regexp.MustCompile(`(\d+)%`)

// wpctl (PipeWire) dépanne si pactl est absent.
func wpAudio() AudioState {
	a := AudioState{Vol: -1}
	read := func(t string) (int, bool, bool) {
		f := strings.Fields(output("wpctl", "get-volume", t)) // « Volume: 0.46 [MUTED] »
		if len(f) < 2 {
			return -1, false, false
		}
		v, err := strconv.ParseFloat(f[1], 64)
		return int(v*100 + .5), len(f) > 2, err == nil
	}
	if v, m, ok := read("@DEFAULT_AUDIO_SINK@"); ok {
		a.Vol, a.Muted = v, m
	}
	_, a.MicMuted, a.HasMic = read("@DEFAULT_AUDIO_SOURCE@")
	return a
}

func audioCmd(pa []string, wp []string) error {
	if !has("pactl") && has("wpctl") {
		return runCmd("wpctl", wp...)
	}
	return runCmd("pactl", pa...)
}

func sysAudio() AudioState {
	if !has("pactl") {
		return wpAudio()
	}
	a := AudioState{Vol: -1}
	if m := pct.FindStringSubmatch(output("pactl", "get-sink-volume", "@DEFAULT_SINK@")); m != nil {
		a.Vol, _ = strconv.Atoi(m[1])
		a.Muted = strings.Contains(output("pactl", "get-sink-mute", "@DEFAULT_SINK@"), "yes")
	}
	src := strings.TrimSpace(output("pactl", "get-default-source"))
	if src != "" && !strings.HasSuffix(src, ".monitor") {
		a.HasMic = true
		a.MicMuted = strings.Contains(output("pactl", "get-source-mute", "@DEFAULT_SOURCE@"), "yes")
	}
	return a
}

func sysVolume(d int) error {
	a := sysAudio()
	if a.Vol < 0 {
		return errors.New("aucun périphérique audio")
	}
	if d > 0 && a.Muted {
		audioCmd([]string{"set-sink-mute", "@DEFAULT_SINK@", "0"}, []string{"set-mute", "@DEFAULT_AUDIO_SINK@", "0"})
	}
	return sysVolumeSet(max(0, min(100, a.Vol+d)))
}

func sysMute() error {
	return audioCmd([]string{"set-sink-mute", "@DEFAULT_SINK@", "toggle"}, []string{"set-mute", "@DEFAULT_AUDIO_SINK@", "toggle"})
}

func sysMic() error {
	if !sysAudio().HasMic {
		return errors.New("aucun micro branché")
	}
	return audioCmd([]string{"set-source-mute", "@DEFAULT_SOURCE@", "toggle"}, []string{"set-mute", "@DEFAULT_AUDIO_SOURCE@", "toggle"})
}

// ---- clavier ----

var xsym = map[string]string{"win": "super", "enter": "Return", "esc": "Escape", "tab": "Tab", "backspace": "BackSpace", "delete": "Delete",
	"insert": "Insert", "home": "Home", "end": "End", "pageup": "Prior", "pagedown": "Next", "left": "Left", "right": "Right", "up": "Up",
	"down": "Down", "print": "Print", "altgr": "ISO_Level3_Shift", "+": "plus", "-": "minus", ",": "comma", ".": "period", "/": "slash"}

func wayland() bool { return os.Getenv("XDG_SESSION_TYPE") == "wayland" || os.Getenv("DISPLAY") == "" }

func sysKeys(s string) error {
	ks, err := parseCombo(s)
	if err != nil {
		return err
	}
	lay := layout()
	var codes []int
	for _, k := range ks {
		c, err := evdev(k, lay)
		if err != nil {
			return err
		}
		codes = append(codes, c)
	}
	err = uinputKeys(codes)
	if err == nil {
		return nil
	}
	if !wayland() && has("xdotool") {
		for i, k := range ks {
			if x, ok := xsym[k]; ok {
				ks[i] = x
			} else if len(k) > 1 && k[0] == 'f' && k[1] >= '1' && k[1] <= '9' {
				ks[i] = strings.ToUpper(k)
			}
		}
		return runCmd("xdotool", "key", "--clearmodifiers", strings.Join(ks, "+"))
	}
	return fmt.Errorf("Linux n'autorise pas le clavier virtuel (/dev/uinput) : %w", err)
}

func sysType(s string) error {
	if !wayland() && has("xdotool") {
		return runCmd("xdotool", "type", "--clearmodifiers", "--", s)
	}
	return pasteText(s)
}

// ---- applis ----

func sysRunning() map[string]bool {
	m := map[string]bool{}
	d, _ := filepath.Glob("/proc/[0-9]*/comm")
	for _, f := range d {
		if b, err := os.ReadFile(f); err == nil {
			m[strings.ToLower(strings.TrimSpace(string(b)))] = true
		}
	}
	return m
}

func openWindows() []Window { return []Window{} } // l'éditeur propose les applis installées

func sysFocus(proc string) bool {
	if wayland() || !has("xdotool") {
		return false
	}
	ids := strings.Fields(output("xdotool", "search", "--onlyvisible", "--class", regexp.QuoteMeta(proc)))
	return len(ids) > 0 && runCmd("xdotool", "windowactivate", ids[len(ids)-1]) == nil
}

func sysStart(p, args, cwd string) error {
	sh := `exec "$0" ` + args
	if strings.EqualFold(filepath.Ext(p), ".exe") {
		switch { // umu-launcher (Proton) est fourni avec Bazzite
		case has("umu-run"):
			sh = `exec umu-run "$0" ` + args
		case has("wine"):
			sh = `exec wine "$0" ` + args
		default:
			return errors.New("il manque umu-launcher ou Wine pour lancer ce programme Windows")
		}
	}
	c := exec.Command("sh", "-c", sh, p)
	c.Dir = os.ExpandEnv(cwd)
	return startDetached(c)
}

func sysCommand(s string) error { return startDetached(exec.Command("sh", "-c", s)) }

func desktopDirs() []string {
	h, _ := os.UserHomeDir()
	return []string{h + "/.local/share/applications", h + "/.local/share/flatpak/exports/share/applications", "/usr/local/share/applications",
		"/usr/share/applications", "/var/lib/flatpak/exports/share/applications", "/var/lib/snapd/desktop/applications"}
}

func readDesktop(p string) map[string]string {
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	m := map[string]string{}
	in := false
	for sc := bufio.NewScanner(f); sc.Scan(); {
		l := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(l, "[") {
			in = l == "[Desktop Entry]"
		} else if k, v, ok := strings.Cut(l, "="); ok && in {
			m[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return m
}

func sysApps() []App {
	var out []App
	seen := map[string]bool{}
	for _, d := range desktopDirs() {
		l, _ := filepath.Glob(d + "/*.desktop")
		for _, p := range l {
			m := readDesktop(p)
			id := filepath.Base(p)
			if m["Name"] == "" || m["NoDisplay"] == "true" || m["Hidden"] == "true" || m["Type"] != "Application" || seen[id] {
				continue
			}
			seen[id] = true
			n := m["Name[fr]"]
			if n == "" {
				n = m["Name"]
			}
			out = append(out, App{n, p})
		}
	}
	return out
}

func sysStartApp(id string) error {
	if has("gio") {
		return startDetached(exec.Command("gio", "launch", id))
	}
	return startDetached(exec.Command("gtk-launch", strings.TrimSuffix(filepath.Base(id), ".desktop")))
}

func sysIcon(ref string, app bool) []byte {
	if !app {
		return nil
	}
	n := readDesktop(ref)["Icon"]
	if n == "" {
		return nil
	}
	if filepath.IsAbs(n) {
		b, _ := os.ReadFile(n)
		return b
	}
	h, _ := os.UserHomeDir()
	for _, r := range []string{h + "/.local/share/icons/hicolor", "/usr/share/icons/hicolor", "/var/lib/flatpak/exports/share/icons/hicolor"} {
		for _, s := range []string{"256x256", "192x192", "128x128", "scalable", "96x96", "64x64", "48x48"} {
			for _, e := range []string{".png", ".svg"} {
				if b, err := os.ReadFile(filepath.Join(r, s, "apps", n+e)); err == nil {
					return b
				}
			}
		}
	}
	b, _ := os.ReadFile("/usr/share/pixmaps/" + n + ".png")
	if b == nil {
		if l, _ := filepath.Glob("/usr/share/icons/breeze/apps/48/" + n + ".svg"); len(l) > 0 {
			b, _ = os.ReadFile(l[0])
		}
	}
	return b
}

func sysLock() error  { return runCmd("loginctl", "lock-session") }
func sysSleep() error { return runCmd("systemctl", "suspend") }

func sysNetwork(on bool, names []string) ([]string, error) {
	v := "off"
	if on {
		v = "on"
	}
	return nil, runCmd("nmcli", "networking", v)
}

func autostartFile() string {
	d, _ := os.UserConfigDir()
	return filepath.Join(d, "autostart", "softdeck.desktop")
}

func sysAutostart(on bool) error {
	if hasSystemd() {
		os.Remove(autostartFile())
		if !on {
			return runCmd("systemctl", "--user", "disable", "softdeck.service")
		}
		e, err := os.Executable()
		if err != nil {
			return err
		}
		return setUnit(e)
	}
	if !on {
		if err := os.Remove(autostartFile()); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	e, err := os.Executable()
	if err != nil {
		return err
	}
	return sysAutostartFile(e)
}

func sysAutostartFile(e string) error {
	p := autostartFile()
	os.MkdirAll(filepath.Dir(p), 0o755)
	return os.WriteFile(p, []byte("[Desktop Entry]\nType=Application\nName=SoftDeck\nExec=\""+e+"\" -quiet\n"), 0o644)
}

func sysAutostarted() bool {
	if _, err := os.Stat(autostartFile()); err == nil {
		return true
	}
	_, err := os.Lstat(filepath.Join(filepath.Dir(unitFile()), "default.target.wants", "softdeck.service"))
	return err == nil
}

// sysIdle : Wayland ne le dit pas aux applis ordinaires, donc pas d'extinction automatique ici.
func sysIdle() int { return -1 }

var lastIdle, lastTotal uint64

func sysLoad() (cpu, ram int) {
	b, _ := os.ReadFile("/proc/stat")
	l, _, _ := strings.Cut(string(b), "\n")
	var total, idle uint64
	for i, f := range strings.Fields(l) {
		if i == 0 || i > 8 {
			continue
		}
		n, _ := strconv.ParseUint(f, 10, 64)
		total += n
		if i == 4 || i == 5 {
			idle += n
		}
	}
	if lastTotal != 0 && total > lastTotal && idle >= lastIdle {
		cpu = int(100 - min(100, (idle-lastIdle)*100/(total-lastTotal)))
	}
	lastIdle, lastTotal = idle, total
	b, _ = os.ReadFile("/proc/meminfo")
	v := map[string]uint64{}
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Fields(l); len(f) > 1 {
			v[f[0]], _ = strconv.ParseUint(f[1], 10, 64)
		}
	}
	if t := v["MemTotal:"]; t > 0 {
		ram = int(100 - v["MemAvailable:"]*100/t)
	}
	return
}
