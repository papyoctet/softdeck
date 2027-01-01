package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

// Action décrit ce que fait une touche.
type Action struct {
	Type   string `json:"type"`             // volume mute mic media keys app url text page lock sleep airplane command stat mix level music
	Value  string `json:"value,omitempty"`  // raccourci, adresse, texte, commande, nom de l'appli…
	Amount int    `json:"amount,omitempty"` // volume : pas en %
	AppID  string `json:"appId,omitempty"`  // identifiant d'une appli installée
	Path   string `json:"path,omitempty"`   // programme ; %VAR% et * acceptés
	Args   string `json:"args,omitempty"`
	Cwd    string `json:"cwd,omitempty"`
	Proc   string `json:"proc,omitempty"` // nom du processus, pour ramener la fenêtre devant
}

type Key struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Icon   string `json:"icon"` // nom d'icône, "app" (logo du programme) ou "img:<hash>"
	Color  string `json:"color"`
	W      int    `json:"w,omitempty"` // cases occupées en largeur et en hauteur
	H      int    `json:"h,omitempty"`
	Action Action `json:"action"`
}

type Page struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Keys []*Key `json:"keys"`
}

// Deck est la partie modifiable, exportable vers un autre PC.
type Deck struct {
	Cols  int               `json:"cols"`
	Rows  int               `json:"rows"`
	Theme string            `json:"theme"`
	Idle  int               `json:"idle"` // minutes avant la veille douce, 0 = jamais
	Pages []*Page           `json:"pages"`
	Imgs  map[string]string `json:"imgs"`
}

type Client struct {
	Token string `json:"token"`
	Name  string `json:"name"`
	Added string `json:"added"`
}

type Config struct {
	ID       string   `json:"id"`
	Deck     Deck     `json:"deck"`
	Clients  []Client `json:"clients"`
	NetNames []string `json:"netNames,omitempty"` // cartes réseau coupées par le mode avion
	NetOff   bool     `json:"netOff,omitempty"`

	Mix      int                `json:"mix,omitempty"` // -100 Discord … 100 jeux
	MixLeft  string             `json:"mixLeft,omitempty"`
	MixRight string             `json:"mixRight,omitempty"`
	MixBase  map[string]float64 `json:"mixBase,omitempty"` // volumes d'origine à rendre
}

type Store struct {
	mu  sync.RWMutex
	c   Config
	dir string
}

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func openStore(dir string) (*Store, error) {
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return nil, err
		}
		dir = filepath.Join(base, "SoftDeck")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{dir: dir}
	p := filepath.Join(dir, "config.json")
	b, err := os.ReadFile(p)
	if err == nil && json.Unmarshal(b, &s.c) != nil {
		// Fichier abîmé : on le garde de côté plutôt que de l'écraser.
		_ = os.Rename(p, p+"."+time.Now().Format("20060102-150405")+".casse")
		s.c = Config{}
	} else if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if s.c.ID == "" {
		s.c.ID = randHex(8)
	}
	if len(s.c.Deck.Pages) == 0 {
		s.c.Deck = defaultDeck()
	}
	s.c.Deck.normalize()
	return s, s.saveLocked()
}

