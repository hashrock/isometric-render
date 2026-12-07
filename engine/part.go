package engine

import "math"

// Parts are components: a palette entry whose shape is a Sub×Sub×Sub grid
// of materials (other, plain palette entries). Every cell holding the
// part's index is an instance of it, so editing the part changes them all.

// Sub is the number of sub-voxels along each side of a part.
const Sub = 4

// SubIndex returns the index of sub-voxel sx, sy, sz in a part.
func SubIndex(sx, sy, sz int) int { return sx + sy*Sub + sz*Sub*Sub }

// SubCoords is the inverse of SubIndex.
func SubCoords(i int) (sx, sy, sz int) { return i % Sub, i / Sub % Sub, i / (Sub * Sub) }

// IsPart reports whether the entry is a part.
func (b *BlockType) IsPart() bool { return len(b.Part) == Sub*Sub*Sub }

// prepPart computes which faces of each sub-voxel show: those not against
// another sub-voxel of the part (the part's outside always counts as open,
// since instances sit among anything).
func (b *BlockType) prepPart() {
	b.partFaces = 0
	for i := range b.Part {
		b.partMask[i], b.partPrefix[i] = 0, uint16(b.partFaces)
		if b.Part[i] == 0 {
			continue
		}
		sx, sy, sz := SubCoords(i)
		for f := range 6 {
			st := FaceStep[f]
			nx, ny, nz := sx+st[0], sy+st[1], sz+st[2]
			if nx >= 0 && ny >= 0 && nz >= 0 && nx < Sub && ny < Sub && nz < Sub && b.Part[SubIndex(nx, ny, nz)] != 0 {
				continue
			}
			b.partMask[i] |= 1 << f
			b.partFaces++
		}
	}
}

// PartMask returns the open faces of sub-voxel i and how many open faces
// the sub-voxels before it have.
func (b *BlockType) PartMask(i int) (mask uint8, prefix uint16) {
	return b.partMask[i], b.partPrefix[i]
}

// UpdatePart recomputes a part after its sub-voxels changed.
func (w *World) UpdatePart(id ID) {
	if bt := w.Block(id); bt != nil && bt.IsPart() {
		bt.prepPart()
	}
}

// Opaque reports whether a cell is a whole solid block (parts are not).
func (w *World) Opaque(x, y, z int) bool {
	v := w.Get(x, y, z)
	return v != 0 && !(int(v) < len(w.Palette) && w.Palette[v].IsPart())
}

