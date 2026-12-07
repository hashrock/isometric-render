package engine

import (
	"fmt"
	"math"
	"strings"
	"sync"
)

// The engine once had blocks twice as large, with parts of 8×8×8 voxels
// (Sub was 8 and a cell was what are now 2×2×2 cells). Version 1 files are
// in that scale, and the samples and the library are still written in it
// and converted: Upgrade doubles a scene's grid, every old block becoming
// 2×2×2 blocks and every old part 2×2×2 pieces of 4×4×4 voxels, gathered
// again as a prefab of the part's name.

// Scale is how many cells across one block of the old scale spans.
const Scale = 2

// legacySub is the voxels across an old part.
const legacySub = Sub * Scale

func legacyIndex(x, y, z int) int { return x + y*legacySub + z*legacySub*legacySub }

// legacyPalette is the default palette in the old scale.
func legacyPalette() []BlockType {
	p := append(basePalette(), moreMaterials()...)
	return append(p, libraryParts(p)...)
}

var (
	defaultOnce   sync.Once
	defaultPal    []BlockType
	defaultPieces []*Prefab
)

func defaultConverted() ([]BlockType, []*Prefab) {
	defaultOnce.Do(func() {
		c := convertPalette(legacyPalette())
		defaultPal, defaultPieces = c.pal, c.pieces
	})
	return defaultPal, defaultPieces
}

// DefaultPalette returns the palette new scenes start with: materials, then
// the pieces of the library's parts.
func DefaultPalette() []BlockType {
	pal, _ := defaultConverted()
	out := make([]BlockType, len(pal))
	copy(out, pal)
	for i := range out {
		if out[i].Part != nil {
			out[i].Part = append([]uint8(nil), out[i].Part...)
		}
	}
	return out
}

// LibraryPieces returns prefabs of the library's parts, each a box of 2×2×2
// pieces named after the part.
func LibraryPieces() []*Prefab {
	_, ps := defaultConverted()
	out := make([]*Prefab, len(ps))
	for i, p := range ps {
		q := *p
		q.Vox = append(Cells(nil), p.Vox...)
		out[i] = &q
	}
	return out
}

// converted is an old palette in the new scale.
type converted struct {
	pal    []BlockType
	block  []ID          // old entry → new entry, for blocks
	pieces []*Prefab     // a prefab per old part (unturned, first frame)
	octs   map[int][8]ID // old part entry → its pieces by octant (0: empty)
	lower  map[int]ID    // old block → what its lower half becomes, if not itself
}

// octant cuts octant o (x + 2y + 4z) out of an old part's voxels.
func octant(v []uint8, o int) []uint8 {
	out := make([]uint8, Sub*Sub*Sub)
	ox, oy, oz := o&1*Sub, o>>1&1*Sub, o>>2&1*Sub
	for i := range out {
		x, y, z := SubCoords(i)
		out[i] = v[legacyIndex(ox+x, oy+y, oz+z)]
	}
	return out
}

func turnN(v []uint8, r int) []uint8 {
	for range (r%4 + 4) % 4 {
		v = TurnPart(v)
	}
	return v
}

// splitFrame splits "name#k" into name and k.
func splitFrame(name string) (string, int) {
	if i := strings.LastIndex(name, "#"); i >= 0 {
		var k int
		if _, err := fmt.Sscanf(name[i+1:], "%d", &k); err == nil {
			return name[:i], k
		}
	}
	return name, 0
}

// pieceName names octant o of part base, turned r, of frame k.
func pieceName(base string, o, r, k int) string {
	n := fmt.Sprintf("%s.%d%s", base, o, turns[r])
	if k > 0 {
		n += fmt.Sprintf("#%d", k)
	}
	return n
}

// IsPiece reports whether b is one of the pieces an old part was cut into.
func (b *BlockType) IsPiece() bool { return strings.HasPrefix(b.Tags, "piece") }

