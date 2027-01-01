package main

import (
	"fmt"
	"strings"
)

// alias → nom canonique ; les noms à un caractère sont pris tels quels.
var keyAlias = map[string]string{
	"control": "ctrl", "maj": "shift", "super": "win", "cmd": "win", "windows": "win", "meta": "win",
	"echap": "esc", "escape": "esc", "entree": "enter", "entrée": "enter", "return": "enter",
	"espace": "space", "suppr": "delete", "del": "delete", "retour": "backspace",
	"gauche": "left", "droite": "right", "haut": "up", "bas": "down",
	"printscreen": "print", "impr": "print", "pgup": "pageup", "pgdn": "pagedown", "ins": "insert", "plus": "+",
}

func parseCombo(s string) ([]string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return nil, fmt.Errorf("raccourci vide")
	}
	var out []string
	for _, p := range strings.Split(s, "+") {
		p = strings.TrimSpace(p)
		if p == "" {
			return nil, fmt.Errorf("raccourci incomplet : %s", s)
		}
		if a, ok := keyAlias[p]; ok {
			p = a
		}
		out = append(out, p)
	}
	return out, nil
}