// FineGet returns the material at fine coordinates (Sub per block).
func (w *World) FineGet(fx, fy, fz int) ID {
	x, y, z := floorDiv(fx, Sub), floorDiv(fy, Sub), floorDiv(fz, Sub)
	v := w.Get(x, y, z)
	if v == 0 || int(v) >= len(w.Palette) || !w.Palette[v].IsPart() {
		return v
	}
	return ID(w.Palette[v].Part[SubIndex(fx-x*Sub, fy-y*Sub, fz-z*Sub)])
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// Hit is what a ray found.
type Hit struct {
	Hit  bool
	T    float64
	Cell [3]int
	Sub  int // voxel of a part or of a block with relief, or -1
	// Face is the face of the cell (or the part's voxel) the ray entered
	// through; for a block with relief, the block face the voxel hit
	// belongs to (its own if that face shows, else the nearest one that
	// does), and VFace the voxel's own face.
	Face, VFace int
	ID          ID   // the material hit
	K           int  // frame of an animated part
	Relief      bool // a voxel of a block with relief (Sub, VFace) rather than of a part
}

// Trace walks the grid from o along unit d up to maxT, into parts, and
// returns the first solid it meets. skip, if in bounds, is a cell whose
// Scale×Scale×Scale box (aligned) never counts: a light's own lamp.
func (w *World) Trace(o, d Vec3, maxT float64, skip [3]int) Hit {
	return w.TraceAt(o, d, maxT, skip, 0)
}

// TraceAt is Trace at time t, for animated parts.
func (w *World) TraceAt(o, d Vec3, maxT float64, skip [3]int, t float64) Hit {
	t0, t1 := 0.0, maxT
	entry := -1
	for a := range 3 {
		oa, da, hi := comp(o, a), comp(d, a), float64([3]int{w.W, w.D, w.H}[a])
		if da == 0 {
			if oa < 0 || oa > hi {
				return Hit{}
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
			return Hit{}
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
	face := -1
	if entry >= 0 {
		face = faceFrom(entry, [3]int{stepX, stepY, stepZ}[entry])
	}
	for {
		if v := w.Vox[(z*w.D+y)*w.W+x]; v != 0 && !(x/Scale == skip[0]>>1 && y/Scale == skip[1]>>1 && z/Scale == skip[2]>>1) {
			if int(v) >= len(w.Palette) {
				return Hit{Hit: true, T: tc, Cell: [3]int{x, y, z}, Sub: -1, Face: face, VFace: face, ID: v}
			}
			b := &w.Palette[v]
			if b.IsPart() {
				k := w.FrameAt(v, t)
				if h := w.traceFine(&w.Palette[w.FrameOf(v, k)], o, d, tc, face, x, y, z); h.Hit {
					h.K = k
					return h
				}
			} else if b.relief {
				if h := w.traceFine(b, o, d, tc, face, x, y, z); h.Hit {
					h.Face, h.Relief = w.blockFace(x, y, z, h.VFace, o.Add(d.Mul(h.T))), true
					return h
				}
			} else {
				return Hit{Hit: true, T: tc, Cell: [3]int{x, y, z}, Sub: -1, Face: face, VFace: face, ID: v}
			}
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
			return Hit{}
		}
	}
}

// blockFace returns the face of block x, y, z that a voxel face f at p
// belongs to: f if it shows, else the showing face nearest to p.
func (w *World) blockFace(x, y, z, f int, p Vec3) int {
	if f >= 0 && w.Exposed(x, y, z, f) {
		return f
	}
	lp := p.Sub(Vec3{float64(x), float64(y), float64(z)})
	best, bd := f, math.Inf(1)
	if best < 0 {
		best = FacePZ // the ray started inside
	}
	for g := range 6 {
		if w.Exposed(x, y, z, g) {
			if d := planeDist(lp, g); d < bd {
				best, bd = g, d
			}
		}
	}
	return best
}

// planeDist is how far lp (in a unit cell) lies inside the cell's face f.
func planeDist(lp Vec3, f int) float64 {
	switch f {
	case FacePX:
		return 1 - lp.X
	case FaceNX:
		return lp.X
	case FacePY:
		return 1 - lp.Y
	case FaceNY:
		return lp.Y
	case FacePZ:
		return 1 - lp.Z
	}
	return lp.Z
}

// traceFine walks the voxels of a cell entered at ray time tc through
// face: a part's, or a block with relief's.
func (w *World) traceFine(b *BlockType, o, d Vec3, tc float64, face, cx, cy, cz int) Hit {
	base := Vec3{float64(cx), float64(cy), float64(cz)}
	// in sub-voxel units from the cell's corner
	p := o.Add(d.Mul(tc)).Sub(base).Mul(Sub)
	clampS := func(v float64) int { return min(max(int(floor(v)), 0), Sub-1) }
	x, y, z := clampS(p.X), clampS(p.Y), clampS(p.Z)
	if tc == 0 {
		// the ray starts inside this cell
		x, y, z = clampS(p.X), clampS(p.Y), clampS(p.Z)
	}
	stepX, stepY, stepZ := sign(d.X), sign(d.Y), sign(d.Z)
	tMaxX, tDX := boundary(p.X, d.X, x), invAbs(d.X)
	tMaxY, tDY := boundary(p.Y, d.Y, y), invAbs(d.Y)
	tMaxZ, tDZ := boundary(p.Z, d.Z, z), invAbs(d.Z)
	ts := 0.0
	part := b.IsPart()
	open := uint8(0)
	if !part {
		for f := range 6 {
			if w.Exposed(cx, cy, cz, f) {
				open |= 1 << f
			}
		}
	}
	for range 3 * Sub {
		i := SubIndex(x, y, z)
		if part {
			if m := b.Part[i]; m != 0 {
				return Hit{Hit: true, T: tc + ts/Sub, Cell: [3]int{cx, cy, cz}, Sub: i, Face: face, VFace: face, ID: ID(m)}
			}
		} else if b.SolidAt(cx*Sub+x, cy*Sub+y, cz*Sub+z, open) {
			return Hit{Hit: true, T: tc + ts/Sub, Cell: [3]int{cx, cy, cz}, Sub: i, Face: face, VFace: face, ID: ID(b.id)}
		}
		if tMaxX < tMaxY && tMaxX < tMaxZ {
			x += stepX
			ts = tMaxX
			tMaxX += tDX
			face = faceFrom(0, stepX)
		} else if tMaxY < tMaxZ {
			y += stepY
			ts = tMaxY
			tMaxY += tDY
			face = faceFrom(1, stepY)
		} else {
			z += stepZ
			ts = tMaxZ
			tMaxZ += tDZ
			face = faceFrom(2, stepZ)
		}
		if x < 0 || y < 0 || z < 0 || x >= Sub || y >= Sub || z >= Sub {
			break
		}
	}
	return Hit{}
}

func comp(v Vec3, a int) float64 {
	switch a {
	case 0:
		return v.X
	case 1:
		return v.Y
	}
	return v.Z
}

// ----- faces of parts -----

// Point returns the world point at uv of the face.
func (fr FaceRef) Point(u, v float64) Vec3 {
	f := int(fr.F)
	fm := faceFrame[f]
	o := Vec3{float64(fr.X), float64(fr.Y), float64(fr.Z)}
	if fr.S == 0 {
		return o.Add(fm[0]).Add(fm[1].Mul(u)).Add(fm[2].Mul(v))
	}
	sx, sy, sz := SubCoords(int(fr.S) - 1)
	o = o.Add(Vec3{float64(sx), float64(sy), float64(sz)}.Mul(1.0 / Sub))
	return o.Add(fm[0].Add(fm[1].Mul(u)).Add(fm[2].Mul(v)).Mul(1.0 / Sub))
}

// TexUV maps uv of the face to its block's texture, so that the texture
// runs across the sub-voxels of a part as across a whole block.
func (fr FaceRef) TexUV(u, v float64) (float64, float64) {
	if fr.S == 0 {
		return u, v
	}
	return TexUVAt(Vec3{float64(fr.X), float64(fr.Y), float64(fr.Z)}, int(fr.F), fr.Point(u, v))
}

// TexUVAt projects point p onto the texture frame of face f of the block at base.
func TexUVAt(base Vec3, f int, p Vec3) (float64, float64) {
	fm := faceFrame[f]
	q := p.Sub(base.Add(fm[0]))
	return clamp01(q.Dot(fm[1])), clamp01(q.Dot(fm[2]))
}

// Material returns the palette index whose look a face has.
func (w *World) Material(fr FaceRef) ID {
	v := w.Get(int(fr.X), int(fr.Y), int(fr.Z))
	if fr.S == 0 || int(v) >= len(w.Palette) || !w.Palette[v].IsPart() {
		return v
	}
	return ID(w.Palette[w.FrameOf(v, int(fr.K))].Part[fr.S-1])
}

// NewPart adds a part filled with material m (0 for empty) and returns its
// index, or 0 when the palette is full.
func (w *World) NewPart(name string, m ID) ID {
	if len(w.Palette) >= MaxPalette {
		return 0
	}
	part := make([]uint8, Sub*Sub*Sub)
	mb := w.Block(m)
	for i := range part {
		// keep the material's relief, as seen with every face showing
		if x, y, z := SubCoords(i); mb == nil || mb.SolidAt(x, y, z, 0x3f) {
			part[i] = uint8(m)
		}
	}
	bt := BlockType{Name: name, Color: "#888888", Part: part}
	if mb != nil {
		bt.Color = mb.Color
	}
	w.Palette = append(w.Palette, bt)
	i := len(w.Palette) - 1
	w.Palette[i].build(i)
	w.Palette[i].prepPart()
	return ID(i)
}

// MaxPalette is how many entries a palette holds, parts included.
const MaxPalette = 1 << 16

// subHidden reports whether a face of a sub-voxel lies against a solid
// sub-voxel or block of the next cell, so it can never be seen.
func (w *World) subHidden(fr FaceRef) bool {
	sx, sy, sz := SubCoords(int(fr.S) - 1)
	st := FaceStep[fr.F]
	nx, ny, nz := sx+st[0], sy+st[1], sz+st[2]
	if nx >= 0 && ny >= 0 && nz >= 0 && nx < Sub && ny < Sub && nz < Sub {
		// inside the cell: this frame's own sub-voxels
		v := w.Get(int(fr.X), int(fr.Y), int(fr.Z))
		return w.Palette[w.FrameOf(v, int(fr.K))].Part[SubIndex(nx, ny, nz)] != 0
	}
	return w.FineGet(int(fr.X)*Sub+nx, int(fr.Y)*Sub+ny, int(fr.Z)*Sub+nz) != 0
}

// FrameOf returns the entry of frame k of the animated part v (v itself
// when it does not animate).
func (w *World) FrameOf(v ID, k int) ID {
	if int(v) >= len(w.Palette) {
		return v
	}
	b := &w.Palette[v]
	if b.Frames <= 1 || k == b.Frame {
		return v
	}
	id := int(v) + (k-b.Frame)*max(b.Stride, 1)
	if id <= 0 || id >= len(w.Palette) {
		return v
	}
	return ID(id)
}

// FrameAt returns which frame of entry v shows at time t (seconds).
func (w *World) FrameAt(v ID, t float64) int {
	if int(v) >= len(w.Palette) {
		return 0
	}
	b := &w.Palette[v]
	if b.Frames <= 1 || b.FPS <= 0 {
		return 0
	}
	k := int(math.Floor(t*b.FPS)) % b.Frames
	if k < 0 {
		k += b.Frames
	}
	return k
}

// UVAt returns the uv of the face at world point p (on or near it), the
// inverse of Point.
func (fr FaceRef) UVAt(p Vec3) (float64, float64) {
	fm := faceFrame[fr.F]
	o := Vec3{float64(fr.X), float64(fr.Y), float64(fr.Z)}
	q := p.Sub(o)
	if fr.S > 0 {
		sx, sy, sz := SubCoords(int(fr.S) - 1)
		q = q.Mul(Sub).Sub(Vec3{float64(sx), float64(sy), float64(sz)})
	}
	q = q.Sub(fm[0])
	return clamp01(q.Dot(fm[1])), clamp01(q.Dot(fm[2]))
}

// FrameFaceOffset returns, for a frame entry of an animated part, how many
// lightmap faces the frames before it hold in a cell (0 for others).
func (w *World) FrameFaceOffset(v ID) int {
	b := w.Block(v)
	if b == nil || b.Frames <= 1 {
		return 0
	}
	off := 0
	for k := range b.Frame {
		off += w.Palette[w.FrameOf(v, k)].partFaces
	}
	return off
}

// Animated reports whether the world holds an animated part.
func (w *World) Animated() bool {
	anim := make([]bool, len(w.Palette))
	any := false
	for i := range w.Palette {
		if w.Palette[i].Frames > 1 {
			anim[i], any = true, true
		}
	}
	if any {
		for _, v := range w.Vox {
			if int(v) < len(anim) && anim[v] {
				return true
			}
		}
	}
	return false
}

// UpscalePart scales the sub-voxels of a part made at a coarser
// resolution (a cube of len(src) cells, 4×4×4 in older files) up to Sub.
func UpscalePart(src []uint8) []uint8 {
	r := int(math.Round(math.Cbrt(float64(len(src)))))
	if r <= 0 || r*r*r != len(src) || Sub%r != 0 {
		return make([]uint8, Sub*Sub*Sub)
	}
	k := Sub / r
	out := make([]uint8, Sub*Sub*Sub)
	for i := range out {
		x, y, z := SubCoords(i)
		out[i] = src[x/k+y/k*r+z/k*r*r]
	}
	return out
}
