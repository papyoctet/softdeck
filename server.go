package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

const defaultPort = 8787

//go:embed web
var web embed.FS

type Server struct {
	away  bool // lu et écrit par poll seulement
	store *Store
	port  int
	usb   *usbLink
	build string
	name  string

	mu      sync.Mutex
	clients map[*conn]bool
	state   map[string]any
	running map[string]bool // touche → appli ouverte
	icons   map[string]string

	mixDirty  atomic.Bool
	mediaKick chan struct{}
}

type conn struct {
	ws     *websocket.Conn
	out    chan []byte
	usb    bool // par le câble (ou depuis ce PC)
	authed bool
	code   string
	name   string
	ip     string
	bat    int
}

func newServer(st *Store, port int) *Server {
	s := &Server{store: st, port: port, clients: map[*conn]bool{}, state: map[string]any{}, icons: map[string]string{}, mediaKick: make(chan struct{}, 1)}
	s.name, _ = os.Hostname()
	h := sha256.New()
	for _, f := range []string{"deck.html", "edit.html", "icons.js", "tile.js", "tile.css", "font.css"} {
		b, _ := web.ReadFile("web/" + f)
		h.Write(b)
	}
	s.build = hex.EncodeToString(h.Sum(nil))[:10]
	s.usb = newUSB(st.dir, port)
	return s
}

// ---- contrôle d'accès ----

func remoteIP(r *http.Request) net.IP {
	h, _, _ := net.SplitHostPort(r.RemoteAddr)
	return net.ParseIP(h)
}

func isLoop(r *http.Request) bool { ip := remoteIP(r); return ip != nil && ip.IsLoopback() }

func lanIPs() []string {
	var out []string
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		as, _ := i.Addrs()
		for _, a := range as {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
				out = append(out, n.IP.String())
			}
		}
	}
	return out
}

// goodHost bloque les sites web piégés (rebinding DNS) : seuls localhost et nos adresses passent.
func (s *Server) goodHost(hostport string, loopOnly bool) bool {
	h, p, err := net.SplitHostPort(hostport)
	if err != nil || p != fmt.Sprint(s.port) && p != fmt.Sprint(defaultPort) {
		return false
	}
	if h == "localhost" || h == "127.0.0.1" {
		return true
	}
	if loopOnly {
		return false
	}
	for _, ip := range lanIPs() {
		if ip == h {
			return true
		}
	}
	return false
}

func (s *Server) goodOrigin(r *http.Request, loopOnly bool) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	u, err := url.Parse(o)
	return err == nil && u.Scheme == "http" && s.goodHost(u.Host, loopOnly)
}

// admin : éditeur et réglages, uniquement depuis ce PC.
func (s *Server) admin(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !isLoop(r) || !s.goodHost(r.Host, true) || !s.goodOrigin(r, true) || r.Header.Get("X-SoftDeck") != "1" {
			http.Error(w, "réservé à l'éditeur, sur le PC", http.StatusForbidden)
			return
		}
		h(w, r)
	}
}

func (s *Server) page(f, ct string, loopOnly bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.goodHost(r.Host, loopOnly) || loopOnly && !isLoop(r) {
			http.Error(w, "ouvre cette page sur le PC", http.StatusForbidden)
			return
		}
		b, _ := web.ReadFile("web/" + f)
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
		w.Write(b)
	}
}

func reply(w http.ResponseWriter, v any, err error) {
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		v = map[string]string{"error": err.Error()}
	} else if v == nil {
		v = map[string]bool{"ok": true}
	}
	json.NewEncoder(w).Encode(v)
}

func body(r *http.Request, v any) error {
	return json.NewDecoder(io.LimitReader(r.Body, 24<<20)).Decode(v)
}

