package main

import (
	"bytes"
	"encoding/base64"
	"image"
	_ "image/jpeg"
	"image/png"
	"net/http"
	"strings"

	"golang.org/x/image/draw"
)

// iconDataURL rogne les marges vides et réduit à 144 px : la tablette n'a que peu de mémoire.
func iconDataURL(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	if strings.Contains(string(b[:min(len(b), 512)]), "<svg") || strings.HasPrefix(string(b), "<?xml") {
		if len(b) > 200<<10 {
			return ""
		}
		return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(b)
	}
	if !strings.HasPrefix(http.DetectContentType(b), "image/") {
		return ""
	}
	im, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return ""
	}
	return encodeIcon(im)
}

func encodeIcon(im image.Image) string {
	r := im.Bounds()
	box := image.Rectangle{Min: r.Max, Max: r.Min}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if _, _, _, a := im.At(x, y).RGBA(); a > 0x1000 {
				box.Min.X, box.Min.Y = min(box.Min.X, x), min(box.Min.Y, y)
				box.Max.X, box.Max.Y = max(box.Max.X, x+1), max(box.Max.Y, y+1)
			}
		}
	}
	if box.Empty() {
		return ""
	}
	// carré centré
	n := max(box.Dx(), box.Dy())
	out := min(n, 144)
	w, h := box.Dx()*out/n, box.Dy()*out/n
	dst := image.NewNRGBA(image.Rect(0, 0, out, out))
	x, y := (out-w)/2, (out-h)/2
	draw.CatmullRom.Scale(dst, image.Rect(x, y, x+w, y+h), im, box, draw.Over, nil)
	var o bytes.Buffer
	if png.Encode(&o, dst) != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(o.Bytes())
}

func pngBytes(im image.Image) []byte {
	var o bytes.Buffer
	if png.Encode(&o, im) != nil {
		return nil
	}
	return o.Bytes()
}
