package main

import (
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Faux objets WinRT : vérifie la mécanique (rangs, attente, textes, libération) sans vrai lecteur.
type fakeObj struct {
	vt   *[24]uintptr
	refs int
}

var fakes []*fakeObj // garde tout en mémoire

func fake(m map[int]any) *fakeObj {
	o := &fakeObj{vt: new([24]uintptr), refs: 1}
	bad := windows.NewCallback(func(this uintptr) uintptr { return 0x80004001 })
	for i := range o.vt {
		o.vt[i] = bad
	}
	o.vt[0] = windows.NewCallback(func(this uintptr, iid, out *uintptr) uintptr { o.refs++; *out = this; return 0 })
	o.vt[2] = windows.NewCallback(func(this uintptr) uintptr { o.refs--; return 0 })
	for i, f := range m {
		o.vt[i] = windows.NewCallback(f)
	}
	fakes = append(fakes, o)
	return o
}

func give(o *fakeObj) any {
	return func(this uintptr, out **fakeObj) uintptr { o.refs++; *out = o; return 0 }
}

func text(s string) any {
	return func(this uintptr, out *uintptr) uintptr {
		u, _ := syscall.UTF16FromString(s)
		windows.NewLazySystemDLL("combase.dll").NewProc("WindowsCreateString").Call(uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(out)))
		return 0
	}
}

func num(n int32) any { return func(this uintptr, out *int32) uintptr { *out = n; return 0 } }

func later(result any) *fakeObj {
	n := 0
	return fake(map[int]any{7: func(this uintptr, st *int32) uintptr {
		if n++; n > 3 {
			*st = 1
		}
		return 0
	}, 8: result})
}

func TestSMTC(t *testing.T) {
	props := fake(map[int]any{6: text("Été 🎵"), 9: text("Artiste"), 10: text("Album")})
	yes := func(this uintptr, b *byte) uintptr { *b = 1; return 0 }
	long := func(n int64) any { return func(this uintptr, out *int64) uintptr { *out = n; return 0 } }
	tl := fake(map[int]any{6: long(0), 7: long(2000000000), 10: long(300000000), 11: long(time.Now().Add(-5*time.Second).UnixNano()/100 + 116444736000000000)})
	info := fake(map[int]any{7: num(4)})
	next := later(yes)
	sess := fake(map[int]any{6: text("Spotify.exe"), 7: give(later(give(props))), 8: give(tl), 9: give(info), 16: give(next)})
	list := fake(map[int]any{7: num(1), 6: func(this, i uintptr, out **fakeObj) uintptr { sess.refs++; *out = sess; return 0 }})
	mediaManager = obj(unsafe.Pointer(fake(map[int]any{7: give(list)})))
	defer func() { mediaManager = nil }()
	l := sysPlayers()
	if len(l) != 1 || l[0].Media != (Media{"Été 🎵", "Artiste", true, "spotify.exe"}) || l[0].Cover != "Été 🎵|Artiste|Album" {
		t.Fatalf("%+v", l)
	}
	if l[0].Len != 200*time.Second || l[0].Pos < 35*time.Second || l[0].Pos > 37*time.Second {
		t.Error(l[0].Pos, l[0].Len)
	}
	if err := sysPlayerDo("Spotify.exe", "next"); err != nil {
		t.Error(err)
	}
	if sysPlayerDo("Spotify.exe", "prev") == nil {
		t.Error("refus non signalé")
	}
	if sysPlayerArt("Spotify.exe") != nil {
		t.Error("pochette inventée")
	}
	for i, o := range fakes {
		if o.refs != 1 {
			t.Error("objet", i, "références :", o.refs)
		}
	}
	data, at := []byte("pochette"), 0
	st := fake(map[int]any{3: func(this uintptr, p *byte, n uintptr, got *uint32) uintptr {
		k := copy(unsafe.Slice(p, min(int(n), 5)), data[at:])
		at += k
		*got = uint32(k)
		return 0
	}})
	if s := string(readStream(obj(unsafe.Pointer(st)))); s != "pochette" {
		t.Error(s)
	}
}
