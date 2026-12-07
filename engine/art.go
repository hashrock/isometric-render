package engine

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"math"
)

// BuiltinAsset returns the encoded file of a built-in sprite: hero (an RPG
// Maker style 3×4 sheet, PNG), slime (a strip, PNG), flame (a GIF).
func BuiltinAsset(name string) ([]byte, error) {
	var buf bytes.Buffer
	var err error
	switch name {
	case "hero":
		err = png.Encode(&buf, heroSheet())
	case "slime":
		err = png.Encode(&buf, slimeStrip())
	case "flame":
		err = gif.EncodeAll(&buf, flameGIF())
	case "cat":
		err = png.Encode(&buf, catSheet())
	default:
		return nil, fmt.Errorf("no built-in asset %q", name)
	}
	return buf.Bytes(), err
}

// BuiltinNames lists the built-in assets and their file names.
var BuiltinNames = map[string]string{"hero": "hero.png", "slime": "slime.png", "flame": "flame.gif", "cat": "cat.png"}

func rgbHex(s string) color.RGBA {
	return color.RGBA{uint8(hexByte(s[1])<<4 | hexByte(s[2])), uint8(hexByte(s[3])<<4 | hexByte(s[4])), uint8(hexByte(s[5])<<4 | hexByte(s[6])), 255}
}

func paint(img *image.RGBA, ox, oy int, pal map[byte]color.RGBA, mirror bool, rows ...string) {
	for y, row := range rows {
		for x := 0; x < len(row); x++ {
			c, ok := pal[row[x]]
			if !ok {
				continue
			}
			px := x
			if mirror {
				px = len(row) - 1 - x
			}
			img.SetRGBA(ox+px, oy+y, c)
		}
	}
}

func heroSheet() *image.RGBA {
	const fw, fh = 16, 20
	img := image.NewRGBA(image.Rect(0, 0, fw*3, fh*4))
	pal := map[byte]color.RGBA{
		'k': rgbHex("#2b2433"), 'h': rgbHex("#7a4630"), 'H': rgbHex("#a0643f"), 's': rgbHex("#f4cfa8"),
		'e': rgbHex("#2b2433"), 'c': rgbHex("#e0574f"), 'C': rgbHex("#b03c3c"), 'w': rgbHex("#ffe9a8"),
		'p': rgbHex("#3f4f7a"), 'b': rgbHex("#4a3022"), 'r': rgbHex("#f29a9a"),
	}
	heads := map[string][]string{
		"down": {
			"................",
			".....kkkkkk.....",
			"....khHhhhhk....",
			"...khHhhhhhhk...",
			"...khhhhhhhhk...",
			"...khsssssshk...",
			"...kssesssesk...",
			"...krssssssrk...",
			"....ksssssk.....",
		},
		"up": {
			"................",
			".....kkkkkk.....",
			"....khhhhhhk....",
			"...khhhhhhhhk...",
			"...khhhhhHhhk...",
			"...khhhhHhhhk...",
			"...khhhhhhhhk...",
			"...khhhhhhhhk...",
			"....khhhhhhk....",
		},
		"left": {
			"................",
			".....kkkkkk.....",
			"....kHhhhhhk....",
			"...kHhhhhhhhk...",
			"...khhhhhhhhk...",
			"...ksshhhhhhk...",
			"...kesshhhhhk...",
			"...krsssshhk....",
			"....kssssk......",
		},
	}
	bodies := map[string][]string{
		"down": {
			".....kkkkkk.....",
			"....kcccccck....",
			"...kccwccwcck...",
			"..kscccccccsk...",
			"..ksCCCCCCCsk...",
			"...kkppppppk....",
		},
		"up": {
			".....kkkkkk.....",
			"....kcccccck....",
			"...kccccccccck..",
			"..kscccccccsk...",
			"..ksCCCCCCCsk...",
			"...kkppppppk....",
		},
		"left": {
			".....kkkkk......",
			"....kccccck.....",
			"....kcccwck.....",
			"....kscccck.....",
			"....ksCCCCk.....",
			"....kpppppk.....",
		},
	}
	legs := map[string][3][]string{
		"front": {
			{"...kpp...ppk....", "...kpp....pk....", "...kbb...kbbk...", "....kk.....k...."},
			{"....kpp.ppk.....", "....kpp.ppk.....", "....kbb.bbk.....", ".....kk.kk......"},
			{"....kp...ppk....", "....kp...ppk....", "...kbbk...bbk...", "....k.....kk...."},
		},
		"side": {
			{"...kpp..ppk.....", "..kpp....ppk....", "..kbb....kbbk...", "...k......kk...."},
			{".....kpppk......", ".....kpppk......", ".....kbbbk......", "......kkk......."},
			{"....kpp.ppk.....", "....kpp..pk.....", "...kbbk.kbbk....", "....kk...kk....."},
		},
	}
	dirs := []struct {
		head, body, legs string
		mirror           bool
	}{{"down", "down", "front", false}, {"left", "left", "side", false}, {"left", "left", "side", true}, {"up", "up", "front", false}}
	for r, d := range dirs {
		for c := range 3 {
			rows := append(append(append([]string{}, heads[d.head]...), bodies[d.body]...), legs[d.legs][c]...)
			paint(img, c*fw, r*fh+(fh-len(rows)), pal, d.mirror, rows...)
		}
	}
	return img
}