// convertPalette brings an old palette to the new scale: blocks keep their
// order (so the materials parts use stay below 256), light radii double,
// and each old part entry becomes 8 pieces, in the same order as the old
// entries so that frames stay a stride apart.
func convertPalette(old []BlockType) converted {
	c := converted{block: make([]ID, len(old)), octs: map[int][8]ID{}, lower: map[int]ID{}}
	for i, b := range old {
		if len(b.Part) > 0 {
			continue
		}
		b.Part = nil
		if b.Radius > 0 {
			b.Radius *= Scale
		}
		c.block[i] = ID(len(c.pal))
		c.pal = append(c.pal, b)
	}
	names := map[string]int{}
	for i, b := range old {
		names[b.Name] = i
	}
	// an old grass block was dirt with a green lip: its lower half is dirt
	if d, ok := names["dirt"]; ok && len(old[d].Part) == 0 {
		for i, b := range old {
			if b.Pattern == "grass" && len(b.Part) == 0 {
				c.lower[i] = c.block[d]
			}
		}
	}
	full := func(b BlockType) []uint8 {
		switch len(b.Part) {
		case legacySub * legacySub * legacySub:
			return b.Part
		case Sub * Sub * Sub:
			// older still: 4×4×4 parts of an old block
			out := make([]uint8, legacySub*legacySub*legacySub)
			for i := range out {
				x, y, z := i%legacySub, i/legacySub%legacySub, i/(legacySub*legacySub)
				out[i] = b.Part[SubIndex(x/Scale, y/Scale, z/Scale)]
			}
			return out
		}
		return make([]uint8, legacySub*legacySub*legacySub)
	}
	remap := func(v []uint8) []uint8 {
		out := make([]uint8, len(v))
		for i, m := range v {
			if m != 0 && int(m) < len(c.block) {
				out[i] = uint8(c.block[m])
			}
		}
		return out
	}
	for i, b := range old {
		if len(b.Part) == 0 {
			continue
		}
		name, k := splitFrame(b.Name)
		base, r := SplitTurn(name)
		// the unturned entry of this frame
		src := b
		frameName := base
		if k > 0 {
			frameName += fmt.Sprintf("#%d", k)
		}
		if j, ok := names[frameName]; ok {
			src = old[j]
		} else {
			r = 0
		}
		vox := remap(full(src))
		first := len(c.pal)
		var ids [8]ID
		for o := range 8 {
			p := BlockType{Name: pieceName(base, o, r, k), Color: b.Color, Part: turnN(octant(vox, o), r), Tags: "piece " + b.Tags}
			if b.Frames > 1 {
				p.Frames, p.FPS, p.Stride, p.Frame = b.Frames, b.FPS, max(b.Stride, 1)*8, b.Frame
			}
			c.pal = append(c.pal, p)
		}
		// where the pieces go: the turned part's octant q holds the
		// unturned octant that turning brings there
		for q := range 8 {
			ux, uy := UnturnXY(q&1, q>>1&1, 2, 2, r)
			ids[q] = ID(first + ux + 2*uy + q&4)
		}
		c.octs[i] = ids
		if r == 0 && k == 0 {
			pf := NewPrefab(base, 2, 2, 2)
			pf.Tags = b.Tags
			for q := range 8 {
				pf.Vox[q] = ids[q] // a 2×2×2 box: x + 2y + 4z is its cell order
			}
			c.pieces = append(c.pieces, pf)
		}
	}
	// drop pieces empty in every frame
	empty := func(id ID) bool {
		b := &c.pal[id]
		for f := range max(b.Frames, 1) {
			e := &c.pal[int(id)+(f-b.Frame)*max(b.Stride, 1)]
			for _, m := range e.Part {
				if m != 0 {
					return false
				}
			}
		}
		return true
	}
	for i, ids := range c.octs {
		for q, id := range ids {
			if id != 0 && empty(id) {
				ids[q] = 0
			}
		}
		c.octs[i] = ids
	}
	for _, pf := range c.pieces {
		for q, id := range pf.Vox {
			if id != 0 && empty(id) {
				pf.Vox[q] = 0
			}
		}
	}
	return c
}

// expand doubles a box of old cells into new ones.
func (c *converted) expand(vox []ID, w, d, h int) []ID {
	W, D := w*Scale, d*Scale
	out := make([]ID, W*D*h*Scale)
	for z := range h {
		for y := range d {
			for x := range w {
				v := vox[(z*d+y)*w+x]
				if v == 0 {
					continue
				}
				ids, part := c.octs[int(v)]
				for q := range 8 {
					nv := ID(0)
					if part {
						nv = ids[q]
					} else if l, ok := c.lower[int(v)]; ok && q&4 == 0 {
						nv = l
					} else if int(v) < len(c.block) {
						nv = c.block[v]
					}
					nx, ny, nz := x*Scale+q&1, y*Scale+q>>1&1, z*Scale+q>>2&1
					out[(nz*D+ny)*W+nx] = nv
				}
			}
		}
	}
	return out
}

