package main

import (
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// sysSessions parcourt les applis qui jouent du son ; f renvoie le volume voulu.
func sysSessions(f func(string, float64) float64) error {
	b, err := exec.Command("pactl", "-f", "json", "list", "sink-inputs").Output()
	if err != nil {
		return err
	}
	var l []struct {
		Index      int
		Volume     map[string]struct{ Value float64 }
		Properties map[string]any
	}
	if err := json.Unmarshal(b, &l); err != nil {
		return err
	}
	for _, i := range l {
		n, _ := i.Properties["application.process.binary"].(string)
		if n == "" {
			n, _ = i.Properties["application.name"].(string)
		}
		if n == "" || len(i.Volume) == 0 {
			continue
		}
		v := 0.0
		for _, c := range i.Volume {
			v = max(v, c.Value/65536)
		}
		if w := f(n, v); !near(w, v) {
			if err := runCmd("pactl", "set-sink-input-volume", strconv.Itoa(i.Index), strconv.Itoa(int(math.Round(w*65536)))); err != nil {
				return err
			}
		}
	}
	return nil
}

func sysVolumeSet(v int) error {
	return audioCmd([]string{"set-sink-volume", "@DEFAULT_SINK@", strconv.Itoa(v) + "%"}, []string{"set-volume", "@DEFAULT_AUDIO_SINK@", strconv.Itoa(v) + "%"})
}

func readNum(p string) (float64, bool) {
	b, err := os.ReadFile(p)
	if err != nil {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64)
	return v, err == nil
}

var (
	netAt        time.Time
	netRx, netTx uint64
	hasNvidia    = has("nvidia-smi")
	hwmonCPU     = findHwmon("k10temp", "coretemp", "zenpower", "cpu_thermal")
)

func findHwmon(names ...string) string {
	l, _ := filepath.Glob("/sys/class/hwmon/*/name")
	for _, p := range l {
		b, _ := os.ReadFile(p)
		for _, n := range names {
			if strings.TrimSpace(string(b)) == n {
				return filepath.Join(filepath.Dir(p), "temp1_input")
			}
		}
	}
	return ""
}

func sysHW() HW {
	h := HW{GPU: -1, GPUTemp: -1, CPUTemp: -1}
	if v, ok := readNum(hwmonCPU); ok {
		h.CPUTemp = int(v / 1000)
	}
	if hasNvidia {
		o := output("nvidia-smi", "--query-gpu=utilization.gpu,temperature.gpu,memory.used,memory.total", "--format=csv,noheader,nounits")
		l, _, _ := strings.Cut(o, "\n")
		if f := strings.Split(l, ", "); len(f) == 4 {
			h.GPU, _ = strconv.Atoi(f[0])
			h.GPUTemp, _ = strconv.Atoi(f[1])
			u, _ := strconv.ParseUint(f[2], 10, 64)
			t, _ := strconv.ParseUint(strings.TrimSpace(f[3]), 10, 64)
			h.VUsed, h.VTotal = gb(u<<20), gb(t<<20)
		}
	} else {
		cards, _ := filepath.Glob("/sys/class/drm/card[0-9]/device")
		for _, c := range cards {
			v, ok := readNum(c + "/gpu_busy_percent")
			t, _ := readNum(c + "/mem_info_vram_total")
			if !ok || gb(uint64(t)) < h.VTotal {
				continue
			}
			u, _ := readNum(c + "/mem_info_vram_used")
			h.GPU, h.VUsed, h.VTotal = int(v), gb(uint64(u)), gb(uint64(t))
			if m, _ := filepath.Glob(c + "/hwmon/*/temp1_input"); len(m) > 0 {
				if v, ok := readNum(m[0]); ok {
					h.GPUTemp = int(v / 1000)
				}
			}
		}
	}
	b, _ := os.ReadFile("/proc/meminfo")
	mem := map[string]uint64{}
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Fields(l); len(f) > 1 {
			mem[f[0]], _ = strconv.ParseUint(f[1], 10, 64)
		}
	}
	h.RTotal, h.RUsed = gb(mem["MemTotal:"]<<10), gb((mem["MemTotal:"]-mem["MemAvailable:"])<<10)
	h.Disks = disks()
	// Interface de la route par défaut.
	rt, _ := os.ReadFile("/proc/net/route")
	for _, l := range strings.Split(string(rt), "\n") {
		f := strings.Fields(l)
		if len(f) < 3 || f[1] != "00000000" {
			continue
		}
		rx, _ := readNum("/sys/class/net/" + f[0] + "/statistics/rx_bytes")
		tx, _ := readNum("/sys/class/net/" + f[0] + "/statistics/tx_bytes")
		h.Down, h.Up = rate(uint64(rx), uint64(tx))
		break
	}
	return h
}

func rate(rx, tx uint64) (int64, int64) {
	now := time.Now()
	d := now.Sub(netAt).Seconds()
	ok := !netAt.IsZero() && d > 0 && rx >= netRx && tx >= netTx
	a, b := float64(rx-netRx)/d, float64(tx-netTx)/d
	netAt, netRx, netTx = now, rx, tx
	if !ok {
		return 0, 0
	}
	return int64(a), int64(b)
}

// sysDisks : tous les systèmes de fichiers posés sur un vrai disque, un seul par partition.
func sysDisks() []Disk {
	b, _ := os.ReadFile("/proc/mounts")
	return parseMounts(string(b), func(p string) (uint64, uint64) {
		var fs syscall.Statfs_t
		if syscall.Statfs(p, &fs) != nil {
			return 0, 0
		}
		return fs.Bavail * uint64(fs.Bsize), fs.Blocks * uint64(fs.Bsize)
	})
}

// parseMounts regroupe les montages par partition : sur Bazzite, le même disque est vu
// sous /sysroot, /var, /etc et /var/home.
func parseMounts(m string, stat func(string) (uint64, uint64)) []Disk {
	sys := map[string]bool{"/": true, "/sysroot": true, "/usr": true, "/etc": true, "/var": true, "/home": true, "/var/home": true, "/sysroot/ostree/deploy": true}
	var order []string
	path, isSys := map[string]string{}, map[string]bool{}
	for _, l := range strings.Split(m, "\n") {
		f := strings.Fields(l)
		if len(f) < 3 || !strings.HasPrefix(f[0], "/dev/") || strings.HasPrefix(f[0], "/dev/loop") || f[2] == "squashfs" || f[2] == "erofs" {
			continue
		}
		p := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\134`, `\`).Replace(f[1])
		if strings.HasPrefix(p, "/boot") || strings.HasPrefix(p, "/efi") || strings.HasPrefix(p, "/snap/") {
			continue
		}
		if _, ok := path[f[0]]; !ok {
			order = append(order, f[0])
		}
		if s := sys[p] || strings.HasPrefix(p, "/sysroot/"); s && !isSys[f[0]] || path[f[0]] == "" {
			path[f[0]], isSys[f[0]] = p, s
		}
	}
	out := []Disk{}
	for _, d := range order {
		free, total := stat(path[d])
		if total == 0 {
			continue
		}
		n := "Système"
		if !isSys[d] {
			n = filepath.Base(path[d])
		}
		out = append(out, Disk{n, gb(free), gb(total)})
	}
	return out
}
