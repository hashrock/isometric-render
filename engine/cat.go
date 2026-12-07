package engine

import (
	"image"
	"image/color"
	"math"
)

// The black cat: a small voxel model (voxels an eighth of a cell), drawn
// into a sprite sheet in the "dir8" layout: 8 rows, one per screen
// heading (row r faces r×45° on the screen, 0 right, 90 down), and 5
// columns: standing, then a walk cycle of 4.

const (
	catVox    = 1.0 / 8 // a voxel, in cells
	catPPU    = 24      // art pixels per cell height
	catW      = 76      // frame size, art pixels
	catH      = 88
	catFootY  = 20 // the feet, art pixels above the frame's bottom
	catFrames = 5
	// the model's grid: x along the body (tail -x, head +x), y across, z up
	catNX, catNY, catNZ = 22, 10, 18
	catOX, catOY        = 4, 2 // grid index of model x 0, y 0
)

var catColors = [...]color.RGBA{
	1: {0x34, 0x30, 0x3d, 255}, // fur
	2: {0xd8, 0xe8, 0x6a, 255}, // eyes
	3: {0xe0, 0x8a, 0x9c, 255}, // nose, inner ears
}

type catModel [catNX][catNY][catNZ]uint8

func (m *catModel) set(x, y, z int, c uint8) {
	x, y = x+catOX, y+catOY
	if x >= 0 && y >= 0 && z >= 0 && x < catNX && y < catNY && z < catNZ {
		m[x][y][z] = c
	}
}

func (m *catModel) box(x0, y0, z0, x1, y1, z1 int, c uint8) {
	for x := x0; x <= x1; x++ {
		for y := y0; y <= y1; y++ {
			for z := z0; z <= z1; z++ {
				m.set(x, y, z, c)
			}
		}
	}
}

// newCat builds the cat facing +x at walk frame f (0 standing, 1..4 walking).
func newCat(f int) *catModel {
	m := &catModel{}
	// body, its upper long edges rounded
	m.box(0, 0, 4, 10, 5, 8, 1)
	for x := 0; x <= 10; x++ {
		m.set(x, 0, 8, 0)
		m.set(x, 5, 8, 0)
	}
	// legs: diagonal pairs step together
	step := [...]int{0, 1, 0, -1, 0}[f]
	lift := [...][2]bool{{}, {}, {true, false}, {}, {false, true}}[f]
	for i, l := range [...]struct{ x, y, pair int }{{8, 0, 0}, {1, 4, 0}, {8, 4, 1}, {1, 0, 1}} {
		_ = i
		dx := step
		if l.pair == 1 {
			dx = -step
		}
		z0 := 0
		if lift[l.pair] {
			z0 = 1
		}
		m.box(l.x+dx, l.y, z0, l.x+dx+1, l.y+1, 3, 1)
	}
	// head, its corners rounded
	m.box(10, -1, 6, 15, 6, 12, 1)
	for _, y := range []int{-1, 6} {
		for _, z := range []int{6, 12} {
			for x := 10; x <= 15; x++ {
				m.set(x, y, z, 0)
			}
		}
	}
	// muzzle and nose
	m.box(16, 1, 7, 16, 4, 8, 1)
	m.box(16, 2, 8, 16, 3, 8, 3)
	// eyes
	m.box(15, 0, 9, 15, 1, 10, 2)
	m.box(15, 4, 9, 15, 5, 10, 2)
	// ears: pointed, pink inside
	for _, e := range [][3]int{{-1, 0, 1}, {6, 5, -1}} {
		y0, y1, in := e[0], e[1], e[2]
		m.box(11, min(y0, y0+2*in), 13, 12, max(y0, y0+2*in), 13, 1)
		m.box(11, min(y0, y1), 14, 12, max(y0, y1), 14, 1)
		m.box(11, y0, 15, 12, y0, 15, 1)
		m.set(12, y1, 13, 3)
	}
	// tail: up from the back, curling forward, swaying as it walks
	sway := [...]int{0, 1, 0, -1, 0}[f]
	m.box(-1, 2, 7, -1, 3, 8, 1)
	m.box(-2, 2, 8, -2, 3, 10, 1)
	m.box(-2, 2+sway, 11, -2, 3+sway, 13, 1)
	m.box(-1, 2+sway, 14, 0, 3+sway, 14, 1)
	return m
}