// Upgrade brings a scene of the old scale (blocks twice as large) to the
// new one: the grid doubles, parts become pieces, and lights, sprites,
// characters and the camera scale with it.
func (s *Scene) Upgrade() {
	w := s.World
	c := convertPalette(w.Palette)
	nw := &World{W: w.W * Scale, D: w.D * Scale, H: w.H * Scale, Palette: c.pal}
	nw.Vox = c.expand(w.Vox, w.W, w.D, w.H)
	PrepPalette(nw.Palette)
	s.World = nw
	np := len(nw.Palette)
	shapes := map[string]ID{}
	for _, cr := range s.crowns {
		cr.scaled(c.block).grow(nw.Get, nw.Set, nw.crownPart(shapes))
	}
	s.crowns = nil
	have := map[string]bool{}
	for _, p := range s.Prefabs {
		p.Vox = Cells(c.expand(p.Vox, p.Size[0], p.Size[1], p.Size[2]))
		p.Size = [3]int{p.Size[0] * Scale, p.Size[1] * Scale, p.Size[2] * Scale}
		for i := range p.Children {
			p.Children[i].At = scaleCell(p.Children[i].At)
		}
		for _, cr := range p.crowns {
			cr.scaled(c.block).grow(p.Get, p.Set, nw.crownPart(shapes))
		}
		p.crowns = nil
		have[p.Name] = true
	}
	for _, p := range c.pieces {
		if !have[p.Name] {
			s.Prefabs = append(s.Prefabs, p)
		}
	}
	for i := range s.Instances {
		s.Instances[i].At = scaleCell(s.Instances[i].At)
	}
	for i := range s.Lights {
		l := &s.Lights[i]
		l.Pos = l.Pos.Mul(Scale)
		if l.Radius > 0 {
			l.Radius *= Scale
		}
		l.Size *= Scale
	}
	for i := range s.Entities {
		s.Entities[i].Pos = s.Entities[i].Pos.Mul(Scale)
	}
	for i := range s.Defs {
		if s.Defs[i].PPU > 0 {
			s.Defs[i].PPU /= Scale
		} else {
			s.Defs[i].PPU = 16.0 / Scale
		}
	}
	s.sprites = nil
	for i := np; i < len(nw.Palette); i++ {
		nw.prepEntry(i)
	}
	s.Camera.Focus = s.Camera.Focus.Mul(Scale)
	s.Camera.Zoom /= Scale
}

// crown is a mass of leaves within the ellipsoid at c with radii r (in
// cells): a few balls that melt into each other like metaballs, a big
// one in the middle and smaller ones bulging around and on top. Samples
// in the old scale leave crowns out and Upgrade grows them in the finer
// grid, so they come out soft instead of as doubled blocks.
type crown struct {
	c, r Vec3
	leaf ID
	seed int
}

// ball is a metaball, in the crown's unit space.
type ball struct {
	c Vec3
	r float64
}

// balls lays out the crown's metaballs.
func (c crown) balls() []ball {
	bs := []ball{{Vec3{0, 0, -0.05}, 0.62}}
	n := 4 + int(hash(c.seed, 1, 0)%2)
	a0 := hashf(c.seed, 2, 0) * 2 * math.Pi
	for i := range n {
		a := a0 + float64(i)*2*math.Pi/float64(n) + (hashf(c.seed, 3, i)-0.5)*0.6
		d := 0.5 + 0.08*hashf(c.seed, 4, i)
		z := -0.2 + 0.35*hashf(c.seed, 5, i)
		bs = append(bs, ball{Vec3{d * math.Cos(a), d * math.Sin(a), z}, 0.36 + 0.1*hashf(c.seed, 6, i)})
	}
	bs = append(bs, ball{Vec3{0.12 * (hashf(c.seed, 7, 0) - 0.5), 0.12 * (hashf(c.seed, 8, 0) - 0.5), 0.45}, 0.42})
	return bs
}

// field is the summed metaball field at q (unit space): each ball adds
// (1 - d²/R²)², R = 1.6 r, so a lone ball's surface is at r and nearby
// balls swell into each other.
func field(bs []ball, q Vec3) float64 {
	f := 0.0
	for _, b := range bs {
		R := 1.6 * b.r
		d2 := q.Sub(b.c).Dot(q.Sub(b.c)) / (R * R)
		if d2 < 1 {
			f += (1 - d2) * (1 - d2)
		}
	}
	return f
}

