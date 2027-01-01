package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/moutend/go-wca/pkg/wca"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	powrprof = windows.NewLazySystemDLL("powrprof.dll")

	pSendInput       = user32.NewProc("SendInput")
	pMapVK           = user32.NewProc("MapVirtualKeyW")
	pVkKeyScan       = user32.NewProc("VkKeyScanW")
	pEnumWindows     = user32.NewProc("EnumWindows")
	pIsVisible       = user32.NewProc("IsWindowVisible")
	pIsIconic        = user32.NewProc("IsIconic")
	pShowWindow      = user32.NewProc("ShowWindow")
	pSetForeground   = user32.NewProc("SetForegroundWindow")
	pGetForeground   = user32.NewProc("GetForegroundWindow")
	pGetText         = user32.NewProc("GetWindowTextW")
	pGetWindow       = user32.NewProc("GetWindow")
	pGetExStyle      = user32.NewProc("GetWindowLongPtrW")
	pLock            = user32.NewProc("LockWorkStation")
	pGetDC           = user32.NewProc("GetDC")
	pReleaseDC       = user32.NewProc("ReleaseDC")
	pGetDIBits       = gdi32.NewProc("GetDIBits")
	pDeleteObject    = gdi32.NewProc("DeleteObject")
	pSystemTimes     = kernel32.NewProc("GetSystemTimes")
	pMemStatus       = kernel32.NewProc("GlobalMemoryStatusEx")
	pSuspend         = powrprof.NewProc("SetSuspendState")
	pCreateShellItem = shell32.NewProc("SHCreateItemFromParsingName")
)

func hideWindow(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

func sysAlert(m string) {
	t, _ := windows.UTF16PtrFromString(m)
	c, _ := windows.UTF16PtrFromString("SoftDeck")
	windows.MessageBox(0, t, c, windows.MB_ICONWARNING)
}

func expandEnv(s string) string {
	if o, err := registry.ExpandString(s); err == nil {
		return o
	}
	return s
}

// ---- fil COM dédié (son et logos) ----

var comJobs = make(chan func())

func loadSessionEnv()             {}
func desktop() string             { return "windows" }
func sysAppRunning(Action) bool   { return false }
func sysAppFocus(Action) bool     { return false }
func sysInstall() (string, error) { return "", errors.New("réservé à Linux") }

func sysInit(string) {
	go func() {
		runtime.LockOSThread()
		ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED)
		for f := range comJobs {
			f()
		}
	}()
}

func onCOM(f func()) {
	d := make(chan struct{})
	comJobs <- func() {
		defer close(d)
		defer func() { recover() }()
		f()
	}
	<-d
}

// withEndpoint ouvre le périphérique par défaut (ERender : sortie, ECapture : micro).
// Il est relu à chaque fois : on suit donc un casque branché en cours de route.
func withEndpoint(flow uint32, f func(*wca.IAudioEndpointVolume) error) (err error) {
	err = errors.New("aucun périphérique audio")
	onCOM(func() {
		var en *wca.IMMDeviceEnumerator
		if e := wca.CoCreateInstance(wca.CLSID_MMDeviceEnumerator, 0, wca.CLSCTX_ALL, wca.IID_IMMDeviceEnumerator, &en); e != nil {
			err = e
			return
		}
		defer en.Release()
		var d *wca.IMMDevice
		if e := en.GetDefaultAudioEndpoint(flow, wca.EConsole, &d); e != nil {
			return
		}
		defer d.Release()
		var v *wca.IAudioEndpointVolume
		if e := d.Activate(wca.IID_IAudioEndpointVolume, wca.CLSCTX_ALL, nil, &v); e != nil {
			err = e
			return
		}
		defer v.Release()
		err = f(v)
	})
	return
}

func getMute(v *wca.IAudioEndpointVolume) bool {
	var b int32 // BOOL fait 4 octets
	syscall.SyscallN(v.VTable().GetMute, uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(&b)))
	return b != 0
}

func setMute(v *wca.IAudioEndpointVolume, on bool) error {
	var b uintptr
	if on {
		b = 1
	}
	if hr, _, _ := syscall.SyscallN(v.VTable().SetMute, uintptr(unsafe.Pointer(v)), b, 0); int32(hr) < 0 {
		return ole.NewError(hr)
	}
	return nil
}