// trace casts a ray through the model from o along d (model voxel units)
// and returns the color index hit and the face's normal axis and sign.
func (m *catModel) trace(o, d Vec3) (uint8, int, float64) {
	p := [3]float64{o.X + catOX, o.Y + catOY, o.Z}
	dir := [3]float64{d.X, d.Y, d.Z}
	n := [3]int{catNX, catNY, catNZ}
	// enter the grid's box
	t0, t1 := 0.0, math.Inf(1)
	for a := range 3 {
		if math.Abs(dir[a]) < 1e-12 {
			if p[a] < 0 || p[a] > float64(n[a]) {
				return 0, 0, 0
			}
			continue
		}
		ta, tb := (0-p[a])/dir[a], (float64(n[a])-p[a])/dir[a]
		if ta > tb {
			ta, tb = tb, ta
		}
		t0, t1 = math.Max(t0, ta), math.Min(t1, tb)
	}
	if t0 >= t1 {
		return 0, 0, 0
	}
	var c [3]int
	var step [3]int
	var next, delta [3]float64
	for a := range 3 {
		q := p[a] + dir[a]*(t0+1e-7)
		c[a] = min(max(int(math.Floor(q)), 0), n[a]-1)
		switch {
		case dir[a] > 0:
			step[a], next[a], delta[a] = 1, (float64(c[a]+1)-p[a])/dir[a], 1/dir[a]
		case dir[a] < 0:
			step[a], next[a], delta[a] = -1, (float64(c[a])-p[a])/dir[a], -1/dir[a]
		default:
			next[a], delta[a] = math.Inf(1), math.Inf(1)
		}
	}
	axis := 0
	// the entry face
	for a := range 3 {
		if math.Abs(dir[a]) > 1e-12 {
			ta := (0 - p[a]) / dir[a]
			if dir[a] < 0 {
				ta = (float64(n[a]) - p[a]) / dir[a]
			}
			if math.Abs(ta-t0) < 1e-9 {
				axis = a
			}
		}
	}
	for range 200 {
		if v := m[c[0]][c[1]][c[2]]; v != 0 {
			return v, axis, -float64(step[axis])
		}
		axis = 0
		if next[1] < next[axis] {
			axis = 1
		}
		if next[2] < next[axis] {
			axis = 2
		}
		c[axis] += step[axis]
		if c[axis] < 0 || c[axis] >= n[axis] {
			return 0, 0, 0
		}
		next[axis] += delta[axis]
	}
	return 0, 0, 0
}

// catDef is the black cat's sprite, at the old scale (Upgrade halves PPU).
func catDef() SpriteDef {
	return SpriteDef{Name: "cat", Src: "builtin:cat", Layout: "dir8", FPS: 8, PPU: catPPU * Scale, FootY: catFootY}
}

// catSheet draws the cat's sprite sheet.
func catSheet() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, catW*catFrames, catH*8))
	models := make([]*catModel, catFrames)
	for f := range models {
		models[f] = newCat(f)
	}
	s := catPPU / K                // art pixels per cell, along a screen axis's half tile
	dw := Vec3{1, 1, 1 / K}.Norm() // toward the viewer, camera angle 0
	const ss = 4
	for r := range 8 {
		phi := float64(r*45-45) * math.Pi / 180
		c, sn := math.Cos(phi), math.Sin(phi)
		// world to model: undo the heading, center the body on the feet
		toModel := func(v Vec3) Vec3 {
			return Vec3{(c*v.X + sn*v.Y) / catVox, (-sn*v.X + c*v.Y) / catVox, v.Z / catVox}
		}
		d := toModel(dw.Mul(-1))
		for f, m := range models {
			for py := range catH {
				for px := range catW {
					var acc Vec3
					cov := 0.0
					for j := range ss {
						for i := range ss {
							// the ground point seen at this sample
							a := (float64(px) + (float64(i)+0.5)/ss - catW/2) / s
							b := (float64(py) + (float64(j)+0.5)/ss - (catH - catFootY)) / (s / 2)
							g := Vec3{(a + b) / 2, (b - a) / 2, 0}
							o := toModel(g.Add(dw.Mul(4))).Add(Vec3{7.5, 3, 0})
							v, axis, sign := m.trace(o, d)
							if v == 0 {
								continue
							}
							shade := 1.2 // the sheen on its back
							if axis != 2 {
								// the model normal, back in the world
								nx, ny := 0.0, 0.0
								if axis == 0 {
									nx = sign
								} else {
									ny = sign
								}
								wx, wy := c*nx-sn*ny, sn*nx+c*ny
								shade = 0.69 + 0.09*(wy-wx)
							} else if sign < 0 {
								shade = 0.4
							}
							col := catColors[v]
							if v == 2 {
								shade = 1 // eyes shine
							}
							acc = acc.Add(Vec3{srgbToLinear(float64(col.R) / 255), srgbToLinear(float64(col.G) / 255), srgbToLinear(float64(col.B) / 255)}.Mul(shade))
							cov++
						}
					}
					if cov == 0 {
						continue
					}
					a := cov / (ss * ss)
					acc = acc.Mul(1 / cov)
					to8 := func(x float64) uint8 { return uint8(math.Round(linearToSRGB(x) * 255 * a)) }
					img.SetRGBA(f*catW+px, r*catH+py, color.RGBA{to8(acc.X), to8(acc.Y), to8(acc.Z), uint8(math.Round(a * 255))})
				}
			}
		}
	}
	return img
}
