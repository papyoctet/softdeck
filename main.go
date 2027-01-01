package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"fyne.io/systray"
)

const isWindows = runtime.GOOS == "windows"

func main() {
	port := flag.Int("port", defaultPort, "port d'écoute")
	dir := flag.String("data", "", "dossier des réglages")
	quiet := flag.Bool("quiet", false, "ne pas ouvrir l'éditeur au lancement")
	noTray := flag.Bool("no-tray", false, "sans icône près de l'horloge")
	noUSB := flag.Bool("no-usb", false, "sans liaison USB")
	install := flag.Bool("install", false, "Linux : installer pour cet utilisateur et lancer")
	flag.Parse()
	loadSessionEnv()
	if *install {
		p, err := sysInstall()
		if err != nil {
			fatal("Installation impossible : " + err.Error())
		}
		fmt.Println("SoftDeck est installé dans " + p + " et démarre avec ta session.")
		fmt.Printf("Éditeur : http://localhost:%d/edit\n", *port)
		time.Sleep(time.Second)
		openURL(fmt.Sprintf("http://localhost:%d/edit", *port))
		return
	}

	edit := fmt.Sprintf("http://localhost:%d/edit", *port)
	ln, err := net.Listen("tcp4", fmt.Sprintf(":%d", *port))
	if err != nil {
		// Déjà lancé : on montre simplement l'éditeur.
		cl := http.Client{Timeout: 2 * time.Second}
		if r, e := cl.Get(fmt.Sprintf("http://127.0.0.1:%d/ping", *port)); e == nil {
			b, _ := io.ReadAll(io.LimitReader(r.Body, 64))
			r.Body.Close()
			if len(b) > 8 && string(b[:8]) == "SOFTDECK" {
				openURL(edit)
				return
			}
		}
		fatal(fmt.Sprintf("Le port %d est déjà pris par un autre programme.\n%v", *port, err))
	}
	st, err := openStore(*dir)
	if err != nil {
		fatal("Réglages illisibles : " + err.Error())
	}
	if f, err := os.Create(filepath.Join(st.dir, "softdeck.log")); err == nil {
		log.SetOutput(io.MultiWriter(f, os.Stderr))
	}
	sysInit(st.dir)
	s := newServer(st, *port)
	go func() { appList(false); s.refreshDeck() }()
	go s.poll()
	go s.mediaLoop()
	go s.discovery()
	if !*noUSB {
		go s.usb.loop()
	}
	srv := &http.Server{Handler: s.handler(), ReadHeaderTimeout: 5 * time.Second}
	if *noTray {
		if !*quiet {
			openURL(edit)
		}
		log.Fatal(srv.Serve(ln))
	}
	go func() { log.Fatal(srv.Serve(ln)) }()
	systray.Run(func() {
		systray.SetIcon(trayIcon())
		systray.SetTitle("SoftDeck")
		systray.SetTooltip("SoftDeck")
		mEdit := systray.AddMenuItem("Régler mes touches", "")
		mNet := systray.AddMenuItem("Rétablir le réseau (mode avion)", "")
		systray.AddSeparator()
		mQuit := systray.AddMenuItem("Quitter", "")
		if !*quiet {
			openURL(edit)
		}
		go func() {
			for {
				select {
				case <-mEdit.ClickedCh:
					openURL(edit)
				case <-mNet.ClickedCh:
					st.mu.RLock()
					off := st.c.NetOff
					st.mu.RUnlock()
					if off {
						if err := s.airplane(true); err != nil {
							log.Print(err)
						}
					}
				case <-mQuit.ClickedCh:
					systray.Quit()
				}
			}
		}()
	}, func() {})
}

func fatal(m string) {
	sysAlert(m)
	fmt.Fprintln(os.Stderr, m)
	os.Exit(1)
}