func sysAudio() AudioState {
	a := AudioState{Vol: -1}
	withEndpoint(wca.ERender, func(v *wca.IAudioEndpointVolume) error {
		var l float32
		if err := v.GetMasterVolumeLevelScalar(&l); err != nil {
			return err
		}
		a.Vol, a.Muted = int(math.Round(float64(l)*100)), getMute(v)
		return nil
	})
	withEndpoint(wca.ECapture, func(v *wca.IAudioEndpointVolume) error {
		a.HasMic, a.MicMuted = true, getMute(v)
		return nil
	})
	return a
}

func sysVolume(d int) error {
	err := withEndpoint(wca.ERender, func(v *wca.IAudioEndpointVolume) error {
		var l float32
		if err := v.GetMasterVolumeLevelScalar(&l); err != nil {
			return err
		}
		n := math.Round(float64(l)*100) + float64(d)
		if d > 0 && getMute(v) {
			setMute(v, false)
		}
		return v.SetMasterVolumeLevelScalar(float32(max(0, min(100, n))/100), nil)
	})
	if err == nil {
		return nil
	}
	// Secours : la touche volume du clavier (2 % par appui).
	k := "volup"
	if d < 0 {
		k, d = "voldown", -d
	}
	for i := 0; i < (d+1)/2; i++ {
		if err := sysKeys(k); err != nil {
			return err
		}
	}
	return nil
}

func sysMute() error {
	return withEndpoint(wca.ERender, func(v *wca.IAudioEndpointVolume) error { return setMute(v, !getMute(v)) })
}

func sysMic() error {
	err := withEndpoint(wca.ECapture, func(v *wca.IAudioEndpointVolume) error { return setMute(v, !getMute(v)) })
	if err != nil {
		return errors.New("aucun micro branché")
	}
	return nil
}

// ---- clavier ----

type kbInput struct { // INPUT, 40 octets en 64 bits
	typ   uint32
	_     uint32
	vk    uint16
	scan  uint16
	flags uint32
	time  uint32
	_     uint32
	extra uintptr
	_     [8]byte
}

var vks = map[string]uint16{
	"ctrl": 0x11, "shift": 0x10, "alt": 0x12, "win": 0x5B, "altgr": 0xA5, "enter": 0x0D, "esc": 0x1B, "tab": 9, "space": 0x20,
	"backspace": 8, "delete": 0x2E, "insert": 0x2D, "home": 0x24, "end": 0x23, "pageup": 0x21, "pagedown": 0x22,
	"left": 0x25, "up": 0x26, "right": 0x27, "down": 0x28, "print": 0x2C, "pause": 0x13, "capslock": 0x14, "menu": 0x5D,
	"playpause": 0xB3, "next": 0xB0, "prev": 0xB1, "stop": 0xB2, "volup": 0xAF, "voldown": 0xAE, "volmute": 0xAD,
}

var extended = map[uint16]bool{0x5B: true, 0xA5: true, 0x2E: true, 0x2D: true, 0x24: true, 0x23: true, 0x21: true, 0x22: true, 0x25: true, 0x26: true, 0x27: true, 0x28: true, 0x2C: true, 0x5D: true, 0xB3: true, 0xB0: true, 0xB1: true, 0xB2: true}

func vkOf(k string) (uint16, error) {
	if v, ok := vks[k]; ok {
		return v, nil
	}
	var n int
	if _, err := fmt.Sscanf(k, "f%d", &n); err == nil && n >= 1 && n <= 24 && k != "f" {
		return uint16(0x6F + n), nil
	}
	r := []rune(k)
	if len(r) == 1 {
		if r[0] >= '0' && r[0] <= '9' || r[0] >= 'a' && r[0] <= 'z' {
			return uint16(strings.ToUpper(k)[0]), nil
		}
		// Ponctuation : dépend de la disposition du clavier (AZERTY…)
		if v, _, _ := pVkKeyScan.Call(uintptr(r[0])); uint16(v) != 0xFFFF {
			return uint16(v) & 0xFF, nil
		}
	}
	return 0, fmt.Errorf("touche inconnue : %s", k)
}

func vkInput(vk uint16, up bool) kbInput {
	sc, _, _ := pMapVK.Call(uintptr(vk), 0)
	i := kbInput{typ: 1, vk: vk, scan: uint16(sc)}
	if extended[vk] {
		i.flags |= 1
	}
	if up {
		i.flags |= 2
	}
	return i
}

func send(in []kbInput) error {
	if len(in) == 0 {
		return nil
	}
	n, _, e := pSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
	if int(n) != len(in) {
		return fmt.Errorf("Windows a bloqué la frappe (programme lancé en administrateur ?) : %v", e)
	}
	return nil
}

