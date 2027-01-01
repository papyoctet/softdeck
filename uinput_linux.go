package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/godbus/dbus/v5"
)

// Clavier virtuel du noyau : marche sous Wayland, X11 et en mode jeu, sans rien installer.
// Les règles « steam-devices », présentes sur Bazzite et SteamOS, y donnent accès.

var kbd struct {
	sync.Mutex
	f   *os.File
	err error
}

func ioctl(f *os.File, req, arg uintptr) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), req, arg); e != 0 {
		return e
	}
	return nil
}

func openKeyboard() {
	kbd.Lock()
	defer kbd.Unlock()
	if kbd.f != nil {
		return
	}
	fd, err := syscall.Open("/dev/uinput", syscall.O_WRONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		kbd.err = err
		return
	}
	f := os.NewFile(uintptr(fd), "uinput")
	const setEv, setKey, devSetup, devCreate = 0x40045564, 0x40045565, 0x405c5503, 0x5501
	err = ioctl(f, setEv, 1)
	for k := uintptr(1); err == nil && k < 248; k++ {
		err = ioctl(f, setKey, k)
	}
	if err == nil {
		err = ioctlSetup(f, devSetup)
	}
	if err == nil {
		err = ioctl(f, devCreate, 0)
	}
	if err != nil {
		f.Close()
		kbd.err = err
		return
	}
	kbd.f, kbd.err = f, nil
	time.Sleep(300 * time.Millisecond) // le bureau découvre le clavier
}

func keyEvent(code uint16, down int32) []byte {
	var b bytes.Buffer
	ev := func(t, c uint16, v int32) {
		b.Write(make([]byte, 16)) // horodatage, rempli par le noyau
		binary.Write(&b, binary.NativeEndian, t)
		binary.Write(&b, binary.NativeEndian, c)
		binary.Write(&b, binary.NativeEndian, v)
	}
	ev(1, code, down)
	ev(0, 0, 0)
	return b.Bytes()
}

func uinputKeys(codes []int) error {
	openKeyboard()
	kbd.Lock()
	defer kbd.Unlock()
	if kbd.f == nil {
		return kbd.err
	}
	put := func(c int, d int32) error {
		_, err := kbd.f.Write(keyEvent(uint16(c), d))
		time.Sleep(4 * time.Millisecond)
		return err
	}
	var err error
	for _, c := range codes {
		err = errors.Join(err, put(c, 1))
	}
	for i := len(codes) - 1; i >= 0; i-- { // toujours relâcher, même après une erreur
		err = errors.Join(err, put(codes[i], 0))
	}
	return err
}

// ---- disposition : le noyau raisonne en positions, pas en lettres ----

func layout() string {
	if desktop() == "kde" {
		if l := kdeLayout(); l != "" {
			return l
		}
	}
	if desktop() == "gnome" {
		// [('xkb', 'fr+oss'), ('xkb', 'us')]
		if _, r, ok := strings.Cut(output("gsettings", "get", "org.gnome.desktop.input-sources", "sources"), "('xkb', '"); ok {
			l, _, _ := strings.Cut(r, "'")
			l, _, _ = strings.Cut(l, "+")
			return l
		}
	}
	for _, l := range strings.Split(output("localectl", "status"), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), ": "); ok && (k == "X11 Layout" || k == "VC Keymap") && !strings.HasPrefix(v, "(") {
			v, _, _ = strings.Cut(v, ",")
			v, _, _ = strings.Cut(v, "-")
			return strings.TrimSpace(v)
		}
	}
	if strings.HasPrefix(os.Getenv("LANG"), "fr_FR") {
		return "fr"
	}
	return "us"
}

func kdeLayout() string {
	d, _ := os.UserConfigDir()
	b, _ := os.ReadFile(filepath.Join(d, "kxkbrc"))
	l := kxkb(string(b))
	if len(l) < 2 {
		return strings.Join(l, "")
	}
	// Plusieurs dispositions : on demande à KDE celle qui est active.
	if c, err := dbus.SessionBus(); err == nil {
		var i uint32
		if c.Object("org.kde.keyboard", "/Layouts").Call("org.kde.KeyboardLayouts.getLayout", 0).Store(&i) == nil && int(i) < len(l) {
			return l[i]
		}
	}
	return l[0]
}

func kxkb(s string) []string {
	in, use, list := false, true, ""
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") {
			in = l == "[Layout]"
		} else if in {
			if v, ok := strings.CutPrefix(l, "LayoutList="); ok {
				list = v
			}
			use = use && l != "Use=false"
		}
	}
	if !use || list == "" {
		return nil
	}
	return strings.Split(list, ",")
}

var evcode = map[string]int{"ctrl": 29, "shift": 42, "alt": 56, "win": 125, "altgr": 100, "enter": 28, "esc": 1, "tab": 15, "space": 57,
	"backspace": 14, "delete": 111, "insert": 110, "home": 102, "end": 107, "pageup": 104, "pagedown": 109, "left": 105, "right": 106,
	"up": 103, "down": 108, "print": 99, "pause": 119, "capslock": 58, "menu": 127,
	"f1": 59, "f2": 60, "f3": 61, "f4": 62, "f5": 63, "f6": 64, "f7": 65, "f8": 66, "f9": 67, "f10": 68, "f11": 87, "f12": 88}

func evdev(k, lay string) (int, error) {
	if c, ok := evcode[k]; ok {
		return c, nil
	}
	if len(k) != 1 {
		return 0, fmt.Errorf("touche inconnue : %s", k)
	}
	// Rangées physiques, à partir de la première touche de chaque rangée.
	rows := map[int]string{2: "1234567890-=", 16: "qwertyuiop[]", 30: "asdfghjkl;'", 44: "zxcvbnm,./"}
	switch lay {
	case "fr", "be":
		rows = map[int]string{2: "1234567890", 16: "azertyuiop^$", 30: "qsdfghjklm", 44: "wxcvbn,;:!"}
	case "de", "at", "ch":
		rows = map[int]string{2: "1234567890", 16: "qwertzuiop", 30: "asdfghjkl", 44: "yxcvbnm,.-"}
	}
	for base, r := range rows {
		if i := strings.Index(r, k); i >= 0 {
			return base + i, nil
		}
	}
	return 0, fmt.Errorf("touche absente de ton clavier « %s » : %s", lay, k)
}

func pasteText(s string) error {
	paste := func() error { return sysKeys("ctrl+v") }
	if desktop() == "kde" {
		if c, err := dbus.SessionBus(); err == nil {
			o := c.Object("org.kde.klipper", "/klipper")
			var old string
			had := o.Call("org.kde.klipper.klipper.getClipboardContents", 0).Store(&old) == nil
			if o.Call("org.kde.klipper.klipper.setClipboardContents", 0, s).Err == nil {
				time.Sleep(80 * time.Millisecond)
				err := paste()
				if had && old != "" { // on rend son presse-papiers à l'utilisateur
					time.AfterFunc(700*time.Millisecond, func() { o.Call("org.kde.klipper.klipper.setClipboardContents", 0, old) })
				}
				return err
			}
		}
	}
	if err := runStdin(s, "wl-copy"); err != nil {
		return err
	}
	time.Sleep(80 * time.Millisecond)
	return paste()
}
