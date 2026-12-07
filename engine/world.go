package engine

// Face directions of a block.
const (
	FacePX = iota // +X east
	FaceNX        // -X west
	FacePY        // +Y south
	FaceNY        // -Y north
	FacePZ        // +Z top
	FaceNZ        // -Z bottom
)

// FaceNormal is the outward normal of each face.
var FaceNormal = [6]Vec3{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}}

// FaceStep is the integer offset to the neighbor across each face.
var FaceStep = [6][3]int{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}}

// faceFrame gives, for each face, its origin corner (relative to the block's
// min corner) and its U and V axes: a point of the face is O + u*U + v*V
// with u, v in [0,1]. Side faces have V pointing down, so v=0 is their top.
var faceFrame = [6][3]Vec3{
	{{1, 0, 1}, {0, 1, 0}, {0, 0, -1}},
	{{0, 1, 1}, {0, -1, 0}, {0, 0, -1}},
	{{1, 1, 1}, {-1, 0, 0}, {0, 0, -1}},
	{{0, 0, 1}, {1, 0, 0}, {0, 0, -1}},
	{{0, 0, 1}, {1, 0, 0}, {0, 1, 0}},
	{{0, 1, 0}, {1, 0, 0}, {0, -1, 0}},
}

func faceTexKind(f int) int {
	switch f {
	case FacePZ:
		return texTop
	case FaceNZ:
		return texBottom
	}
	return texSide
}

// FacePoint returns the world point at face uv of block (x,y,z).
func FacePoint(x, y, z, f int, u, v float64) Vec3 {
	fr := faceFrame[f]
	return Vec3{float64(x), float64(y), float64(z)}.Add(fr[0]).Add(fr[1].Mul(u)).Add(fr[2].Mul(v))
}

// World is a dense grid of blocks.
type World struct {
	W, D, H int     // size along X, Y, Z
	Vox     []uint8 // palette index per cell; 0 is air
	Palette []BlockType
}

func NewWorld(w, d, h int) *World {
	pal := DefaultPalette()
	PrepPalette(pal)
	return &World{W: w, D: d, H: h, Vox: make([]uint8, w*d*h), Palette: pal}
}

func (w *World) In(x, y, z int) bool {
	return x >= 0 && y >= 0 && z >= 0 && x < w.W && y < w.D && z < w.H
}

func (w *World) idx(x, y, z int) int { return (z*w.D+y)*w.W + x }

func (w *World) Get(x, y, z int) uint8 {
	if !w.In(x, y, z) {
		return 0
	}
	return w.Vox[w.idx(x, y, z)]
}

func (w *World) Set(x, y, z int, b uint8) {
	if w.In(x, y, z) {
		w.Vox[w.idx(x, y, z)] = b
	}
}

func (w *World) Solid(x, y, z int) bool { return w.Get(x, y, z) != 0 }

// Fill sets every cell of the box between two corners (inclusive).
func (w *World) Fill(x0, y0, z0, x1, y1, z1 int, b uint8) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	for z := z0; z <= z1; z++ {
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				w.Set(x, y, z, b)
			}
		}
	}
}

// Height returns the z of the top of the highest block at x, y (0 if none).
func (w *World) Height(x, y int) int {
	for z := w.H - 1; z >= 0; z-- {
		if w.Solid(x, y, z) {
			return z + 1
		}
	}
	return 0
}

// Count returns the number of solid blocks.
func (w *World) Count() int {
	n := 0
	for _, v := range w.Vox {
		if v != 0 {
			n++
		}
	}
	return n
}

// Exposed reports whether face f of a solid block is open to air.
func (w *World) Exposed(x, y, z, f int) bool {
	s := FaceStep[f]
	return !w.Solid(x+s[0], y+s[1], z+s[2])
}

// Clone returns a deep copy of the voxel data (palette shared).
func (w *World) Clone() *World {
	c := *w
	c.Vox = append([]uint8(nil), w.Vox...)
	return &c
}

