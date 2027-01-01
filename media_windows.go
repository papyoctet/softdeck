package main

import (
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
	"golang.org/x/sys/windows"
)

// ---- lecteurs de musique (contrôles multimédias de Windows 10 et 11) ----
//
// Appels WinRT directs. Les numéros sont les rangs dans la table de chaque interface de
// Windows.Media.Control ; 0 à 5 sont ceux d'IInspectable.

type obj = unsafe.Pointer

var (
	iidManager   = ole.NewGUID("{2050C4EE-11A0-57DE-AED7-C97C70338245}")
	iidAsync     = ole.NewGUID("{00000036-0000-0000-C000-000000000046}")
	iidStream    = ole.NewGUID("{0000000C-0000-0000-C000-000000000046}")
	pStreamOver  = windows.NewLazySystemDLL("shcore.dll").NewProc("CreateStreamOverRandomAccessStream")
	pFreeString  = windows.NewLazySystemDLL("combase.dll").NewProc("WindowsDeleteString")
	mediaJobs    = make(chan func())
	mediaManager obj
)

func init() {
	go func() {
		runtime.LockOSThread()
		ole.RoInitialize(1) // multithread : les réponses arrivent sans boucle de messages
		for f := range mediaJobs {
			f()
		}
	}()
}

func onMedia(f func()) {
	d := make(chan struct{})
	mediaJobs <- func() {
		defer close(d)
		defer func() { recover() }()
		f()
	}
	<-d
}

// Les adresses passées en uintptr doivent rester en place pendant l'appel.
//
//go:uintptrescapes
func vcall(o obj, n int, a ...uintptr) bool {
	vt := *(*unsafe.Pointer)(o)
	fn := *(*uintptr)(unsafe.Add(vt, uintptr(n)*unsafe.Sizeof(uintptr(0))))
	hr, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(o)}, a...)...)
	return int32(hr) >= 0
}

func drop(o obj) {
	if o != nil {
		vcall(o, 2)
	}
}

func getObj(o obj, n int) obj {
	var r obj
	if o == nil || !vcall(o, n, uintptr(unsafe.Pointer(&r))) {
		return nil
	}
	return r
}

func getStr(o obj, n int) string {
	var h ole.HString
	if o == nil || !vcall(o, n, uintptr(unsafe.Pointer(&h))) || h == 0 {
		return ""
	}
	defer pFreeString.Call(uintptr(h))
	return h.String()
}

// await attend la fin d'une opération asynchrone et libère celle-ci.
func await(op obj, res unsafe.Pointer) bool {
	if op == nil {
		return false
	}
	defer drop(op)
	var info obj
	if !vcall(op, 0, uintptr(unsafe.Pointer(iidAsync)), uintptr(unsafe.Pointer(&info))) || info == nil {
		return false
	}
	defer drop(info)
	for end := time.Now().Add(1500 * time.Millisecond); ; time.Sleep(2 * time.Millisecond) {
		var st int32
		if !vcall(info, 7, uintptr(unsafe.Pointer(&st))) || st > 1 { // annulée ou en erreur
			return false
		}
		if st == 1 {
			return vcall(op, 8, uintptr(res))
		}
		if time.Now().After(end) {
			vcall(info, 9)
			return false
		}
	}
}

func manager() obj {
	if mediaManager == nil {
		f, err := ole.RoGetActivationFactory("Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager", iidManager)
		if err != nil || f == nil {
			return nil
		}
		defer f.Release()
		var m obj
		if await(getObj(obj(f), 6), unsafe.Pointer(&m)) {
			mediaManager = m
		}
	}
	return mediaManager
}

// eachSession passe chaque lecteur à f, qui renvoie false pour s'arrêter.
func eachSession(m obj, f func(s obj, id string) bool) {
	l := getObj(m, 7)
	if l == nil {
		mediaManager = nil // à redemander au prochain tour
		return
	}
	defer drop(l)
	var n uint32
	vcall(l, 7, uintptr(unsafe.Pointer(&n)))
	for i := uint32(0); i < n; i++ {
		var s obj
		if !vcall(l, 6, uintptr(i), uintptr(unsafe.Pointer(&s))) || s == nil {
			continue
		}
		more := f(s, getStr(s, 6))
		drop(s)
		if !more {
			return
		}
	}
}

