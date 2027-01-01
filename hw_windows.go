package main

import (
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/moutend/go-wca/pkg/wca"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// sysSessions parcourt les applis qui jouent du son, sur toutes les sorties actives :
// un casque « jeu + chat » en présente deux.
func sysSessions(f func(string, float64) float64) (err error) {
	onCOM(func() {
		var en *wca.IMMDeviceEnumerator
		if err = wca.CoCreateInstance(wca.CLSID_MMDeviceEnumerator, 0, wca.CLSCTX_ALL, wca.IID_IMMDeviceEnumerator, &en); err != nil {
			return
		}
		defer en.Release()
		var col *wca.IMMDeviceCollection
		if err = en.EnumAudioEndpoints(wca.ERender, wca.DEVICE_STATE_ACTIVE, &col); err != nil {
			return
		}
		defer col.Release()
		var n uint32
		col.GetCount(&n)
		for i := uint32(0); i < n; i++ {
			var d *wca.IMMDevice
			if col.Item(i, &d) == nil {
				if e := deviceSessions(d, f); e != nil {
					err = e
				}
				d.Release()
			}
		}
	})
	return
}

func deviceSessions(d *wca.IMMDevice, f func(string, float64) float64) error {
	var m *wca.IAudioSessionManager2
	if err := d.Activate(wca.IID_IAudioSessionManager2, wca.CLSCTX_ALL, nil, &m); err != nil {
		return err
	}
	defer m.Release()
	var e *wca.IAudioSessionEnumerator
	if err := m.GetSessionEnumerator(&e); err != nil {
		return err
	}
	defer e.Release()
	var n int
	if err := e.GetCount(&n); err != nil {
		return err
	}
	for i := 0; i < n; i++ {
		var c *wca.IAudioSessionControl
		if e.GetSession(i, &c) != nil {
			continue
		}
		oneSession(c, f)
		c.Release()
	}
	return nil
}

func queryIface(u *ole.IUnknown, iid *ole.GUID, out unsafe.Pointer) bool {
	hr, _, _ := syscall.SyscallN(u.VTable().QueryInterface, uintptr(unsafe.Pointer(u)), uintptr(unsafe.Pointer(iid)), uintptr(out))
	return int32(hr) >= 0
}

func oneSession(c *wca.IAudioSessionControl, f func(string, float64) float64) {
	var c2 *wca.IAudioSessionControl2
	if !queryIface(&c.IUnknown, wca.IID_IAudioSessionControl2, unsafe.Pointer(&c2)) {
		return
	}
	defer c2.Release()
	var pid uint32
	c2.GetProcessId(&pid)
	p := procPath(pid)
	if pid == 0 || p == "" { // sons système
		return
	}
	var v *wca.ISimpleAudioVolume
	if !queryIface(&c.IUnknown, wca.IID_ISimpleAudioVolume, unsafe.Pointer(&v)) {
		return
	}
	defer v.Release()
	var l float32
	if v.GetMasterVolume(&l) != nil {
		return
	}
	if w := f(filepath.Base(p), float64(l)); !near(w, float64(l)) {
		v.SetMasterVolume(float32(max(0, min(1, w))), nil)
	}
}

func sysVolumeSet(n int) error {
	return withEndpoint(wca.ERender, func(v *wca.IAudioEndpointVolume) error {
		return v.SetMasterVolumeLevelScalar(float32(n)/100, nil)
	})
}

// ---- compteurs Windows (PDH), les mêmes que le Gestionnaire des tâches ----

var (
	pdh         = windows.NewLazySystemDLL("pdh.dll")
	pPdhOpen    = pdh.NewProc("PdhOpenQueryW")
	pPdhAdd     = pdh.NewProc("PdhAddEnglishCounterW")
	pPdhCollect = pdh.NewProc("PdhCollectQueryData")
	pPdhArray   = pdh.NewProc("PdhGetFormattedCounterArrayW")

	pdhQuery                uintptr
	cGPU, cVRAM, cDown, cUp uintptr
	pdhState                int // 0 : à ouvrir, 1 : prêt, 2 : indisponible
	nv                      *nvml
	regVRAM                 uint64
	hwOnce                  bool
)

func pdhInit() {
	pdhState = 2
	for _, p := range []*windows.LazyProc{pPdhOpen, pPdhAdd, pPdhCollect, pPdhArray} {
		if p.Find() != nil {
			return
		}
	}
	if r, _, _ := pPdhOpen.Call(0, 0, uintptr(unsafe.Pointer(&pdhQuery))); r != 0 {
		return
	}
	add := func(s string, h *uintptr) {
		p, _ := windows.UTF16PtrFromString(s)
		if r, _, _ := pPdhAdd.Call(pdhQuery, uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(h))); r != 0 {
			*h = 0
		}
	}
	add(`\GPU Engine(*)\Utilization Percentage`, &cGPU)
	add(`\GPU Adapter Memory(*)\Dedicated Usage`, &cVRAM)
	add(`\Network Interface(*)\Bytes Received/sec`, &cDown)
	add(`\Network Interface(*)\Bytes Sent/sec`, &cUp)
	pdhState = 1
}