// Block returns the type of a palette index, or nil for air/unknown.
func (w *World) Block(b uint8) *BlockType {
	if b == 0 || int(b) >= len(w.Palette) {
		return nil
	}
	return &w.Palette[b]
}

// Raycast walks the grid from o along unit d up to maxT (Amanatides & Woo)
// and returns the first solid cell hit. skip, if in bounds, is a cell that
// never counts as a hit (the light's own block).
func (w *World) Raycast(o, d Vec3, maxT float64, skip [3]int) (hit bool, t float64, cell [3]int, face int) {
	// clip to the grid box
	t0, t1 := 0.0, maxT
	entry := -1
	for a := range 3 {
		var oa, da, hi float64
		switch a {
		case 0:
			oa, da, hi = o.X, d.X, float64(w.W)
		case 1:
			oa, da, hi = o.Y, d.Y, float64(w.D)
		default:
			oa, da, hi = o.Z, d.Z, float64(w.H)
		}
		if da == 0 {
			if oa < 0 || oa > hi {
				return false, 0, cell, 0
			}
			continue
		}
		ta, tb := (0-oa)/da, (hi-oa)/da
		if ta > tb {
			ta, tb = tb, ta
		}
		if ta > t0 {
			t0, entry = ta, a
		}
		t1 = min(t1, tb)
		if t0 > t1 {
			return false, 0, cell, 0
		}
	}
	p := o.Add(d.Mul(t0 + 1e-7))
	x, y, z := int(floor(p.X)), int(floor(p.Y)), int(floor(p.Z))
	x, y, z = min(max(x, 0), w.W-1), min(max(y, 0), w.D-1), min(max(z, 0), w.H-1)
	stepX, stepY, stepZ := sign(d.X), sign(d.Y), sign(d.Z)
	tMaxX, tDX := boundary(p.X, d.X, x), invAbs(d.X)
	tMaxY, tDY := boundary(p.Y, d.Y, y), invAbs(d.Y)
	tMaxZ, tDZ := boundary(p.Z, d.Z, z), invAbs(d.Z)
	tc := t0
	face = -1
	if entry >= 0 {
		face = faceFrom(entry, [3]int{stepX, stepY, stepZ}[entry])
	}
	for {
		if v := w.Vox[(z*w.D+y)*w.W+x]; v != 0 && !(x == skip[0] && y == skip[1] && z == skip[2]) {
			return true, tc, [3]int{x, y, z}, face
		}
		if tMaxX < tMaxY && tMaxX < tMaxZ {
			x += stepX
			tc = t0 + tMaxX
			tMaxX += tDX
			face = faceFrom(0, stepX)
		} else if tMaxY < tMaxZ {
			y += stepY
			tc = t0 + tMaxY
			tMaxY += tDY
			face = faceFrom(1, stepY)
		} else {
			z += stepZ
			tc = t0 + tMaxZ
			tMaxZ += tDZ
			face = faceFrom(2, stepZ)
		}
		if tc > t1 || x < 0 || y < 0 || z < 0 || x >= w.W || y >= w.D || z >= w.H {
			return false, 0, cell, 0
		}
	}
}

// faceFrom is the face of the entered cell that the ray came through.
func faceFrom(axis, step int) int {
	if step > 0 {
		return axis*2 + 1 // entered through the negative face
	}
	return axis * 2
}

func floor(x float64) float64 {
	i := float64(int(x))
	if i > x {
		return i - 1
	}
	return i
}

func sign(x float64) int {
	switch {
	case x > 0:
		return 1
	case x < 0:
		return -1
	}
	return 0
}

func invAbs(x float64) float64 {
	if x == 0 {
		return 1e30
	}
	if x < 0 {
		return -1 / x
	}
	return 1 / x
}

func boundary(p, d float64, c int) float64 {
	switch {
	case d > 0:
		return (float64(c+1) - p) / d
	case d < 0:
		return (float64(c) - p) / d
	}
	return 1e30
}
