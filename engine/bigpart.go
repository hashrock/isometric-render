package engine

import (
	"fmt"
	"strings"
)

// Big parts: 2×2×2 cells carved as one block of 8×8×8 voxels, kept the way
// the library's old 8³ parts were converted (legacy.go): eight pieces,
// parts named name.0 … name.7 by octant (x + 2y + 4z) and tagged "piece",
// laid out frame after frame, each frame's turns one after the other, each
// turn's eight octants together; and a 2×2×2 prefab of the name holding
// the unturned first frame's pieces (0 where a piece is empty in every
// frame). A turned piece is its octant turned in place: an instance turned
// moves the cells and the turner swaps in the turned pieces.

// BigSub is the voxels across a big part.
const BigSub = Sub * Scale

// BigIndex returns the index of voxel x, y, z in a big part's frame.
func BigIndex(x, y, z int) int { return legacyIndex(x, y, z) }

// BigPart is a big part: its frames of BigSub³ voxels (x fastest, then y,
// then z), whether it has turned variants, and its fps when animated.
type BigPart struct {
	Name, Tags string
	Turn       bool
	Frames     [][]uint8
	FPS        float64
}

// bigLayout is where a big part's pieces lie in the palette.
type bigLayout struct {
	base          string
	first         ID
	frames, turns int
}

// at is the entry of octant o, turned r, of frame k.
func (l bigLayout) at(k, r, o int) ID { return l.first + ID((k*l.turns+r)*8+o) }

func (l bigLayout) n() int { return l.frames * l.turns * 8 }

// bigLayoutOf finds the pieces prefab p is made of: every cell q it fills
// must hold octant q of one part's pieces, unturned, of the first frame.
func (w *World) bigLayoutOf(p *Prefab) (bigLayout, bool) {
	var l bigLayout
	if p == nil || p.Size != [3]int{2, 2, 2} || len(p.Children) > 0 {
		return l, false
	}
	for q, v := range p.Vox {
		if v == 0 {
			continue
		}
		b := w.Block(v)
		if b == nil || !b.IsPart() || !b.IsPiece() || b.Frame != 0 {
			return l, false
		}
		base, ok := strings.CutSuffix(b.Name, fmt.Sprintf(".%d", q))
		if !ok || l.first != 0 && (v-ID(q) != l.first || base != l.base) {
			return l, false
		}
		l.base, l.first = base, v-ID(q)
	}
	if l.first == 0 {
		return l, false
	}
	fb := &w.Palette[l.first]
	l.frames, l.turns = max(fb.Frames, 1), 1
	if fb.Frames > 1 {
		l.turns = max(fb.Stride, 1) / 8
	} else if b := w.Block(l.first + 8); b != nil && b.Name == pieceName(l.base, 0, 1, 0) {
		l.turns = 4
	}
	if l.turns != 1 && l.turns != 4 || int(l.first)+l.n() > len(w.Palette) {
		return l, false
	}
	for k := range l.frames {
		for r := range l.turns {
			for o := range 8 {
				if b := &w.Palette[l.at(k, r, o)]; b.Name != pieceName(l.base, o, r, k) || !b.IsPart() {
					return l, false
				}
			}
		}
	}
	return l, true
}

// IsBigPart reports whether prefab name is a big part: 2×2×2 cells of the
// pieces of one.
func (s *Scene) IsBigPart(name string) bool {
	_, ok := s.World.bigLayoutOf(s.Prefab(name))
	return ok
}

// BigPartOf returns prefab name as a big part, unturned, every frame.
func (s *Scene) BigPartOf(name string) (BigPart, bool) {
	w := s.World
	l, ok := w.bigLayoutOf(s.Prefab(name))
	if !ok {
		return BigPart{}, false
	}
	fb := &w.Palette[l.first]
	d := BigPart{Name: l.base, Turn: l.turns == 4, Tags: strings.TrimSpace(strings.TrimPrefix(fb.Tags, "piece"))}
	if l.frames > 1 {
		d.FPS = fb.FPS
	}
	for k := range l.frames {
		f := make([]uint8, BigSub*BigSub*BigSub)
		for o := range 8 {
			putOctant(f, w.Palette[l.at(k, 0, o)].Part, o)
		}
		d.Frames = append(d.Frames, f)
	}
	return d, true
}

// putOctant writes a part's voxels into octant o of a big part's frame.
func putOctant(f, sub []uint8, o int) {
	ox, oy, oz := o&1*Sub, o>>1&1*Sub, o>>2&1*Sub
	for i, m := range sub {
		x, y, z := SubCoords(i)
		f[legacyIndex(ox+x, oy+y, oz+z)] = m
	}
}