func (s *Server) handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /{$}", s.page("deck.html", "text/html; charset=utf-8", false))
	m.HandleFunc("GET /edit", s.page("edit.html", "text/html; charset=utf-8", true))
	for _, f := range []string{"icons.js", "tile.js"} {
		m.HandleFunc("GET /"+f, s.page(f, "text/javascript; charset=utf-8", false))
	}
	for _, f := range []string{"tile.css", "font.css"} {
		m.HandleFunc("GET /"+f, s.page(f, "text/css; charset=utf-8", false))
	}
	m.HandleFunc("GET /ping", func(w http.ResponseWriter, r *http.Request) { // sonde de l'appli Android
		fmt.Fprintf(w, "SOFTDECK %s", s.store.c.ID)
	})
	m.HandleFunc("GET /ws", s.ws)
	m.HandleFunc("GET /api/deck", s.admin(func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]any{"deck": s.store.deck(), "auto": s.autoIcons(), "defaults": defaultDeck(), "windows": isWindows}, nil)
	}))
	m.HandleFunc("POST /api/deck", s.admin(func(w http.ResponseWriter, r *http.Request) {
		var d Deck
		if err := body(r, &d); err != nil {
			reply(w, nil, err)
			return
		}
		if len(d.Pages) == 0 || len(d.Pages) > 20 {
			reply(w, nil, fmt.Errorf("il faut entre 1 et 20 pages"))
			return
		}
		d.normalize()
		err := s.store.update(func(c *Config) { c.Deck = d })
		go s.refreshDeck()
		reply(w, map[string]any{"deck": d}, err)
	}))
	m.HandleFunc("GET /api/status", s.admin(func(w http.ResponseWriter, r *http.Request) { reply(w, s.status(), nil) }))
	m.HandleFunc("GET /api/apps", s.admin(func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]any{"apps": appList(true), "windows": openWindows()}, nil)
	}))
	m.HandleFunc("POST /api/test", s.admin(func(w http.ResponseWriter, r *http.Request) {
		var k Key
		err := body(r, &k)
		if err == nil {
			err = s.run(&k, true)
		}
		reply(w, nil, err)
	}))
	m.HandleFunc("POST /api/pair", s.admin(func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Code  string
			Allow bool
		}
		err := body(r, &q)
		if err == nil {
			err = s.pair(q.Code, q.Allow)
		}
		reply(w, nil, err)
	}))
	m.HandleFunc("POST /api/forget", s.admin(func(w http.ResponseWriter, r *http.Request) {
		err := s.store.update(func(c *Config) { c.Clients = nil })
		s.each(func(c *conn) {
			if !c.usb {
				c.ws.Close()
			}
		})
		reply(w, nil, err)
	}))
	m.HandleFunc("POST /api/usb/install", s.admin(func(w http.ResponseWriter, r *http.Request) { reply(w, nil, s.usb.install()) }))
	m.HandleFunc("POST /api/usb/apk", s.admin(func(w http.ResponseWriter, r *http.Request) {
		b, err := web.ReadFile("web/softdeck.apk")
		if err == nil {
			err = s.usb.installAPK(b)
		}
		reply(w, nil, err)
	}))
	m.HandleFunc("POST /api/autostart", s.admin(func(w http.ResponseWriter, r *http.Request) {
		var q struct{ On bool }
		err := body(r, &q)
		if err == nil {
			err = sysAutostart(q.On)
		}
		reply(w, nil, err)
	}))
	// L'APK n'a rien de secret : la tablette peut le prendre par le navigateur.
	m.HandleFunc("GET /softdeck.apk", s.page("softdeck.apk", "application/vnd.android.package-archive", false))
	return m
}

// ---- appairage ----

func (s *Server) pair(code string, allow bool) error {
	s.mu.Lock()
	var c *conn
	for k := range s.clients {
		if !k.authed && k.code == code {
			c = k
		}
	}
	s.mu.Unlock()
	if c == nil {
		return fmt.Errorf("cette tablette n'attend plus")
	}
	if !allow {
		c.ws.Close()
		return nil
	}
	tok, err := s.newToken(c.name)
	if err != nil {
		return err
	}
	s.mu.Lock()
	c.authed = true
	s.mu.Unlock()
	c.send(map[string]any{"t": "token", "token": tok})
	s.welcome(c)
	return nil
}

func (s *Server) newToken(name string) (string, error) {
	tok := randHex(24)
	return tok, s.store.update(func(c *Config) {
		c.Clients = append(c.Clients, Client{Token: tok, Name: name, Added: time.Now().Format("2006-01-02 15:04")})
		if n := len(c.Clients); n > 20 {
			c.Clients = c.Clients[n-20:]
		}
	})
}