func sysKeys(s string) error {
	ks, err := parseCombo(s)
	if err != nil {
		return err
	}
	var in []kbInput
	for _, k := range ks {
		v, err := vkOf(k)
		if err != nil {
			return err
		}
		in = append(in, vkInput(v, false))
	}
	for i := len(ks) - 1; i >= 0; i-- {
		v, _ := vkOf(ks[i])
		in = append(in, vkInput(v, true))
	}
	return send(in)
}

func sysType(s string) error {
	var in []kbInput
	for _, u := range utf16.Encode([]rune(strings.ReplaceAll(s, "\r\n", "\n"))) {
		if u == '\n' {
			in = append(in, vkInput(0x0D, false), vkInput(0x0D, true))
			continue
		}
		in = append(in, kbInput{typ: 1, scan: u, flags: 4}, kbInput{typ: 1, scan: u, flags: 6})
	}
	return send(in)
}

func sysMedia(v string) error {
	k := map[string]string{"play": "playpause", "next": "next", "prev": "prev", "stop": "stop"}[v]
	if k == "" {
		return errors.New("commande média inconnue")
	}
	return sysKeys(k)
}

// ---- fenêtres ----

type win struct {
	h     uintptr
	title string
	path  string
}

var (
	enumMu   sync.Mutex
	enumOut  []uintptr
	enumProc = syscall.NewCallback(func(h, _ uintptr) uintptr { enumOut = append(enumOut, h); return 1 })
	pidMu    sync.Mutex
	pidPath  = map[uint32]string{}
	pidAt    time.Time
)

func procPath(pid uint32) string {
	pidMu.Lock()
	defer pidMu.Unlock()
	if time.Since(pidAt) > 30*time.Second { // les numéros de processus sont réutilisés
		pidPath, pidAt = map[uint32]string{}, time.Now()
	}
	if p, ok := pidPath[pid]; ok {
		return p
	}
	p := ""
	if h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid); err == nil {
		b := make([]uint16, 1024)
		n := uint32(len(b))
		if windows.QueryFullProcessImageName(h, 0, &b[0], &n) == nil {
			p = windows.UTF16ToString(b[:n])
		}
		windows.CloseHandle(h)
	}
	pidPath[pid] = p
	return p
}

func windowsList() []win {
	enumMu.Lock()
	enumOut = enumOut[:0]
	pEnumWindows.Call(enumProc, 0)
	hs := append([]uintptr(nil), enumOut...)
	enumMu.Unlock()
	var out []win
	exStyle := -20
	for _, h := range hs {
		if v, _, _ := pIsVisible.Call(h); v == 0 {
			continue
		}
		if o, _, _ := pGetWindow.Call(h, 4); o != 0 { // fenêtre secondaire
			continue
		}
		if x, _, _ := pGetExStyle.Call(h, uintptr(exStyle)); x&0x80 != 0 { // barre d'outils
			continue
		}
		var cloaked uint32 // appli du Store suspendue : « visible » mais masquée
		windows.DwmGetWindowAttribute(windows.HWND(h), windows.DWMWA_CLOAKED, unsafe.Pointer(&cloaked), 4)
		if cloaked == 1 {
			continue
		}
		b := make([]uint16, 512)
		n, _, _ := pGetText.Call(h, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
		if n == 0 {
			continue
		}
		var pid uint32
		windows.GetWindowThreadProcessId(windows.HWND(h), &pid)
		out = append(out, win{h, windows.UTF16ToString(b[:n]), procPath(pid)})
	}
	return out
}

func sysRunning() map[string]bool {
	m := map[string]bool{}
	for _, w := range windowsList() {
		m[strings.ToLower(filepath.Base(w.path))] = true
	}
	return m
}

func openWindows() []Window {
	out := []Window{}
	seen := map[string]bool{}
	for _, w := range windowsList() {
		b := filepath.Base(w.path)
		l := strings.ToLower(b)
		if w.path == "" || seen[l] || l == "explorer.exe" || l == "textinputhost.exe" || l == "applicationframehost.exe" || l == "softdeck.exe" {
			continue
		}
		seen[l] = true
		out = append(out, Window{w.title, w.path, b})
	}
	return out
}

func sysFocus(proc string) bool {
	for _, w := range windowsList() {
		if !strings.EqualFold(filepath.Base(w.path), proc) {
			continue
		}
		if m, _, _ := pIsIconic.Call(w.h); m != 0 {
			pShowWindow.Call(w.h, 9) // SW_RESTORE
		}
		// Windows n'autorise le passage devant qu'au dernier programme ayant « reçu » une saisie :
		// un mouvement de souris nul suffit.
		nul := []kbInput{{typ: 0}}
		pSendInput.Call(1, uintptr(unsafe.Pointer(&nul[0])), unsafe.Sizeof(nul[0]))
		pSetForeground.Call(w.h)
		if f, _, _ := pGetForeground.Call(); f != w.h {
			time.Sleep(60 * time.Millisecond)
			if f, _, _ = pGetForeground.Call(); f != w.h {
				send([]kbInput{vkInput(0x12, false)})
				pSetForeground.Call(w.h)
				send([]kbInput{vkInput(0x12, true)})
			}
		}
		return true
	}
	return false
}

// ---- lancement ----

func shellExec(verb, file, args, cwd string, show int32) error {
	v, _ := windows.UTF16PtrFromString(verb)
	f, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	var a, c *uint16
	if args != "" {
		if a, err = windows.UTF16PtrFromString(args); err != nil {
			return err
		}
	}
	if cwd != "" {
		c, _ = windows.UTF16PtrFromString(cwd)
	}
	if err := windows.ShellExecute(0, v, f, a, c, show); err != nil {
		if errors.Is(err, windows.ERROR_CANCELLED) || errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return errors.New("autorisation refusée sur le PC")
		}
		return fmt.Errorf("lancement impossible : %w", err)
	}
	return nil
}

