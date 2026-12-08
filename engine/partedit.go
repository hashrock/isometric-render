package engine

import (
	"fmt"
	"strings"
)

// Editing a part as a whole: all its frames, its turned variants made
// again from the first turn, its entries rewritten in place, or moved to
// the palette's end when it gets more or fewer frames.

// PartOf returns the part entry id belongs to as a PartDef (its frames
// unturned) and the entry of its first frame, unturned; ok is false when
// id is not a part.
func (w *World) PartOf(id ID) (d PartDef, first ID, ok bool) {
	b := w.Block(id)
	if b == nil || !b.IsPart() {
		return d, 0, false
	}
	name := b.Name
	if i := strings.LastIndex(name, "#"); i > 0 && b.Frames > 1 {
		name = name[:i]
	}
	base, r := SplitTurn(name)
	stride := max(b.Stride, 1)
	turn := b.Stride == 4
	if b.Frames <= 1 {
		stride = 1
		turn = r > 0 || w.Named(base+turns[1]) != 0
		if turn {
			stride = 4
		}
	}
	f := int(id) - b.Frame*stride - r
	if f <= 0 || f >= len(w.Palette) {
		return d, 0, false
	}
	first = ID(f)
	fb := &w.Palette[first]
	d = PartDef{Name: base, Tags: fb.Tags, Turn: turn, Sub: append([]uint8(nil), fb.Part...), FPS: fb.FPS}
	for k := 1; k < fb.Frames; k++ {
		e := int(first) + k*stride
		if e >= len(w.Palette) {
			break
		}
		d.More = append(d.More, append([]uint8(nil), w.Palette[e].Part...))
	}
	return d, first, true
}

// partEntries is how many palette entries part d takes.
func (d PartDef) partEntries() int {
	n := 1 + len(d.More)
	if d.Turn {
		n *= 4
	}
	return n
}

// SetPart writes part d over the part whose first entry is first, and
// returns where its first entry now is. With as many entries as before it
// is written in place; otherwise it moves to the palette's end, every
// placed copy (in the world and in prefabs) moves with it, at the same
// turn, and the old entries are left empty and hidden.
func (s *Scene) SetPart(first ID, d PartDef) (ID, error) {
	w := s.World
	old, f, ok := w.PartOf(first)
	if !ok || f != first {
		return 0, fmt.Errorf("entry %d is not the first of a part", first)
	}
	es := d.entries(w.Palette)
	n := old.partEntries()
	if len(es) == n {
		for i := range es {
			es[i].build(int(first) + i)
			es[i].prepPart()
			w.Palette[int(first)+i] = es[i]
		}
		return first, nil
	}
	if len(w.Palette)+len(es) > MaxPalette {
		return 0, fmt.Errorf("the palette is full")
	}
	at := ID(len(w.Palette))
	for i := range es {
		es[i].build(int(at) + i)
		es[i].prepPart()
	}
	w.Palette = append(w.Palette, es...)
	// an old entry of frame k, turn r becomes the new one of the same
	// frame (the last, if there are fewer) and turn
	oldStride, newStride := 1, 1
	if old.Turn {
		oldStride = 4
	}
	if d.Turn {
		newStride = 4
	}
	nf := 1 + len(d.More)
	remap := map[ID]ID{}
	for i := range n {
		k, r := i/oldStride, i%oldStride
		remap[first+ID(i)] = at + ID(min(k, nf-1)*newStride+min(r, newStride-1))
	}
	move := func(v []ID) {
		for i, id := range v {
			if to, ok := remap[id]; ok {
				v[i] = to
			}
		}
	}
	move(w.Vox)
	for _, p := range s.Prefabs {
		move([]ID(p.Vox))
	}
	for i := range n {
		w.Palette[int(first)+i] = BlockType{Color: "#000000", Part: make([]uint8, Sub*Sub*Sub), Tags: "piece:unused"}
		w.Palette[int(first)+i].prepPart()
	}
	return at, nil
}