func (s *Server) knownToken(t string) bool {
	s.store.mu.RLock()
	defer s.store.mu.RUnlock()
	ok := false
	for _, c := range s.store.c.Clients {
		if subtle.ConstantTimeCompare([]byte(c.Token), []byte(t)) == 1 {
			ok = true
		}
	}
	return ok && t != ""
}

// ---- WebSocket ----

func (c *conn) send(v any) {
	b, _ := json.Marshal(v)
	c.raw(b)
}

func (c *conn) raw(b []byte) {
	select {
	case c.out <- b:
	default: // client bloqué : on coupe, il se reconnectera
		log.Print("liaison : la tablette ne lit plus, coupure")
		c.ws.Close()
	}
}

func (s *Server) each(f func(*conn)) {
	s.mu.Lock()
	l := make([]*conn, 0, len(s.clients))
	for c := range s.clients {
		l = append(l, c)
	}
	s.mu.Unlock()
	for _, c := range l {
		f(c)
	}
}

func (s *Server) broadcast(v any) {
	b, _ := json.Marshal(v)
	s.each(func(c *conn) {
		if s.isAuthed(c) {
			c.raw(b)
		}
	})
}

func (s *Server) isAuthed(c *conn) bool { s.mu.Lock(); defer s.mu.Unlock(); return c.authed }

func deviceName(ua string) string {
	if i := strings.Index(ua, "Android "); i >= 0 {
		p := strings.Split(strings.SplitN(ua[i:], ")", 2)[0], ";")
		if len(p) > 1 {
			return strings.TrimSpace(strings.Split(p[len(p)-1], " Build")[0])
		}
		return "Android"
	}
	return "Navigateur"
}

func (s *Server) ws(w http.ResponseWriter, r *http.Request) {
	if !s.goodHost(r.Host, false) || r.Header.Get("Origin") == "" || !s.goodOrigin(r, false) {
		http.Error(w, "origine refusée", http.StatusForbidden)
		return
	}
	up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }, ReadBufferSize: 1024, WriteBufferSize: 8192}
	ws, err := up.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	if t, ok := ws.NetConn().(*net.TCPConn); ok {
		t.SetNoDelay(true)
	}
	c := &conn{ws: ws, out: make(chan []byte, 64), usb: isLoop(r), name: deviceName(r.UserAgent()), ip: remoteIP(r).String(), bat: -1}
	c.authed = c.usb || s.knownToken(r.URL.Query().Get("token"))
	ws.SetReadLimit(4096)

	s.mu.Lock()
	waiting := 0
	for k := range s.clients {
		if !k.authed {
			waiting++
		}
	}
	if !c.authed {
		if waiting >= 5 {
			s.mu.Unlock()
			ws.Close()
			return
		}
		n, _ := rand.Int(rand.Reader, big.NewInt(9000))
		c.code = fmt.Sprint(1000 + n.Int64())
	}
	s.clients[c] = true
	s.mu.Unlock()

	link, start := "réseau", time.Now()
	if c.usb {
		link = "USB"
	}
	log.Printf("liaison : début %s", link)
	done := make(chan struct{})
	go func() {
		defer ws.Close()
		for {
			select {
			case b := <-c.out:
				ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
				if ws.WriteMessage(websocket.TextMessage, b) != nil {
					return
				}
			case <-done:
				return
			}
		}
	}()
	defer func() {
		close(done)
		s.mu.Lock()
		delete(s.clients, c)
		s.mu.Unlock()
	}()

	if c.authed {
		s.welcome(c)
	} else {
		c.send(map[string]any{"t": "pair", "code": c.code, "name": s.name})
	}
	presses := make(chan [2]string, 32)
	defer close(presses)
	go func() { // les actions s'exécutent dans l'ordre, sans bloquer le ping
		for p := range presses {
			s.press(c, p[0], p[1])
		}
	}()
	// Curseurs : seule la dernière position compte, on saute les intermédiaires en retard.
	var slMu sync.Mutex
	slides := map[string]int{}
	wake := make(chan struct{}, 1)
	defer close(wake)
	go func() {
		for range wake {
			slMu.Lock()
			l := slides
			slides = map[string]int{}
			slMu.Unlock()
			for id, v := range l {
				s.slide(c, id, v)
			}
		}
	}()
	for {
		ws.SetReadDeadline(time.Now().Add(12 * time.Second))
		var m struct {
			T   string  `json:"t"`
			K   string  `json:"k"`
			A   string  `json:"a"` // bouton de la tuile musique
			N   float64 `json:"n"`
			Bat int     `json:"bat"`
			V   int     `json:"v"`
		}
		if err := ws.ReadJSON(&m); err != nil {
			log.Printf("liaison : fin %s après %s : %v", link, time.Since(start).Round(time.Second), err)
			return
		}
		switch m.T {
		case "ping":
			c.send(map[string]any{"t": "pong", "n": m.N})
		case "bat":
			s.mu.Lock()
			c.bat = m.Bat
			s.mu.Unlock()
		case "set":
			if s.isAuthed(c) {
				slMu.Lock()
				slides[m.K] = m.V
				slMu.Unlock()
				select {
				case wake <- struct{}{}:
				default:
				}
			}
		case "press":
			if s.isAuthed(c) {
				select {
				case presses <- [2]string{m.K, m.A}:
				default:
				}
			}
		}
	}
}