func sysStart(p, args, cwd string) error {
	return shellExec("open", p, expandEnv(args), expandEnv(cwd), 1)
}

func sysStartApp(id string) error {
	return shellExec("open", expandEnv(`%WINDIR%\explorer.exe`), `shell:AppsFolder\`+id, "", 1)
}

func sysCommand(s string) error {
	c := exec.Command("cmd.exe")
	hideWindow(c)
	c.SysProcAttr.CmdLine = `cmd.exe /S /C "` + s + `"`
	return startDetached(c)
}

func powershell(script string) ([]byte, error) {
	c := exec.Command(expandEnv(`%WINDIR%\System32\WindowsPowerShell\v1.0\powershell.exe`), "-NoProfile", "-NonInteractive", "-Command",
		"[Console]::OutputEncoding=[Text.Encoding]::UTF8;"+script)
	hideWindow(c)
	return c.Output()
}

func sysApps() []App {
	b, err := powershell("ConvertTo-Json -Compress @(Get-StartApps | Select-Object Name,AppID)")
	if err != nil {
		return nil
	}
	var l []struct{ Name, AppID string }
	if json.Unmarshal(b, &l) != nil {
		return nil
	}
	var out []App
	for _, a := range l {
		n := strings.ToLower(a.Name)
		if a.AppID == "" || strings.Contains(n, "uninstall") || strings.Contains(n, "désinstall") {
			continue
		}
		out = append(out, App{a.Name, a.AppID})
	}
	return out
}

func sysLock() error {
	if r, _, e := pLock.Call(); r == 0 {
		return e
	}
	return nil
}

func sysSleep() error {
	go func() {
		time.Sleep(400 * time.Millisecond)
		pSuspend.Call(0, 0, 0)
	}()
	return nil
}

// sysNetwork coupe (on=false) ou rétablit les cartes réseau. Windows demande une confirmation.
func sysNetwork(on bool, names []string) ([]string, error) {
	if !on {
		b, err := powershell("ConvertTo-Json -Compress @(Get-NetAdapter -Physical | Where-Object Status -ne 'Disabled' | ForEach-Object Name)")
		if err != nil {
			return nil, err
		}
		names = nil
		if err := json.Unmarshal(b, &names); err != nil || len(names) == 0 {
			return nil, errors.New("aucune carte réseau active")
		}
	}
	if len(names) == 0 {
		return nil, errors.New("aucune carte réseau à rétablir")
	}
	var q []string
	for _, n := range names {
		if strings.ContainsAny(n, "\"\r\n") {
			return nil, errors.New("nom de carte réseau inattendu : " + n)
		}
		q = append(q, "'"+strings.NewReplacer("'", "''", "’", "’’", "‘", "‘‘").Replace(n)+"'")
	}
	verb := "Disable"
	if on {
		verb = "Enable"
	}
	args := fmt.Sprintf(`-NoProfile -WindowStyle Hidden -Command "%s-NetAdapter -Confirm:$false -Name %s"`, verb, strings.Join(q, ","))
	return names, shellExec("runas", expandEnv(`%WINDIR%\System32\WindowsPowerShell\v1.0\powershell.exe`), args, "", 0)
}

// ---- démarrage automatique ----

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func sysAutostart(on bool) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		if err := k.DeleteValue("SoftDeck"); err != nil && err != registry.ErrNotExist {
			return err
		}
		return nil
	}
	e, err := os.Executable()
	if err != nil {
		return err
	}
	return k.SetStringValue("SoftDeck", `"`+e+`" -quiet`)
}

func sysAutostarted() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue("SoftDeck")
	e, _ := os.Executable()
	return err == nil && strings.Contains(strings.ToLower(v), strings.ToLower(e))
}

// ---- présence ----

var (
	pLastInput = user32.NewProc("GetLastInputInfo")
	pTickCount = kernel32.NewProc("GetTickCount")
)

// sysIdle : secondes depuis le dernier clavier ou souris, -1 si inconnu.
func sysIdle() int {
	m := struct{ size, tick uint32 }{size: 8}
	if r, _, _ := pLastInput.Call(uintptr(unsafe.Pointer(&m))); r == 0 {
		return -1
	}
	n, _, _ := pTickCount.Call()
	return int((uint32(n) - m.tick) / 1000)
}

// ---- charge du PC ----

var lastIdle, lastTotal uint64

func sysLoad() (cpu, ram int) {
	var i, k, u windows.Filetime
	pSystemTimes.Call(uintptr(unsafe.Pointer(&i)), uintptr(unsafe.Pointer(&k)), uintptr(unsafe.Pointer(&u)))
	v := func(f windows.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
	idle, total := v(i), v(k)+v(u) // le temps noyau contient déjà l'inactif
	if d := total - lastTotal; lastTotal != 0 && d > 0 && total > lastTotal {
		cpu = max(0, min(100, 100-int((idle-lastIdle)*100/d)))
	}
	lastIdle, lastTotal = idle, total
	m := struct {
		size, load uint32
		x          [7]uint64
	}{size: 64}
	pMemStatus.Call(uintptr(unsafe.Pointer(&m)))
	return cpu, int(m.load)
}

// ---- logos ----

var iidImageFactory = ole.NewGUID("{BCC18B79-BA16-442F-80C4-8A59C30C463B}")

func sysIcon(ref string, app bool) (out []byte) {
	if app {
		ref = `shell:AppsFolder\` + ref
	}
	p, err := windows.UTF16PtrFromString(ref)
	if err != nil {
		return nil
	}
	onCOM(func() {
		var f *ole.IUnknown
		hr, _, _ := pCreateShellItem.Call(uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(iidImageFactory)), uintptr(unsafe.Pointer(&f)))
		if int32(hr) < 0 || f == nil {
			return
		}
		defer f.Release()
		getImage := *(*uintptr)(unsafe.Pointer(uintptr(unsafe.Pointer(f.RawVTable)) + 3*unsafe.Sizeof(uintptr(0))))
		var bmp uintptr
		const size = 256 | 256<<32 // SIZE passé par valeur
		hr, _, _ = syscall.SyscallN(getImage, uintptr(unsafe.Pointer(f)), size, 4 /* SIIGBF_ICONONLY */, uintptr(unsafe.Pointer(&bmp)))
		if int32(hr) < 0 || bmp == 0 {
			return
		}
		defer pDeleteObject.Call(bmp)
		out = bitmapPNG(bmp, 256)
	})
	return
}

func bitmapPNG(bmp uintptr, n int) []byte {
	h := struct {
		size          uint32
		w, h          int32
		planes, bits  uint16
		comp, imgSize uint32
		x             [4]uint32
		pal           [4]uint32
	}{size: 40, w: int32(n), h: -int32(n), planes: 1, bits: 32}
	px := make([]byte, n*n*4)
	dc, _, _ := pGetDC.Call(0)
	defer pReleaseDC.Call(0, dc)
	r, _, _ := pGetDIBits.Call(dc, bmp, 0, uintptr(n), uintptr(unsafe.Pointer(&px[0])), uintptr(unsafe.Pointer(&h)), 0)
	if r == 0 {
		return nil
	}
	im := image.NewRGBA(image.Rect(0, 0, n, n)) // alpha prémultiplié, comme GDI
	alpha := false
	for i := 0; i < len(px); i += 4 {
		im.Pix[i], im.Pix[i+1], im.Pix[i+2], im.Pix[i+3] = px[i+2], px[i+1], px[i], px[i+3]
		alpha = alpha || px[i+3] != 0
	}
	if !alpha { // vieille icône sans transparence
		for i := 3; i < len(im.Pix); i += 4 {
			im.Pix[i] = 255
		}
	}
	return pngBytes(im)
}
