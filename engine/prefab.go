package engine

import (
	"strings"
)

// Prefabs are the second level of components: a box of cells holding
// blocks and parts, and further prefabs as children. A scene places
// instances of them; editing a prefab changes every instance. The world
// that is lit and drawn is the scene's own blocks with every instance
// stamped over them (Build).

// Prefab is a reusable group of cells.
type Prefab struct {
	Name     string     `json:"name"`
	Size     [3]int     `json:"size"`
	Vox      Cells      `json:"vox"` // x fastest, then y, then z
	Children []Instance `json:"children,omitempty"`
	Tags     string     `json:"tags,omitempty"`

	crowns []crown // leaves to grow when upgraded
}

// Instance places a prefab with its min corner at At, turned Rot quarter
// turns counterclockwise (seen from above) about that corner's column.
type Instance struct {
	Prefab string `json:"prefab"`
	At     [3]int `json:"at"`
	Rot    int    `json:"rot,omitempty"`
}

// NewPrefab returns an empty prefab.
func NewPrefab(name string, w, d, h int) *Prefab {
	return &Prefab{Name: name, Size: [3]int{w, d, h}, Vox: make(Cells, w*d*h)}
}

func (p *Prefab) in(x, y, z int) bool {
	return x >= 0 && y >= 0 && z >= 0 && x < p.Size[0] && y < p.Size[1] && z < p.Size[2]
}

// Get returns a cell of the prefab's own blocks.
func (p *Prefab) Get(x, y, z int) ID {
	if !p.in(x, y, z) {
		return 0
	}
	return p.Vox[(z*p.Size[1]+y)*p.Size[0]+x]
}

// Set changes a cell of the prefab's own blocks.
func (p *Prefab) Set(x, y, z int, v ID) {
	if p.in(x, y, z) {
		p.Vox[(z*p.Size[1]+y)*p.Size[0]+x] = v
	}
}

// Fill sets a box of cells (corners inclusive).
func (p *Prefab) Fill(x0, y0, z0, x1, y1, z1 int, v ID) {
	for z := min(z0, z1); z <= max(z0, z1); z++ {
		for y := min(y0, y1); y <= max(y0, y1); y++ {
			for x := min(x0, x1); x <= max(x0, x1); x++ {
				p.Set(x, y, z, v)
			}
		}
	}
}

// Footprint returns the size of an instance turned rot quarter turns.
func (p *Prefab) Footprint(rot int) [3]int {
	if rot&1 == 1 {
		return [3]int{p.Size[1], p.Size[0], p.Size[2]}
	}
	return p.Size
}

// TurnXY maps cell x, y of a w×d box turned rot quarter turns
// counterclockwise to the turned box.
func TurnXY(x, y, w, d, rot int) (int, int) {
	for range (rot%4 + 4) % 4 {
		x, y = d-1-y, x
		w, d = d, w
	}
	return x, y
}

// UnturnXY is the inverse of TurnXY: from the turned box back to the box.
func UnturnXY(x, y, w, d, rot int) (int, int) {
	r := (rot%4 + 4) % 4
	if r == 0 {
		return x, y
	}
	// the turned box is d×w for odd turns; turning it the rest of the way
	// round brings a cell back
	if r&1 == 1 {
		w, d = d, w
	}
	return TurnXY(x, y, w, d, 4-r)
}

// Prefab returns the scene's prefab named name, or nil.
func (s *Scene) Prefab(name string) *Prefab {
	for _, p := range s.Prefabs {
		if p.Name == name {
			return p
		}
	}
	return nil
}

// turns are the name suffixes of the turned variants of a part, by
// quarter turns counterclockwise from its own front (+Y, south): the
// suffix names where the front then faces.
var turns = [4]string{"", "@w", "@n", "@e"}

// SplitTurn returns the name of a part without its turn suffix, and the turn.
func SplitTurn(name string) (string, int) {
	for r := 3; r > 0; r-- {
		if b, ok := strings.CutSuffix(name, turns[r]); ok {
			return b, r
		}
	}
	return name, 0
}

// turner maps palette entries to their variants turned by quarter turns.
type turner struct {
	pal   []BlockType
	names map[string]ID
}