func (s *Server) slide(c *conn, id string, v int) {
	k := s.store.key(id)
	if k == nil {
		return
	}
	var err error
	switch k.Action.Type {
	case "mix":
		err = s.setMix(k, v)
	case "level":
		err = sysVolumeSet(max(0, min(100, v)))
	}
	if err != nil {
		c.send(map[string]any{"t": "err", "k": id, "m": err.Error()})
	}
	s.pollFast()
}

func (s *Server) press(c *conn, id, btn string) {
	defer func() {
		if e := recover(); e != nil {
			log.Print("action : ", e)
		}
	}()
	k := s.store.key(id)
	if k == nil {
		return
	}
	var err error
	if k.Action.Type == "music" {
		err = s.music(btn)
	} else {
		err = s.run(k, c.usb)
	}
	if err != nil {
		c.send(map[string]any{"t": "err", "k": id, "m": err.Error()})
		return
	}
	c.send(map[string]any{"t": "ok", "k": id})
	s.pollFast()
}

func (s *Server) welcome(c *conn) {
	m := map[string]any{"t": "hello", "id": s.store.c.ID, "name": s.name, "build": s.build, "port": s.port, "lan": lanIPs(), "usb": c.usb, "now": localMillis()}
	if c.usb && c.name != "Navigateur" {
		// Branchée par câble une fois, la tablette est ensuite reconnue en réseau.
		m["token"] = s.cableToken(c.name)
	}
	c.send(m)
	c.send(s.deckMsg())
	s.mu.Lock()
	st := map[string]any{"t": "st", "run": s.running}
	for k, v := range s.state {
		st[k] = v
	}
	b, _ := json.Marshal(st)
	s.mu.Unlock()
	c.raw(b)
}

// localMillis : heure murale du PC, car l'horloge d'une vieille tablette sans réseau dérive.
func localMillis() int64 {
	t := time.Now()
	_, off := t.Zone()
	return t.UnixMilli() + int64(off)*1000
}

func (s *Server) cableToken(name string) string {
	s.store.mu.RLock()
	for _, c := range s.store.c.Clients {
		if c.Name == name+" (USB)" {
			s.store.mu.RUnlock()
			return c.Token
		}
	}
	s.store.mu.RUnlock()
	t, err := s.newToken(name + " (USB)")
	if err != nil {
		return ""
	}
	return t
}

func (s *Server) deckMsg() map[string]any {
	return map[string]any{"t": "deck", "deck": s.store.deck(), "auto": s.autoIcons()}
}

// autoIcons : logos tirés des programmes, par touche.
func (s *Server) autoIcons() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	o := make(map[string]string, len(s.icons))
	for k, v := range s.icons {
		o[k] = v
	}
	return o
}

func (s *Server) refreshDeck() {
	s.loadIcons()
	s.broadcast(s.deckMsg())
}

func (s *Server) loadIcons() {
	m := map[string]string{}
	for _, p := range s.store.deck().Pages {
		for _, k := range p.Keys {
			if k == nil || k.Action.Type != "app" || k.Icon != "app" {
				continue
			}
			var b []byte
			if k.Action.Path != "" {
				if p, err := resolvePath(k.Action.Path); err == nil {
					b = sysIcon(p, false)
				}
			} else {
				id := k.Action.AppID
				if id == "" {
					if a := findApp(k.Action.Value); a != nil {
						id = a.ID
					}
				}
				if id != "" {
					b = sysIcon(id, true)
				}
			}
			if d := iconDataURL(b); d != "" {
				m[k.ID] = d
			}
		}
	}
	s.mu.Lock()
	s.icons = m
	s.mu.Unlock()
}