func (s *Store) saveLocked() error {
	b, err := json.MarshalIndent(&s.c, "", " ")
	if err != nil {
		return err
	}
	p := filepath.Join(s.dir, "config.json")
	if err := os.WriteFile(p+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}

func (s *Store) update(f func(*Config)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(&s.c)
	return s.saveLocked()
}

func (s *Store) deck() Deck {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.c.Deck // les pages sont remplacées en bloc, jamais modifiées sur place
}

func (s *Store) key(id string) *Key {
	for _, p := range s.deck().Pages {
		for _, k := range p.Keys {
			if k != nil && k.ID == id {
				return k
			}
		}
	}
	return nil
}

func (d *Deck) normalize() {
	clamp := func(v *int, lo, hi, def int) {
		if *v == 0 {
			*v = def
		}
		*v = max(lo, min(hi, *v))
	}
	clamp(&d.Cols, 2, 10, 8)
	clamp(&d.Rows, 2, 6, 4)
	d.Idle = max(0, min(240, d.Idle))
	if d.Theme == "" {
		d.Theme = "nuit"
	}
	if d.Imgs == nil {
		d.Imgs = map[string]string{}
	}
	used := map[string]bool{}
	ids := map[string]bool{}
	n := d.Cols * d.Rows
	for i, p := range d.Pages {
		if p == nil {
			p = &Page{}
			d.Pages[i] = p
		}
		if p.ID == "" {
			p.ID = randHex(4)
		}
		for len(p.Keys) < n {
			p.Keys = append(p.Keys, nil)
		}
		// Les touches hors grille sont gardées : elles reviennent si on l'agrandit.
		for _, k := range p.Keys {
			if k == nil {
				continue
			}
			if k.ID == "" || ids[k.ID] {
				k.ID = randHex(4)
			}
			ids[k.ID] = true
			k.W, k.H = max(0, min(10, k.W)), max(0, min(6, k.H))
			if len(k.Icon) > 4 && k.Icon[:4] == "img:" {
				used[k.Icon[4:]] = true
			}
		}
	}
	for h := range d.Imgs {
		if !used[h] {
			delete(d.Imgs, h)
		}
	}
}

func defaultDeck() Deck {
	win := runtime.GOOS == "windows"
	k := func(label, icon, color string, a Action) *Key {
		return &Key{ID: randHex(4), Label: label, Icon: icon, Color: color, Action: a}
	}
	// Raccourcis d'origine de Windows, de KDE Plasma et de GNOME.
	sc := func(label, icon, color, winKeys, kde, gnome string) *Key {
		v := winKeys
		if !win {
			if v = kde; desktop() == "gnome" {
				v = gnome
			}
		}
		return k(label, icon, color, Action{Type: "keys", Value: v})
	}
	app := func(label, icon, color, proc string) *Key {
		if !win {
			proc = ""
		}
		return k(label, icon, color, Action{Type: "app", Value: label, Proc: proc})
	}
	const blue, cyan, violet, amber, green, red, slate = "#4d8dff", "#2fc6e8", "#9a7bff", "#ffb02e", "#2fd27a", "#ff5468", "#8fa3c4"

	keys := []*Key{
		k("Volume −", "volume-1", blue, Action{Type: "volume", Amount: -4}),
		k("Volume +", "volume-2", blue, Action{Type: "volume", Amount: 4}),
		k("Son", "volume-2", blue, Action{Type: "mute"}),
		k("Micro", "mic", green, Action{Type: "mic"}),
		k("Précédent", "skip-back", cyan, Action{Type: "media", Value: "prev"}),
		k("Lecture", "play", cyan, Action{Type: "media", Value: "play"}),
		k("Suivant", "skip-forward", cyan, Action{Type: "media", Value: "next"}),
		sc("Capture", "scissors", amber, "win+shift+s", "win+shift+print", "print"),

		app("Discord", "si:discord", "#6f7bff", "Discord.exe"),
		app("Spotify", "si:spotify", "#1ed760", "Spotify.exe"),
		app("Opera", "si:opera", "#ff3b4e", "opera.exe"),
		app("Claude", "si:claude", "#e08763", "claude.exe"),
		app("OBS Studio", "si:obsstudio", "#e9eef7", "obs64.exe"),
		k("YouTube", "si:youtube", red, Action{Type: "url", Value: "https://www.youtube.com"}),
		k("Twitch", "si:twitch", violet, Action{Type: "url", Value: "https://www.twitch.tv"}),
		app("Steam", "si:steam", "#7fb8ea", "steamwebhelper.exe"),

		sc("Copier", "copy", slate, "ctrl+c", "ctrl+c", "ctrl+c"),
		sc("Coller", "clipboard-paste", slate, "ctrl+v", "ctrl+v", "ctrl+v"),
		sc("Couper", "scissors-line-dashed", slate, "ctrl+x", "ctrl+x", "ctrl+x"),
		sc("Annuler", "undo-2", slate, "ctrl+z", "ctrl+z", "ctrl+z"),
		sc("Rétablir", "redo-2", slate, "ctrl+y", "ctrl+shift+z", "ctrl+shift+z"),
		sc("Tout", "text-select", slate, "ctrl+a", "ctrl+a", "ctrl+a"),
		sc("Chercher", "search", slate, "ctrl+f", "ctrl+f", "ctrl+f"),
		sc("Enregistrer", "save", slate, "ctrl+s", "ctrl+s", "ctrl+s"),

		sc("Bureau", "monitor", violet, "win+d", "win+d", "win+d"),
		sc("Fenêtres", "layout-grid", violet, "win+tab", "win+w", "win"),
		sc("Bureau ←", "panel-left-close", violet, "ctrl+win+left", "ctrl+win+left", "ctrl+alt+left"),
		sc("Bureau →", "panel-right-close", violet, "ctrl+win+right", "ctrl+win+right", "ctrl+alt+right"),
		sc("Dossiers", "folder-open", amber, "win+e", "win+e", "win+e"),
		sc("Tâches", "activity", amber, "ctrl+shift+esc", "win+esc", "win+esc"),
		k("Verrouiller", "lock", red, Action{Type: "lock"}),
		k("Mode avion", "plane", red, Action{Type: "airplane"}),
	}
	wide := func(w, h int, key *Key) *Key { key.W, key.H = w, h; return key }
	pc := make([]*Key, 32)
	pc[0] = wide(2, 2, k("Spotify", "si:spotify", "#1ed760", Action{Type: "music"}))
	pc[2] = wide(2, 2, k("CPU", "cpu", blue, Action{Type: "stat", Value: "cpu"}))
	pc[4] = wide(2, 2, k("GPU", "monitor", green, Action{Type: "stat", Value: "gpu"}))
	pc[6] = wide(2, 1, k("RAM", "layers", violet, Action{Type: "stat", Value: "ram"}))
	pc[14] = wide(2, 1, k("Réseau", "wifi", cyan, Action{Type: "stat", Value: "net"}))
	pc[16] = wide(6, 1, k("Discord / Jeux", "headphones", "#6f7bff", Action{Type: "mix", Value: "Discord"}))
	pc[22] = wide(2, 1, k("Disques", "hard-drive", amber, Action{Type: "stat", Value: "disk"}))
	pc[24] = wide(4, 1, k("Volume", "volume-2", blue, Action{Type: "level"}))
	pc[28] = k("Son", "volume-2", blue, Action{Type: "mute"})
	pc[29] = k("Micro", "mic", green, Action{Type: "mic"})
	pc[30] = k("Lecture", "play", cyan, Action{Type: "media", Value: "play"})
	pc[31] = k("Touches", "layout-grid", violet, Action{Type: "page", Value: "accueil"})
	return Deck{Cols: 8, Rows: 4, Theme: "nuit", Idle: 10, Pages: []*Page{
		{ID: "accueil", Name: "Accueil", Keys: keys}, {ID: "pc", Name: "PC et son", Keys: pc}}}
}