// Octant returns octant o (x + 2y + 4z) of a big part's frame as a part's
// voxels.
func Octant(f []uint8, o int) []uint8 { return octant(f, o) }

// entries lays the big part out as palette entries (see the top).
func (d BigPart) entries(pal []BlockType) []BlockType {
	turns := 1
	if d.Turn {
		turns = 4
	}
	color := "#999999"
	for _, v := range d.Frames[0] {
		if v != 0 && int(v) < len(pal) {
			color = pal[v].Color
			break
		}
	}
	tags := strings.TrimSpace("piece " + d.Tags)
	var out []BlockType
	for k, f := range d.Frames {
		for r := range turns {
			for o := range 8 {
				b := BlockType{Name: pieceName(d.Name, o, r, k), Color: color, Part: turnN(octant(f, o), r), Tags: tags}
				if len(d.Frames) > 1 {
					b.Frames, b.FPS, b.Stride, b.Frame = len(d.Frames), d.FPS, turns*8, k
				}
				out = append(out, b)
			}
		}
	}
	return out
}

// bigCells is what the prefab of a big part whose first entry is first
// holds: octant q's piece where it is not empty in every frame.
func (d BigPart) bigCells(first ID) Cells {
	c := make(Cells, 8)
	for q := range 8 {
		for _, f := range d.Frames {
			if filled(octant(f, q)) {
				c[q] = first + ID(q)
				break
			}
		}
	}
	return c
}

func filled(v []uint8) bool {
	for _, m := range v {
		if m != 0 {
			return true
		}
	}
	return false
}

// SetBigPart writes big part d as prefab name: a new prefab and pieces
// when there is none of that name, else over the big part it is. With as
// many entries as before (frames × turns) the pieces are written in
// place; otherwise they move to the palette's end, every placed copy (in
// the world and in prefabs) moving with them at the same turn and the
// nearest frame, and the old entries are left empty and hidden. moved
// maps old entries to new ones when they moved.
func (s *Scene) SetBigPart(name string, d BigPart) (moved map[ID]ID, err error) {
	w := s.World
	if len(d.Frames) == 0 {
		return nil, fmt.Errorf("a big part needs a frame")
	}
	for _, f := range d.Frames {
		if len(f) != BigSub*BigSub*BigSub {
			return nil, fmt.Errorf("a big part's frame is %d voxels, not %d", len(f), BigSub*BigSub*BigSub)
		}
	}
	p := s.Prefab(name)
	l, ok := w.bigLayoutOf(p)
	if p != nil && !ok {
		return nil, fmt.Errorf("prefab %s is not a big part", name)
	}
	if ok {
		d.Name = l.base
	}
	es := d.entries(w.Palette)
	if ok && len(es) == l.n() {
		for i := range es {
			es[i].build(int(l.first) + i)
			es[i].prepPart()
			w.Palette[int(l.first)+i] = es[i]
		}
		p.Vox = d.bigCells(l.first)
		return nil, nil
	}
	if !ok && (w.Named(pieceName(d.Name, 0, 0, 0)) != 0) {
		return nil, fmt.Errorf("pieces named %s exist already", pieceName(d.Name, 0, 0, 0))
	}
	if len(w.Palette)+len(es) > MaxPalette {
		return nil, fmt.Errorf("the palette is full")
	}
	at := ID(len(w.Palette))
	for i := range es {
		es[i].build(int(at) + i)
		es[i].prepPart()
	}
	w.Palette = append(w.Palette, es...)
	if !ok {
		p = NewPrefab(name, 2, 2, 2)
		p.Tags = d.Tags
		p.Vox = d.bigCells(at)
		s.Prefabs = append(s.Prefabs, p)
		return nil, nil
	}
	nl := bigLayout{base: d.Name, first: at, frames: len(d.Frames), turns: 1}
	if d.Turn {
		nl.turns = 4
	}
	moved = map[ID]ID{}
	for k := range l.frames {
		for r := range l.turns {
			for o := range 8 {
				moved[l.at(k, r, o)] = nl.at(min(k, nl.frames-1), min(r, nl.turns-1), o)
			}
		}
	}
	move := func(v []ID) {
		for i, id := range v {
			if to, ok := moved[id]; ok {
				v[i] = to
			}
		}
	}
	move(w.Vox)
	for _, q := range s.Prefabs {
		move([]ID(q.Vox))
	}
	for i := range l.n() {
		w.Palette[int(l.first)+i] = BlockType{Color: "#000000", Part: make([]uint8, Sub*Sub*Sub), Tags: "piece:unused"}
		w.Palette[int(l.first)+i].prepPart()
	}
	p.Vox = d.bigCells(at)
	return moved, nil
}
