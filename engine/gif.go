package engine

import (
	"image"
	"image/color"
	"image/gif"
	"io"
	"math"
	"sort"
)

// Anim is what an animation export needs besides the bake: the view, the
// characters and the frames' times.
type Anim struct {
	Env      Env
	Cam      Camera
	Opts     RenderOpts // size, supersampling, outline, weather; Time is the start
	Entities []Entity
	Sprites  map[string]*SpriteDef
	Frames   int
	FPS      float64
}

// AnimFrames renders the frames of a, lit by the bake L, lm. progress, if
// not nil, hears after each frame.
func AnimFrames(L *Lighter, lm *Lightmap, a Anim, progress func(done, total int)) []*image.RGBA {
	n := max(a.Frames, 1)
	out := make([]*image.RGBA, n)
	for i := range n {
		o := a.Opts
		o.Time = a.Opts.Time + float64(i)/a.FPS
		if o.Lights == nil {
			o.Lights = L.Sources()
		}
		fr := Render(L.W, lm, a.Env, a.Cam, o)
		img := image.NewRGBA(fr.Img.Bounds())
		copy(img.Pix, fr.Img.Pix)
		Composite(img, fr, L, a.Entities, a.Sprites, o.Time)
		out[i] = img
		if progress != nil {
			progress(i+1, n)
		}
	}
	return out
}

// WriteGIF writes frames as a looping GIF at fps, with one palette of 256
// colors for all of them (made by median cut) so that still parts do not
// flicker, and a fixed ordered dither against banding.
func WriteGIF(w io.Writer, frames []*image.RGBA, fps float64) error {
	pal := MedianCut(frames, 256)
	lut := nearestLUT(pal)
	delay := max(int(math.Round(100/fps)), 2)
	g := &gif.GIF{LoopCount: 0}
	for _, f := range frames {
		b := f.Bounds()
		p := image.NewPaletted(b, pal)
		parallelRows(b.Dy(), func(y0, y1 int) {
			for y := y0; y < y1; y++ {
				for x := range b.Dx() {
					o := f.PixOffset(x+b.Min.X, y+b.Min.Y)
					d := gifDither[y&3][x&3]
					r := clampByte(int(f.Pix[o]) + d)
					gg := clampByte(int(f.Pix[o+1]) + d)
					bb := clampByte(int(f.Pix[o+2]) + d)
					p.Pix[y*p.Stride+x] = lut[int(r>>2)<<12|int(gg>>2)<<6|int(bb>>2)]
				}
			}
		})
		g.Image = append(g.Image, p)
		g.Delay = append(g.Delay, delay)
	}
	return gif.EncodeAll(w, g)
}

// gifDither is a 4×4 ordered dither, in color steps.
var gifDither = [4][4]int{{-6, 2, -4, 4}, {6, -2, 8, 0}, {-3, 5, -5, 3}, {9, 1, 7, -1}}

func clampByte(v int) uint8 { return uint8(min(max(v, 0), 255)) }

// MedianCut picks n colors for the pixels of imgs.
func MedianCut(imgs []*image.RGBA, n int) color.Palette {
	var px [][3]uint8
	total := 0
	for _, im := range imgs {
		total += len(im.Pix) / 4
	}
	step := max(total/300000, 1)
	k := 0
	for _, im := range imgs {
		for i := 0; i < len(im.Pix); i += 4 {
			if k++; k%step == 0 {
				px = append(px, [3]uint8{im.Pix[i], im.Pix[i+1], im.Pix[i+2]})
			}
		}
	}
	boxes := [][][3]uint8{px}
	for len(boxes) < n {
		// split the box with the widest channel range, weighted by its size
		bi, bc, best := -1, 0, -1.0
		for i, b := range boxes {
			if len(b) < 2 {
				continue
			}
			for c := range 3 {
				lo, hi := uint8(255), uint8(0)
				for _, p := range b {
					lo, hi = min(lo, p[c]), max(hi, p[c])
				}
				score := float64(hi-lo) * math.Sqrt(float64(len(b)))
				if hi > lo && score > best {
					bi, bc, best = i, c, score
				}
			}
		}
		if bi < 0 {
			break
		}
		b := boxes[bi]
		sort.Slice(b, func(i, j int) bool { return b[i][bc] < b[j][bc] })
		m := len(b) / 2
		boxes[bi] = b[:m]
		boxes = append(boxes, b[m:])
	}
	pal := make(color.Palette, 0, n)
	for _, b := range boxes {
		if len(b) == 0 {
			continue
		}
		var s [3]int
		for _, p := range b {
			s[0], s[1], s[2] = s[0]+int(p[0]), s[1]+int(p[1]), s[2]+int(p[2])
		}
		pal = append(pal, color.RGBA{uint8(s[0] / len(b)), uint8(s[1] / len(b)), uint8(s[2] / len(b)), 255})
	}
	if len(pal) == 0 {
		pal = append(pal, color.RGBA{0, 0, 0, 255})
	}
	return pal
}

// nearestLUT maps 6-bit-per-channel colors to their nearest palette entry.
func nearestLUT(pal color.Palette) []uint8 {
	cols := make([][3]int, len(pal))
	for i, c := range pal {
		r := c.(color.RGBA)
		cols[i] = [3]int{int(r.R), int(r.G), int(r.B)}
	}
	lut := make([]uint8, 1<<18)
	parallelRows(64, func(r0, r1 int) {
		for r := r0; r < r1; r++ {
			for g := range 64 {
				for b := range 64 {
					R, G, B := r<<2|2, g<<2|2, b<<2|2
					bi, bd := 0, math.MaxInt
					for i, c := range cols {
						dr, dg, db := R-c[0], G-c[1], B-c[2]
						if d := 3*dr*dr + 4*dg*dg + 2*db*db; d < bd {
							bi, bd = i, d
						}
					}
					lut[r<<12|g<<6|b] = uint8(bi)
				}
			}
		}
	})
	return lut
}
