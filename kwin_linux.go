package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

// Sous KDE Wayland, seule KWin connaît les fenêtres. Un petit script lui demande de nous
// prévenir quand elles changent, et un autre ramène une fenêtre devant.

type kwinWin struct {
	Class   string `json:"c"`
	Desktop string `json:"d"`
	Title   string `json:"t"`
}

type kwinLink struct {
	mu   sync.Mutex
	wins []kwinWin
	ok   bool
	dir  string
	bus  *dbus.Conn
}

var kwin kwinLink

const kwinWatch = `var all=function(){return workspace.windowList?workspace.windowList():workspace.clientList()};
var tell=function(){var o=[];all().forEach(function(w){if(w.normalWindow&&!w.skipTaskbar)o.push({c:String(w.resourceClass||""),d:String(w.desktopFileName||""),t:String(w.caption||"")})});
callDBus("%s","/softdeck","fr.softdeck","Windows",JSON.stringify(o))};
(workspace.windowAdded||workspace.clientAdded).connect(tell);
(workspace.windowRemoved||workspace.clientRemoved).connect(tell);
tell();
`

const kwinFocus = `var want=%s,l=workspace.windowList?workspace.windowList():workspace.clientList(),hit=null;
l.forEach(function(w){if(w.normalWindow&&!w.skipTaskbar&&(want.indexOf(String(w.resourceClass||"").toLowerCase())>=0||want.indexOf(String(w.desktopFileName||"").toLowerCase())>=0))hit=w});
if(hit){hit.minimized=false;if(workspace.windowList)workspace.activeWindow=hit;else workspace.activeClient=hit}
`

// Windows est appelée par KWin.
func (k *kwinLink) Windows(s string) *dbus.Error {
	var l []kwinWin
	if json.Unmarshal([]byte(s), &l) == nil {
		k.mu.Lock()
		k.wins, k.ok = l, true
		k.mu.Unlock()
	}
	return nil
}

func (k *kwinLink) run(name, js string, keep bool) error {
	p := filepath.Join(k.dir, name+".js")
	if err := os.WriteFile(p, []byte(js), 0o600); err != nil {
		return err
	}
	o := k.bus.Object("org.kde.KWin", "/Scripting")
	o.Call("org.kde.kwin.Scripting.unloadScript", 0, name)
	var id int32
	if err := o.Call("org.kde.kwin.Scripting.loadScript", 0, p, name).Store(&id); err != nil {
		return err
	}
	if id < 0 {
		return fmt.Errorf("KWin refuse le script %s", name)
	}
	var err error
	for _, path := range []string{"/Scripting/Script%d", "/%d"} { // Plasma 6, puis 5
		if err = k.bus.Object("org.kde.KWin", dbus.ObjectPath(fmt.Sprintf(path, id))).Call("org.kde.kwin.Script.run", 0).Err; err == nil {
			break
		}
	}
	if !keep {
		time.AfterFunc(2*time.Second, func() { o.Call("org.kde.kwin.Scripting.unloadScript", 0, name) })
	}
	return err
}

func (k *kwinLink) loop(dir string) {
	k.dir = dir
	last := ""
	for ; ; time.Sleep(5 * time.Second) {
		loadSessionEnv() // passage bureau ↔ mode jeu
		c, err := dbus.SessionBus()
		if err != nil {
			continue
		}
		if k.bus != c {
			k.mu.Lock()
			k.bus = c
			k.mu.Unlock()
			c.Export(k, "/softdeck", "fr.softdeck")
			last = ""
		}
		var owner string
		if c.BusObject().Call("org.freedesktop.DBus.GetNameOwner", 0, "org.kde.KWin").Store(&owner) != nil {
			k.mu.Lock()
			k.ok, k.wins, last = false, nil, ""
			k.mu.Unlock()
			continue
		}
		if owner != last { // KWin vient de démarrer
			if err := k.run("softdeck-fenetres", fmt.Sprintf(kwinWatch, c.Names()[0]), true); err != nil {
				log.Print("KWin : ", err)
				continue
			}
			last = owner
		}
	}
}

func (k *kwinLink) match(want []string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	for _, w := range k.wins {
		for _, n := range want {
			if n == strings.ToLower(w.Class) || n == strings.ToLower(w.Desktop) {
				return true
			}
		}
	}
	return false
}

func (k *kwinLink) focus(want []string) bool {
	if len(want) == 0 || !k.match(want) {
		return false
	}
	b, _ := json.Marshal(want)
	if err := k.run("softdeck-devant", fmt.Sprintf(kwinFocus, b), false); err != nil {
		log.Print("KWin : ", err)
		return false
	}
	return true
}
