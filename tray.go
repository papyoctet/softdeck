package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
)

// trayIcon dessine une petite grille 2×2 (ICO sous Windows, PNG ailleurs).
func trayIcon() []byte {
	const n = 32
	im := image.NewNRGBA(image.Rect(0, 0, n, n))
	cs := []color.NRGBA{{77, 141, 255, 255}, {47, 210, 122, 255}, {255, 176, 46, 255}, {255, 84, 104, 255}}
	for i, c := range cs {
		x0, y0 := 2+(i%2)*15, 2+(i/2)*15
		for y := 0; y < 13; y++ {
			for x := 0; x < 13; x++ {
				if (x == 0 || x == 12) && (y == 0 || y == 12) {
					continue
				}
				im.SetNRGBA(x0+x, y0+y, c)
			}
		}
	}
	var p bytes.Buffer
	png.Encode(&p, im)
	if !isWindows {
		return p.Bytes()
	}
	var o bytes.Buffer
	binary.Write(&o, binary.LittleEndian, []uint16{0, 1, 1})
	o.Write([]byte{n, n, 0, 0, 1, 0, 32, 0})
	binary.Write(&o, binary.LittleEndian, []uint32{uint32(p.Len()), 22})
	o.Write(p.Bytes())
	return o.Bytes()
}