func newTurner(pal []BlockType) *turner {
	t := &turner{pal: pal, names: map[string]ID{}}
	for i, b := range pal {
		if b.IsPart() {
			t.names[b.Name] = ID(i)
		}
	}
	return t
}

func (t *turner) turn(v ID, rot int) ID {
	rot = (rot%4 + 4) % 4
	if rot == 0 || int(v) >= len(t.pal) || !t.pal[v].IsPart() {
		return v
	}
	base, r := SplitTurn(t.pal[v].Name)
	if id, ok := t.names[base+turns[(r+rot)%4]]; ok {
		return id
	}
	return v
}

// Build returns the world to light and draw: the scene's blocks with every
// instance stamped over them, and for each cell the index of the instance
// that placed it, or -1.
func (s *Scene) Build() (*World, []int32) {
	base := s.World
	w := &World{W: base.W, D: base.D, H: base.H, Vox: append([]ID(nil), base.Vox...), Palette: base.Palette}
	owner := make([]int32, len(w.Vox))
	for i := range owner {
		owner[i] = -1
	}
	if len(s.Instances) == 0 {
		return w, owner
	}
	t := newTurner(w.Palette)
	for i, in := range s.Instances {
		s.stamp(w, owner, int32(i), t, in, func(x, y, z int) (int, int, int) { return x, y, z }, 0, 0)
	}
	return w, owner
}

// stamp writes instance in, whose cells map to the world through tf (which
// already turns by rot), and its children.
func (s *Scene) stamp(w *World, owner []int32, id int32, t *turner, in Instance, tf func(x, y, z int) (int, int, int), rot, depth int) {
	p := s.Prefab(in.Prefab)
	if p == nil || depth > 8 {
		return
	}
	r := (rot + in.Rot) % 4
	local := func(x, y, z int) (int, int, int) {
		lx, ly := TurnXY(x, y, p.Size[0], p.Size[1], in.Rot)
		return tf(in.At[0]+lx, in.At[1]+ly, in.At[2]+z)
	}
	for z := range p.Size[2] {
		for y := range p.Size[1] {
			for x := range p.Size[0] {
				v := p.Vox[(z*p.Size[1]+y)*p.Size[0]+x]
				if v == 0 {
					continue
				}
				wx, wy, wz := local(x, y, z)
				if w.In(wx, wy, wz) {
					c := w.idx(wx, wy, wz)
					w.Vox[c] = t.turn(v, r)
					owner[c] = id
				}
			}
		}
	}
	for _, ch := range p.Children {
		s.stamp(w, owner, id, t, ch, local, r, depth+1)
	}
}

// InstanceCell maps world cell x, y, z of instance i to a cell of its
// prefab's own blocks (children aside), and reports whether it is inside.
func (s *Scene) InstanceCell(i int, x, y, z int) (px, py, pz int, ok bool) {
	in := s.Instances[i]
	p := s.Prefab(in.Prefab)
	if p == nil {
		return 0, 0, 0, false
	}
	lx, ly := UnturnXY(x-in.At[0], y-in.At[1], p.Size[0], p.Size[1], in.Rot)
	lz := z - in.At[2]
	return lx, ly, lz, p.in(lx, ly, lz)
}

// UnturnPart maps a part seen in instance i back to the variant the prefab
// stores (the inverse of the turn Build applied).
func (s *Scene) UnturnPart(i int, v ID) ID {
	return newTurner(s.World.Palette).turn(v, -s.Instances[i].Rot)
}

// Named returns the palette index of the entry named name, or 0.
func (w *World) Named(name string) ID {
	for i := 1; i < len(w.Palette); i++ {
		if w.Palette[i].Name == name {
			return ID(i)
		}
	}
	return 0
}

// TurnPart returns the sub-voxels of a part turned a quarter turn
// counterclockwise.
func TurnPart(src []uint8) []uint8 {
	n := 1
	for n*n*n < len(src) {
		n++
	}
	out := make([]uint8, len(src))
	for i, m := range src {
		x, y, z := i%n, i/n%n, i/(n*n)
		nx, ny := TurnXY(x, y, n, n, 1)
		out[nx+ny*n+z*n*n] = m
	}
	return out
}

// Turned returns the variant of entry v turned rot quarter turns (v itself
// for blocks and parts without variants).
func (w *World) Turned(v ID, rot int) ID { return newTurner(w.Palette).turn(v, rot) }