// grow fills the crown's cells that get is 0 for (it does not cut into a
// trunk). The crown is shaped voxel by voxel: each cell is a part (from
// part) of the leaf voxels inside, so the crown is round finer than its
// cells.
func (c crown) grow(get func(x, y, z int) ID, set func(x, y, z int, v ID), part func(vox []uint8) ID) {
	bs := c.balls()
	const iso = (1 - 1/2.56) * (1 - 1/2.56) // a lone ball's surface
	vox := make([]uint8, Sub*Sub*Sub)
	for z := int(c.c.Z - c.r.Z - 1); z <= int(c.c.Z+c.r.Z+1); z++ {
		for y := int(c.c.Y - c.r.Y - 1); y <= int(c.c.Y+c.r.Y+1); y++ {
			for x := int(c.c.X - c.r.X - 1); x <= int(c.c.X+c.r.X+1); x++ {
				if x < 0 || y < 0 || z < 0 || get(x, y, z) != 0 {
					continue
				}
				cnt := 0
				for i := range vox {
					sx, sy, sz := SubCoords(i)
					p := Vec3{float64(x) + (float64(sx)+0.5)/Sub, float64(y) + (float64(sy)+0.5)/Sub, float64(z) + (float64(sz)+0.5)/Sub}
					q := Vec3{(p.X - c.c.X) / c.r.X, (p.Y - c.c.Y) / c.r.Y, (p.Z - c.c.Z) / c.r.Z}
					vox[i] = 0
					fx, fy, fz := x*Sub+sx, y*Sub+sy, z*Sub+sz
					// Perlin noise in world cells breaks the balls into
					// lumpy clumps of leaves
					n := fbm(p.Mul(1.0/1.3), c.seed, 3)
					if field(bs, q)+1.3*iso*n >= iso*(0.97+0.06*hashf(fx, fy, fz)) {
						vox[i] = uint8(c.leaf)
						cnt++
					}
				}
				if cnt > 0 {
					// a part even when full: leaf blocks round their
					// corners, which would notch the crown's surface
					set(x, y, z, part(vox))
				}
			}
		}
	}
}

// crownPart returns a part maker for crowns: the part of the given leaf
// voxels, added to w's palette with its turned variants the first time a
// shape comes up (shapes remembers them).
func (w *World) crownPart(shapes map[string]ID) func([]uint8) ID {
	return func(vox []uint8) ID {
		if id, ok := shapes[string(vox)]; ok {
			return id
		}
		h := uint32(2166136261)
		for _, v := range vox {
			h = (h ^ uint32(v)) * 16777619
		}
		color := "#4f9a45"
		for _, v := range vox {
			if v != 0 {
				color = w.Palette[v].Color
				break
			}
		}
		id := ID(len(w.Palette))
		v := append([]uint8(nil), vox...)
		for r := range 4 {
			w.Palette = append(w.Palette, BlockType{Name: fmt.Sprintf("leafy-%08x%s", h, turns[r]), Color: color, Part: v, Tags: "piece nature"})
			v = TurnPart(v)
		}
		shapes[string(vox)] = id
		return id
	}
}

// prepEntry readies palette entry i after it was added.
func (w *World) prepEntry(i int) {
	w.Palette[i].build(i)
	if w.Palette[i].IsPart() {
		w.Palette[i].prepPart()
	}
}

func (c crown) scaled(old []ID) crown {
	if int(c.leaf) < len(old) {
		c.leaf = old[c.leaf]
	}
	c.c, c.r = c.c.Mul(Scale), c.r.Mul(Scale)
	return c
}

func scaleCell(a [3]int) [3]int { return [3]int{a[0] * Scale, a[1] * Scale, a[2] * Scale} }

// newLegacyScene is NewScene in the old scale, for samples written in it.
func newLegacyScene(w, d, h int) *Scene {
	pal := legacyPalette()
	for i := range pal {
		pal[i].build(i)
	}
	return &Scene{World: &World{W: w, D: d, H: h, Vox: make([]ID, w*d*h), Palette: pal}, Env: EnvPreset("day"),
		Camera: Camera{Focus: Vec3{float64(w) / 2, float64(d) / 2, 0}, Zoom: 16}}
}
