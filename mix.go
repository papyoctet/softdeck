package main

import (
	"math"
	"strings"
	"sync"
	"time"
)

// Curseur Discord / jeux : on règle le volume de chaque application, quel que soit le
// casque. -100 = tout Discord, 0 = équilibré, 100 = tout jeu.

var mixMu sync.Mutex

func mixFactors(m int) (left, right float64) {
	left, right = 1, 1
	if m > 0 {
		left = 1 - float64(m)/100
	} else {
		right = 1 + float64(m)/100
	}
	return
}

// inList : « Discord, TeamSpeak » reconnaît Discord.exe, DiscordPTB.exe, teamspeak3…
func inList(proc, list string) bool {
	proc = strings.ToLower(proc)
	for _, n := range strings.Split(strings.ToLower(list), ",") {
		n = strings.TrimSuffix(strings.TrimSpace(n), ".exe")
		if n != "" && strings.HasPrefix(proc, n) {
			return true
		}
	}
	return false
}

func (s *Server) setMix(k *Key, m int) error {
	m = max(-100, min(100, m))
	left := strings.TrimSpace(k.Action.Value)
	if left == "" {
		left = "Discord"
	}
	s.store.mu.Lock()
	c := &s.store.c
	c.Mix, c.MixLeft, c.MixRight = m, left, strings.TrimSpace(k.Action.Args)
	s.store.mu.Unlock()
	s.mixDirty.Store(true)
	return s.applyMix()
}

// applyMix repasse aussi régulièrement, pour attraper un jeu lancé après coup.
// Le volume d'origine de chaque appli est gardé sur disque : on le lui rend au centre,
// même si l'appli ou le PC a redémarré entre-temps.
func (s *Server) applyMix() error {
	mixMu.Lock()
	defer mixMu.Unlock()
	st := s.store
	st.mu.RLock()
	m, left, right := st.c.Mix, st.c.MixLeft, st.c.MixRight
	base := map[string]float64{}
	for k, v := range st.c.MixBase {
		base[k] = v
	}
	st.mu.RUnlock()
	if m == 0 && len(base) == 0 {
		return nil
	}
	fl, fr := mixFactors(m)
	dirty := false
	restored := map[string]bool{}
	err := sysSessions(func(proc string, vol float64) float64 {
		key, f := strings.ToLower(proc), 1.0
		if inList(proc, left) {
			f = fl
		} else if right == "" || inList(proc, right) {
			f = fr
		}
		b, ok := base[key]
		if !ok {
			if f == 1 || restored[key] {
				return vol
			}
			b, dirty = vol, true
			base[key] = b
		}
		if f == 1 {
			restored[key] = true
			return b
		}
		return b * f
	})
	for k := range restored {
		delete(base, k)
		dirty = true
	}
	if dirty {
		if e := st.update(func(c *Config) { c.MixBase = base }); err == nil {
			err = e
		}
	}
	return err
}

func near(a, b float64) bool { return math.Abs(a-b) < 0.004 }

// HW : mesures du PC. -1 = inconnu.
type HW struct {
	GPU     int     `json:"gpu"`
	GPUTemp int     `json:"gpuT"`
	CPUTemp int     `json:"cpuT"`
	VUsed   float64 `json:"vu"` // Go
	VTotal  float64 `json:"vt"`
	RUsed   float64 `json:"ru"`
	RTotal  float64 `json:"rt"`
	Disks   []Disk  `json:"disks"`
	Down    int64   `json:"down"` // octets/s
	Up      int64   `json:"up"`
}

type Disk struct {
	Name  string  `json:"n"`
	Free  float64 `json:"f"` // Go
	Total float64 `json:"t"`
}

var (
	disksAt   time.Time
	disksLast []Disk
)

// disks relit tous les disques du poste, au plus toutes les 20 s : un disque branché
// apparaît donc tout seul, sans réveiller les autres en permanence.
func disks() []Disk {
	if disksLast == nil || time.Since(disksAt) > 20*time.Second {
		disksLast, disksAt = sysDisks(), time.Now()
	}
	return disksLast
}

func gb(b uint64) float64 { return math.Round(float64(b)/(1<<30)*10) / 10 }