func slimeStrip() *image.RGBA {
	const fw, fh, n = 16, 16, 4
	img := image.NewRGBA(image.Rect(0, 0, fw*n, fh))
	body, dark, light := rgbHex("#5fd08a"), rgbHex("#2f8f63"), rgbHex("#c8ffd8")
	out := rgbHex("#1f4f3a")
	for f := range n {
		ph := float64(f) / n * 2 * math.Pi
		h := 8.5 + 1.8*math.Sin(ph)
		w := 6.5 - 0.9*math.Sin(ph)
		for y := range fh {
			for x := range fw {
				dx := (float64(x) + 0.5 - fw/2) / w
				dy := (float64(fh) - float64(y) - 0.5) / h
				if dy < 0 {
					continue
				}
				r := dx*dx + dy*dy*1.0
				if dy < 0.25 {
					r = dx * dx // flat bottom
				}
				if r > 1 {
					continue
				}
				c := body
				switch {
				case r > 0.78:
					c = out
				case dy < 0.3:
					c = dark
				case dx < -0.2 && dy > 0.6 && dy < 0.85:
					c = light
				}
				img.SetRGBA(f*fw+x, y, c)
			}
		}
		// eyes
		ey := int(float64(fh) - h*0.5)
		for _, ex := range []int{6, 9} {
			img.SetRGBA(f*fw+ex, ey, out)
			img.SetRGBA(f*fw+ex, ey-1, out)
		}
	}
	return img
}

func flameGIF() *gif.GIF {
	const w, h, n = 14, 20, 6
	pal := color.Palette{color.RGBA{}, rgbHex("#fff6c2"), rgbHex("#ffd34d"), rgbHex("#ff9a2e"), rgbHex("#e8492a"), rgbHex("#6b3b22"), rgbHex("#3e2416")}
	g := &gif.GIF{Config: image.Config{ColorModel: pal, Width: w, Height: h}, LoopCount: 0}
	for f := range n {
		img := image.NewPaletted(image.Rect(0, 0, w, h), pal)
		// logs
		for x := 1; x < w-1; x++ {
			img.SetColorIndex(x, h-2, 5)
			img.SetColorIndex(x, h-1, 6)
		}
		ph := float64(f) / n * 2 * math.Pi
		for y := range h - 2 {
			fy := float64(h-3-y) / float64(h-4) // 0 at base, 1 at tip
			sway := math.Sin(ph+fy*3) * fy * 1.6
			width := (1 - fy) * 5.5 * (0.85 + 0.15*math.Sin(ph*2+fy*7))
			for x := range w {
				dx := math.Abs(float64(x) + 0.5 - (w/2 + sway))
				if dx > width {
					continue
				}
				t := dx/max(width, 0.01)*0.6 + fy*0.7
				idx := uint8(1)
				switch {
				case t > 0.95:
					idx = 4
				case t > 0.7:
					idx = 3
				case t > 0.4:
					idx = 2
				}
				img.SetColorIndex(x, y, idx)
			}
		}
		g.Image = append(g.Image, img)
		g.Delay = append(g.Delay, 9)
		g.Disposal = append(g.Disposal, gif.DisposalBackground)
	}
	return g
}