func (s *Server) status() map[string]any {
	type cl struct {
		Name string `json:"name"`
		IP   string `json:"ip"`
		USB  bool   `json:"usb"`
		Bat  int    `json:"bat"`
	}
	cls, wait := []cl{}, []map[string]string{}
	s.mu.Lock()
	for c := range s.clients {
		if !c.authed {
			wait = append(wait, map[string]string{"code": c.code, "name": c.name, "ip": c.ip})
		} else if c.name != "Navigateur" || !c.usb {
			cls = append(cls, cl{c.name, c.ip, c.usb, c.bat})
		}
	}
	s.mu.Unlock()
	s.store.mu.RLock()
	off := s.store.c.NetOff
	s.store.mu.RUnlock()
	return map[string]any{"clients": cls, "pending": wait, "usb": s.usb.status(), "lan": lanIPs(), "port": s.port,
		"name": s.name, "autostart": sysAutostarted(), "netOff": off, "adbURL": adbURL()}
}

// ---- état en direct ----

func (s *Server) setState(v map[string]any) {
	d := map[string]any{}
	s.mu.Lock()
	for k, x := range v {
		if !reflect.DeepEqual(s.state[k], x) {
			s.state[k] = x
			d[k] = x
		}
	}
	s.mu.Unlock()
	if len(d) > 0 {
		d["t"] = "st"
		s.broadcast(d)
	}
}

func (s *Server) pollFast() {
	a := sysAudio()
	s.store.mu.RLock()
	off, mix := s.store.c.NetOff, s.store.c.Mix
	s.store.mu.RUnlock()
	s.setState(map[string]any{"mix": mix, "vol": a.Vol, "muted": a.Muted, "hasMic": a.HasMic, "micMuted": a.MicMuted, "netOff": off})
}

func (s *Server) pollSlow() {
	cpu, ram := sysLoad()
	run := map[string]bool{}
	open := sysRunning()
	for _, p := range s.store.deck().Pages {
		for _, k := range p.Keys {
			if k == nil || k.Action.Type != "app" {
				continue
			}
			if n := strings.ToLower(k.Action.procName()); n != "" && open[n] || sysAppRunning(k.Action) {
				run[k.ID] = true
			}
		}
	}
	s.mu.Lock()
	s.running = run
	s.mu.Unlock()
	s.setState(map[string]any{"cpu": cpu, "ram": ram, "hw": sysHW(), "run": run})
}

func (s *Server) hasClients() bool { s.mu.Lock(); defer s.mu.Unlock(); return len(s.clients) > 0 }

// presence : PC laissé seul aussi longtemps que le délai de veille, la tablette éteint son écran. Au retour, le câble le rallume.
func (s *Server) presence(idle int) {
	n := s.store.deck().Idle * 60
	away := n > 0 && idle >= n
	if s.away && !away {
		s.usb.wakeAll()
	}
	s.away = away
	s.setState(map[string]any{"away": away})
}

func (s *Server) poll() {
	for i := 0; ; i++ {
		if i%6 == 3 {
			s.applyMix() // rattrape les applis lancées depuis
			if s.mixDirty.Swap(false) {
				s.store.update(func(*Config) {})
			}
		}
		if i%4 == 2 {
			s.presence(sysIdle())
		}
		if s.hasClients() {
			s.pollFast()
			if i%6 == 0 {
				s.pollSlow()
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// discovery répond à la tablette qui cherche le PC sur le réseau.
func (s *Server) discovery() {
	c, err := net.ListenPacket("udp4", fmt.Sprintf(":%d", defaultPort))
	if err != nil {
		log.Print("découverte réseau indisponible : ", err)
		return
	}
	b := make([]byte, 64)
	for {
		n, a, err := c.ReadFrom(b)
		if err != nil {
			time.Sleep(time.Second)
			continue
		}
		if string(b[:n]) == "SOFTDECK?" {
			c.WriteTo([]byte(fmt.Sprintf("SOFTDECK %d %s", s.port, s.store.c.ID)), a)
		}
	}
}