// pdhValues lit toutes les instances d'un compteur.
func pdhValues(c uintptr, f func(string, float64)) bool {
	if c == 0 {
		return false
	}
	type item struct {
		name   *uint16
		status uint32
		_      uint32
		val    float64
	}
	const fmtDouble, moreData = 0x200 | 0x8000 /* sans plafond à 100 */, 0x800007D2
	var size, n uint32
	r, _, _ := pPdhArray.Call(c, fmtDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&n)), 0)
	if uint32(r) != moreData || size == 0 {
		return false
	}
	buf := make([]uint64, (size+7)/8) // aligné sur 8 octets ; les noms suivent le tableau
	r, _, _ = pPdhArray.Call(c, fmtDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&buf[0])))
	if r != 0 || n == 0 || uintptr(n)*unsafe.Sizeof(item{}) > uintptr(len(buf)*8) {
		return false
	}
	for _, it := range unsafe.Slice((*item)(unsafe.Pointer(&buf[0])), n) {
		if it.status == 0 || it.status == 1 {
			f(windows.UTF16PtrToString(it.name), it.val)
		}
	}
	return true
}

// gpuEngine retire le processus du nom d'instance : pid_12_luid_…_eng_0_engtype_3D → luid_…
func gpuEngine(inst string) string {
	if i := strings.Index(inst, "luid_"); i >= 0 {
		return inst[i:]
	}
	return inst
}

func sysHW() HW {
	h := HW{GPU: -1, GPUTemp: -1, CPUTemp: -1} // la température CPU exige un pilote sous Windows
	if !hwOnce {
		hwOnce = true
		pdhInit()
		nv = openNVML()
		regVRAM = registryVRAM()
	}
	if pdhState == 1 {
		pPdhCollect.Call(pdhQuery)
		eng := map[string]float64{}
		if pdhValues(cGPU, func(n string, v float64) { eng[gpuEngine(n)] += v }) {
			h.GPU = 0
			for _, v := range eng { // moteur le plus chargé, comme le Gestionnaire des tâches
				h.GPU = max(h.GPU, min(100, int(v+.5)))
			}
		}
		pdhValues(cVRAM, func(_ string, v float64) { h.VUsed = max(h.VUsed, gb(uint64(v))) })
		pdhValues(cDown, func(_ string, v float64) { h.Down = max(h.Down, int64(v)) })
		pdhValues(cUp, func(_ string, v float64) { h.Up = max(h.Up, int64(v)) })
	}
	h.VTotal = gb(regVRAM)
	nv.read(&h)
	m := struct {
		size, load uint32
		total      uint64
		avail      uint64
		x          [5]uint64
	}{size: 64}
	pMemStatus.Call(uintptr(unsafe.Pointer(&m)))
	h.RTotal, h.RUsed = gb(m.total), gb(m.total-m.avail)
	h.Disks = disks()
	return h
}