func readSession(s obj, id string) Player {
	p := Player{ID: id, App: strings.ToLower(id)}
	if i := getObj(s, 9); i != nil {
		var st int32
		vcall(i, 7, uintptr(unsafe.Pointer(&st)))
		p.Media.Playing = st == 4
		drop(i)
	}
	if t := getObj(s, 8); t != nil {
		var start, end, pos, upd int64 // unités de 100 ns ; upd compte depuis 1601
		vcall(t, 6, uintptr(unsafe.Pointer(&start)))
		vcall(t, 7, uintptr(unsafe.Pointer(&end)))
		vcall(t, 10, uintptr(unsafe.Pointer(&pos)))
		vcall(t, 11, uintptr(unsafe.Pointer(&upd)))
		drop(t)
		p.Len, p.Pos = time.Duration(end-start)*100, time.Duration(pos-start)*100
		// Windows ne rafraîchit la position que de temps en temps : on ajoute le temps passé depuis.
		if age := time.Since(time.Unix(0, (upd-116444736000000000)*100)); p.Media.Playing && upd > 116444736000000000 && age > 0 && age < 12*time.Hour {
			p.Pos += age
		}
	}
	var m obj
	if await(getObj(s, 7), unsafe.Pointer(&m)) && m != nil {
		p.Media.Title, p.Media.Artist = getStr(m, 6), getStr(m, 9)
		p.Cover = p.Media.Title + "|" + p.Media.Artist + "|" + getStr(m, 10)
		drop(m)
	}
	p.Media.App = p.App
	return p
}

func readArt(s obj) []byte {
	var m, st, is obj
	if !await(getObj(s, 7), unsafe.Pointer(&m)) || m == nil {
		return nil
	}
	defer drop(m)
	ref := getObj(m, 15)
	if ref == nil {
		return nil
	}
	defer drop(ref)
	if !await(getObj(ref, 6), unsafe.Pointer(&st)) || st == nil {
		return nil
	}
	defer drop(st)
	if hr, _, _ := pStreamOver.Call(uintptr(st), uintptr(unsafe.Pointer(iidStream)), uintptr(unsafe.Pointer(&is))); int32(hr) < 0 || is == nil {
		return nil
	}
	defer drop(is)
	return readStream(is)
}

func readStream(is obj) []byte {
	var out []byte
	buf := make([]byte, 64<<10)
	for len(out) <= maxCover {
		var n uint32
		if !vcall(is, 3, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&n))) || n == 0 {
			return out
		}
		out = append(out, buf[:n]...)
	}
	return nil
}

const byTitle = "titre" // Windows trop ancien : on lit le titre de la fenêtre de Spotify

func sysPlayers() []Player {
	var out []Player
	ok := false
	onMedia(func() {
		m := manager()
		if ok = m != nil; ok {
			eachSession(m, func(s obj, id string) bool { out = append(out, readSession(s, id)); return true })
		}
	})
	if ok {
		return out
	}
	for _, w := range windowsList() {
		if strings.EqualFold(filepath.Base(w.path), "Spotify.exe") {
			// « Artiste - Titre » pendant la lecture, « Spotify… » en pause.
			p := Player{ID: byTitle, App: "spotify", Media: Media{App: "spotify"}}
			if a, t, ok := strings.Cut(w.title, " - "); ok {
				p.Media.Title, p.Media.Artist, p.Media.Playing = t, a, true
			}
			return []Player{p}
		}
	}
	return nil
}

func sysPlayerDo(id, cmd string) error {
	if id == byTitle {
		return sysMedia(cmd)
	}
	n := map[string]int{"play": 20, "next": 16, "prev": 17}[cmd]
	if n == 0 {
		return errors.New("commande média inconnue")
	}
	err := errors.New("ce lecteur vient de se fermer")
	onMedia(func() {
		eachSession(manager(), func(s obj, sid string) bool {
			if sid != id {
				return true
			}
			var done byte
			if await(getObj(s, n), unsafe.Pointer(&done)) && done != 0 {
				err = nil
			} else {
				err = errors.New("le lecteur a refusé la commande")
			}
			return false
		})
	})
	return err
}

func sysPlayerArt(id string) (b []byte) {
	if id == byTitle {
		return nil
	}
	onMedia(func() {
		eachSession(manager(), func(s obj, sid string) bool {
			if sid == id {
				b = readArt(s)
			}
			return sid != id
		})
	})
	return b
}