// sysDisks : tous les volumes fixes (C:, D:, disques USB externes compris).
func sysDisks() []Disk {
	out := []Disk{}
	mask, _ := windows.GetLogicalDrives()
	for i := 0; i < 26; i++ {
		if mask&(1<<i) == 0 {
			continue
		}
		n := string(rune('A'+i)) + ":"
		root, _ := windows.UTF16PtrFromString(n + `\`)
		if windows.GetDriveType(root) != windows.DRIVE_FIXED {
			continue
		}
		var free, total uint64
		if windows.GetDiskFreeSpaceEx(root, &free, &total, nil) == nil && total > 0 {
			out = append(out, Disk{n, gb(free), gb(total)})
		}
	}
	return out
}

func registryVRAM() (best uint64) {
	const class = `SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}`
	for _, n := range []string{"0000", "0001", "0002", "0003"} {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, class+`\`+n, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		if v, _, err := k.GetIntegerValue("HardwareInformation.qwMemorySize"); err == nil {
			best = max(best, v)
		}
		k.Close()
	}
	return
}

// ---- NVIDIA : température et mémoire exactes, par la bibliothèque du pilote ----

type nvml struct {
	dev                   uintptr
	temp, mem, mem2, util *windows.LazyProc
}

func openNVML() *nvml {
	d := windows.NewLazySystemDLL("nvml.dll")
	if d.Load() != nil {
		return nil
	}
	p := map[string]*windows.LazyProc{}
	for _, n := range []string{"nvmlInit_v2", "nvmlDeviceGetHandleByIndex_v2", "nvmlDeviceGetTemperature", "nvmlDeviceGetMemoryInfo", "nvmlDeviceGetUtilizationRates"} {
		p[n] = d.NewProc(n)
		if p[n].Find() != nil {
			return nil
		}
	}
	if r, _, _ := p["nvmlInit_v2"].Call(); r != 0 {
		return nil
	}
	v := &nvml{temp: p["nvmlDeviceGetTemperature"], mem: p["nvmlDeviceGetMemoryInfo"], mem2: d.NewProc("nvmlDeviceGetMemoryInfo_v2"), util: p["nvmlDeviceGetUtilizationRates"]}
	if r, _, _ := p["nvmlDeviceGetHandleByIndex_v2"].Call(0, uintptr(unsafe.Pointer(&v.dev))); r != 0 {
		return nil
	}
	return v
}

func (v *nvml) read(h *HW) {
	if v == nil {
		return
	}
	var t uint32
	if r, _, _ := v.temp.Call(v.dev, 0, uintptr(unsafe.Pointer(&t))); r == 0 {
		h.GPUTemp = int(t)
	}
	var m struct{ total, free, used uint64 }
	// La version 2 met à part la réserve du pilote, comme nvidia-smi.
	m2 := struct {
		version                     uint32
		total, reserved, free, used uint64
	}{version: 2<<24 | 40}
	exact := false
	if v.mem2.Find() == nil {
		if r, _, _ := v.mem2.Call(v.dev, uintptr(unsafe.Pointer(&m2))); r == 0 && m2.total > 0 {
			h.VTotal, h.VUsed = gb(m2.total), gb(m2.used)
			exact = true
		}
	}
	if !exact {
		if r, _, _ := v.mem.Call(v.dev, uintptr(unsafe.Pointer(&m))); r == 0 {
			h.VTotal, h.VUsed = gb(m.total), gb(m.used)
		}
	}
	if h.GPU < 0 {
		var u struct{ gpu, mem uint32 }
		if r, _, _ := v.util.Call(v.dev, uintptr(unsafe.Pointer(&u))); r == 0 {
			h.GPU = int(u.gpu)
		}
	}
}
