package editor

import (
	"fmt"
	"hash/fnv"
	"image"
	"math"
	"slices"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/hashrock/isometric-render/engine"
)

// Components: parts (one cell of 4×4×4 sub-voxels) and prefabs (boxes of
// cells, nesting other prefabs). The editor shows the built world (the
// scene's blocks with every instance stamped); Enter on something edits
// inside it, and every instance follows.

const (
	insideNone = iota
	insidePart
	insidePrefab
)

type insideState struct {
	kind int
	cell [3]int // the part's cell; on a big part's stage, its first of n×n×n
	n    int    // cells across the part being edited (0 or 1: one)
	part engine.ID
	inst int // the prefab's instance
	name string
	// the camera to go back to
	zoom  float64
	focus engine.Vec3
}

// rebuild stamps the instances over the scene's blocks.
func (e *Editor) rebuild() {
	e.built, e.owner = e.Scene.Build()
}

// unit is how many editing cells a block has along each side.
func (e *Editor) unit() int {
	if e.in.kind == insidePart {
		return engine.Sub
	}
	return 1
}

// ownerAt returns the instance that placed cell c of the built world, or -1.
func (e *Editor) ownerAt(c [3]int) int {
	w := e.built
	if w == nil || !w.In(c[0], c[1], c[2]) {
		return -1
	}
	return int(e.owner[(c[2]*w.D+c[1])*w.W+c[0]])
}

// placing returns what a placement puts down: the slot's block, turned.
func (e *Editor) placing() engine.ID {
	return e.Scene.World.Turned(e.currentBlock(), e.rot.Peek())
}

// setCell changes cell c (in editing units) to b, wherever the edit goes:
// a part's sub-voxels, a prefab's cells, or the scene's blocks, where
// removing a cell of an instance removes the instance.
func (e *Editor) setCell(c [3]int, b engine.ID) bool {
	sc := e.Scene
	switch e.in.kind {
	case insidePart:
		if _, _, ok := e.partCell(c); !ok {
			return false
		}
		if mb := sc.World.Block(b); mb != nil && mb.IsPart() {
			e.toast("A part holds materials, not other parts")
			return false
		}
		if b > 255 {
			e.toast("A part holds the first 255 materials only")
			return false
		}
		return e.setFine(c, func(old uint8) bool { return engine.ID(old) != b && (b == 0 || old == 0) }, uint8(b))
	case insidePrefab:
		px, py, pz, ok := sc.InstanceCell(e.in.inst, c[0], c[1], c[2])
		if !ok {
			return false
		}
		p := sc.Prefab(sc.Instances[e.in.inst].Prefab)
		v := sc.UnturnPart(e.in.inst, b)
		if p.Get(px, py, pz) == v {
			return false
		}
		p.Set(px, py, pz, v)
		e.iconsChanged()
		return true
	}
	w := sc.World
	if !w.In(c[0], c[1], c[2]) {
		return false
	}
	if o := e.ownerAt(c); o >= 0 {
		if b != 0 {
			return false
		}
		sc.Instances = append(sc.Instances[:o], sc.Instances[o+1:]...)
		e.rebuild()
		return true
	}
	if w.Get(c[0], c[1], c[2]) == b {
		return false
	}
	w.Set(c[0], c[1], c[2], b)
	e.built.Set(c[0], c[1], c[2], b)
	return true
}

// replaceCell changes a filled cell c (in editing units) to b: a block
// for another, leaving empty cells empty. Cells of instances stay.
func (e *Editor) replaceCell(c [3]int, b engine.ID) bool {
	sc := e.Scene
	if b == 0 {
		return false
	}
	switch e.in.kind {
	case insidePart:
		if _, _, ok := e.partCell(c); !ok {
			return false
		}
		if mb := sc.World.Block(b); mb != nil && mb.IsPart() || b > 255 {
			e.toast("A part holds the first 255 materials only")
			return false
		}
		return e.setFine(c, func(old uint8) bool { return old != 0 && engine.ID(old) != b }, uint8(b))
	case insidePrefab:
		px, py, pz, ok := sc.InstanceCell(e.in.inst, c[0], c[1], c[2])
		if !ok {
			return false
		}
		p := sc.Prefab(sc.Instances[e.in.inst].Prefab)
		v := sc.UnturnPart(e.in.inst, b)
		if old := p.Get(px, py, pz); old == 0 || old == v {
			return false
		}
		p.Set(px, py, pz, v)
		e.iconsChanged()
		return true
	}
	w := sc.World
	if !w.In(c[0], c[1], c[2]) || e.ownerAt(c) >= 0 {
		return false
	}
	if old := w.Get(c[0], c[1], c[2]); old == 0 || old == b {
		return false
	}
	w.Set(c[0], c[1], c[2], b)
	e.built.Set(c[0], c[1], c[2], b)
	return true
}

// partCell returns the part entry in the cell of fine coordinates c (in
// sub-voxels) of the part being edited, and c within that cell; ok is
// false outside the n×n×n cells being edited.
func (e *Editor) partCell(c [3]int) (id engine.ID, sub [3]int, ok bool) {
	cell := [3]int{floorDiv(c[0], engine.Sub), floorDiv(c[1], engine.Sub), floorDiv(c[2], engine.Sub)}
	n := max(e.in.n, 1)
	for a := range 3 {
		if d := cell[a] - e.in.cell[a]; d < 0 || d >= n {
			return 0, sub, false
		}
		sub[a] = c[a] - cell[a]*engine.Sub
	}
	id = e.in.part
	if n > 1 {
		id = e.Scene.World.Get(cell[0], cell[1], cell[2])
	}
	if bt := e.Scene.World.Block(id); bt == nil || !bt.IsPart() {
		return 0, sub, false
	}
	return id, sub, true
}

// setFine sets sub-voxel c (fine coordinates) of the part being edited,
// and its mirror images, to m where want says of the old material; the
// targets may lie in any of the cells being edited.
func (e *Editor) setFine(c [3]int, want func(old uint8) bool, m uint8) bool {
	w := e.Scene.World
	if _, _, ok := e.partCell(c); !ok {
		return false
	}
	o := [3]int{e.in.cell[0] * engine.Sub, e.in.cell[1] * engine.Sub, e.in.cell[2] * engine.Sub}
	var touched []engine.ID
	for _, t := range e.partTargets(c[0]-o[0], c[1]-o[1], c[2]-o[2]) {
		id, sub, ok := e.partCell([3]int{o[0] + t[0], o[1] + t[1], o[2] + t[2]})
		if !ok {
			continue
		}
		bt := &w.Palette[id]
		i := engine.SubIndex(sub[0], sub[1], sub[2])
		if !want(bt.Part[i]) {
			continue
		}
		bt.Part[i] = m
		if !slices.Contains(touched, id) {
			touched = append(touched, id)
		}
	}
	if len(touched) == 0 {
		return false
	}
	for _, id := range touched {
		w.UpdatePart(id)
	}
	e.partMats.Set(e.partMats.Peek() + 1)
	e.iconsChanged()
	return true
}

func (e *Editor) fillBox(a, b [3]int, blk engine.ID) {
	changed := false
	for z := min(a[2], b[2]); z <= max(a[2], b[2]); z++ {
		for y := min(a[1], b[1]); y <= max(a[1], b[1]); y++ {
			for x := min(a[0], b[0]); x <= max(a[0], b[0]); x++ {
				if e.setCell([3]int{x, y, z}, blk) {
					changed = true
				}
			}
		}
	}
	if changed {
		e.changed()
	}
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// placeInstance puts the selected prefab down with its footprint centered
// on cell c.
func (e *Editor) placeInstance(c [3]int) {
	p := e.Scene.Prefab(e.stamp.Peek())
	if p == nil {
		return
	}
	if e.stage != nil && e.containsPrefab(p, e.stage.name) {
		e.toast("A prefab cannot hold itself")
		return
	}
	r := e.rot.Peek()
	fp := p.Footprint(r)
	at := [3]int{c[0] - (fp[0]-1)/2, c[1] - (fp[1]-1)/2, c[2]}
	e.checkpoint()
	e.Scene.Instances = append(e.Scene.Instances, engine.Instance{Prefab: p.Name, At: at, Rot: r})
	e.changed()
}

// containsPrefab reports whether p is name or holds it, at any depth.
func (e *Editor) containsPrefab(p *engine.Prefab, name string) bool {
	if p == nil {
		return false
	}
	if p.Name == name {
		return true
	}
	for _, c := range p.Children {
		if e.containsPrefab(e.Scene.Prefab(c.Prefab), name) {
			return true
		}
	}
	return false
}

// stampBox returns the cells the selected prefab would cover at cell c.
func (e *Editor) stampBox(c [3]int) ([3]int, [3]int, bool) {
	p := e.Scene.Prefab(e.stamp.Peek())
	if p == nil {
		return c, c, false
	}
	fp := p.Footprint(e.rot.Peek())
	at := [3]int{c[0] - (fp[0]-1)/2, c[1] - (fp[1]-1)/2, c[2]}
	return at, [3]int{at[0] + fp[0] - 1, at[1] + fp[1] - 1, at[2] + fp[2] - 1}, true
}

// Enter edits inside what the pointer is on: a prefab instance, a part,
// or a block, which becomes a new part to carve.
func (e *Editor) Enter() {
	if e.in.kind != insideNone {
		e.Leave()
		return
	}
	h := e.hover
	if !h.ok || !h.hasFace {
		e.toast("Point at a part, a prefab or a block, then press Enter")
		return
	}
	t := [3]int{int(h.face.X), int(h.face.Y), int(h.face.Z)}
	sc := e.Scene
	st := insideState{zoom: e.zoomTo, focus: e.focusTo}
	if o := e.ownerAt(t); o >= 0 {
		st.kind, st.inst, st.name = insidePrefab, o, sc.Instances[o].Prefab
		p := sc.Prefab(st.name)
		fp := p.Footprint(sc.Instances[o].Rot)
		at := sc.Instances[o].At
		e.focusTo = engine.V(float64(at[0])+float64(fp[0])/2, float64(at[1])+float64(fp[1])/2, float64(at[2])+float64(fp[2])/3)
	} else {
		v := sc.World.Get(t[0], t[1], t[2])
		bt := sc.World.Block(v)
		if bt == nil {
			return
		}
		e.checkpoint()
		if !bt.IsPart() {
			id := sc.World.NewPart(e.freeName(bt.Name+"-part"), v)
			if id == 0 {
				e.toast("The palette is full")
				return
			}
			sc.World.Set(t[0], t[1], t[2], id)
			v = id
			e.paletteVer.Set(e.paletteVer.Peek() + 1)
		}
		st.kind, st.cell, st.part, st.name = insidePart, t, v, sc.World.Palette[v].Name
		e.focusTo = engine.V(float64(t[0])+0.5, float64(t[1])+0.5, float64(t[2])+0.5)
		e.zoomTo = math.Max(e.zoomTo, 70)
	}
	e.in = st
	e.insideName.Set(st.name)
	e.drag = dragState{}
	e.changed()
	if st.kind == insidePart {
		e.toast(fmt.Sprintf("Editing part “%s” (every copy follows) — Esc to leave", st.name))
	} else {
		e.toast(fmt.Sprintf("Editing prefab “%s” (every copy follows) — Esc to leave", st.name))
	}
}

// Leave goes back to editing the scene.
func (e *Editor) Leave() {
	if e.in.kind == insideNone || e.stage != nil && e.stage.part != 0 {
		return // a part on its stage is left with Done or Discard
	}
	e.zoomTo, e.focusTo = e.in.zoom, e.in.focus
	e.in = insideState{}
	e.insideName.Set("")
	e.drag = dragState{}
	e.changed()
}

func (e *Editor) freeName(base string) string {
	name := base
	for i := 2; e.Scene.World.Named(name) != 0 || e.Scene.Prefab(name) != nil; i++ {
		name = fmt.Sprintf("%s-%d", base, i)
	}
	return name
}

// makePrefab turns the cells of a box into a new prefab: the scene's
// blocks there, and the instances wholly inside as its children. An
// instance of it takes their place.
func (e *Editor) makePrefab(a, b [3]int) {
	sc := e.Scene
	lo, hi, ok := e.prefabBox(a, b)
	if !ok {
		e.toast("Nothing in that box to make a prefab of")
		return
	}
	size := [3]int{hi[0] - lo[0] + 1, hi[1] - lo[1] + 1, hi[2] - lo[2] + 1}
	if size[0] <= 0 || size[1] <= 0 || size[2] <= 0 {
		return
	}
	e.checkpoint()
	p := engine.NewPrefab(e.freeName("kit"), size[0], size[1], size[2])
	n := 0
	for z := lo[2]; z <= hi[2]; z++ {
		for y := lo[1]; y <= hi[1]; y++ {
			for x := lo[0]; x <= hi[0]; x++ {
				if v := sc.World.Get(x, y, z); v != 0 {
					p.Set(x-lo[0], y-lo[1], z-lo[2], v)
					sc.World.Set(x, y, z, 0)
					n++
				}
			}
		}
	}
	var keep []engine.Instance
	for _, in := range sc.Instances {
		q := sc.Prefab(in.Prefab)
		fp := q.Footprint(in.Rot)
		inside := q != nil && in.At[0] >= lo[0] && in.At[1] >= lo[1] && in.At[2] >= lo[2] &&
			in.At[0]+fp[0]-1 <= hi[0] && in.At[1]+fp[1]-1 <= hi[1] && in.At[2]+fp[2]-1 <= hi[2]
		if inside {
			p.Children = append(p.Children, engine.Instance{Prefab: in.Prefab, At: [3]int{in.At[0] - lo[0], in.At[1] - lo[1], in.At[2] - lo[2]}, Rot: in.Rot})
			n++
			continue
		}
		keep = append(keep, in)
	}
	if n == 0 {
		e.undo = e.undo[:len(e.undo)-1]
		e.toast("Nothing in that box to make a prefab of")
		return
	}
	sc.Instances = append(keep, engine.Instance{Prefab: p.Name, At: lo})
	sc.Prefabs = append(sc.Prefabs, p)
	e.paletteVer.Set(e.paletteVer.Peek() + 1)
	e.stamp.Set(p.Name)
	e.rot.Set(0)
	e.tool.Set(ToolPen)
	e.changed()
	e.toast(fmt.Sprintf("Made prefab “%s” — click to place copies, Enter on one to edit them all", p.Name))
}

// ----- icons -----

// icons renders thumbnails of parts and prefabs in the background.
type icons struct {
	mu      sync.Mutex
	done    map[string]*ui.Bitmap
	waiting map[string][]ui.Element
	queue   []func()
	busy    bool
}

func (e *Editor) iconsChanged() { e.iconVer++ }

// partIcon returns the icon of palette entry id, or nil while it is made;
// el is repainted when it is ready.
func (e *Editor) partIcon(id engine.ID, el ui.Element) *ui.Bitmap {
	pal := e.Scene.World.Palette
	if int(id) >= len(pal) {
		return nil
	}
	h := fnv.New64a()
	h.Write(pal[id].Part)
	key := fmt.Sprintf("p%d:%x", id, h.Sum64())
	if b := e.iconDone(key); b != nil {
		return b
	}
	w := engine.PartWorld(clonePalette(pal), id)
	return e.icon(key, el, func() image.Image { return engine.Thumbnail(w, 88) })
}

// prefabIcon returns the icon of a prefab.
func (e *Editor) prefabIcon(name string, el ui.Element) *ui.Bitmap {
	key := fmt.Sprintf("f%s:%d", name, e.iconVer)
	if b := e.iconDone(key); b != nil {
		return b
	}
	w := e.Scene.PrefabWorld(name).Clone()
	return e.icon(key, el, func() image.Image { return engine.Thumbnail(w, 120) })
}

func (e *Editor) iconDone(key string) *ui.Bitmap {
	e.icons.mu.Lock()
	defer e.icons.mu.Unlock()
	return e.icons.done[key]
}

func (e *Editor) icon(key string, el ui.Element, make func() image.Image) *ui.Bitmap {
	ic := &e.icons
	ic.mu.Lock()
	if ic.done == nil {
		ic.done, ic.waiting = map[string]*ui.Bitmap{}, map[string][]ui.Element{}
	}
	if b := ic.done[key]; b != nil {
		ic.mu.Unlock()
		return b
	}
	if e.Sync {
		ic.mu.Unlock()
		b := ui.NewBitmap(make())
		ic.mu.Lock()
		ic.done[key] = b
		ic.mu.Unlock()
		return b
	}
	_, queued := ic.waiting[key]
	ic.waiting[key] = append(ic.waiting[key], el)
	if !queued {
		ic.queue = append(ic.queue, func() {
			img := make()
			ctx := e.ctx
			if ctx == nil {
				return
			}
			ctx.Post(func() {
				b := ui.NewBitmap(img)
				ic.mu.Lock()
				ic.done[key] = b
				els := ic.waiting[key]
				delete(ic.waiting, key)
				ic.mu.Unlock()
				for _, el := range els {
					el.Repaint()
				}
				e.viewEl.Repaint()
			})
		})
		if !ic.busy {
			ic.busy = true
			go e.iconWorker()
		}
	}
	ic.mu.Unlock()
	return nil
}

func (e *Editor) iconWorker() {
	ic := &e.icons
	for {
		ic.mu.Lock()
		if len(ic.queue) == 0 {
			ic.busy = false
			ic.mu.Unlock()
			return
		}
		job := ic.queue[0]
		ic.queue = ic.queue[1:]
		ic.mu.Unlock()
		job()
	}
}

func clonePalette(p []engine.BlockType) []engine.BlockType {
	out := append([]engine.BlockType(nil), p...)
	for i := range out {
		out[i].Part = append([]uint8(nil), out[i].Part...)
	}
	return out
}

// pickAt takes what the pointer is on: a prefab (to place copies), or a
// block or part (into the hotbar slot, with its turn).
func (e *Editor) pickAt(h hoverInfo) {
	if !h.hasFace {
		return
	}
	sc := e.Scene
	t := [3]int{int(h.face.X), int(h.face.Y), int(h.face.Z)}
	var v engine.ID
	if o := e.ownerAt(t); o >= 0 && e.in.kind == insideNone {
		e.stamp.Set(sc.Instances[o].Prefab)
		e.rot.Set(sc.Instances[o].Rot)
		e.tool.Set(ToolPen)
		e.toast("Picked prefab “" + sc.Instances[o].Prefab + "”")
		return
	}
	if e.in.kind == insidePart {
		v = e.built.Material(h.face)
	} else {
		v = e.built.Get(t[0], t[1], t[2])
	}
	if v == 0 {
		return
	}
	base, r := engine.SplitTurn(sc.World.Palette[v].Name)
	if id := sc.World.Named(base); id != 0 {
		v = id
	} else {
		r = 0
	}
	hb := e.hotbar.Peek()
	hb[e.slot.Peek()] = v
	e.hotbar.Set(hb)
	e.rot.Set(r)
	e.stamp.Set("")
	e.tool.Set(ToolPen)
}

// prefabBox returns the box a pick drag from a to b makes a prefab of: the
// dragged footprint, from above the ground (the layers filled across it
// and around it) to the top of what stands on it.
func (e *Editor) prefabBox(a, b [3]int) (lo, hi [3]int, ok bool) {
	w := e.built
	x0, x1 := max(min(a[0], b[0]), 0), min(max(a[0], b[0]), w.W-1)
	y0, y1 := max(min(a[1], b[1]), 0), min(max(a[1], b[1]), w.D-1)
	if x0 > x1 || y0 > y1 {
		return lo, hi, false
	}
	z0, z1 := 0, -1
	for z := range w.H {
		// ground: a layer filled across the footprint and around it
		full, any := true, false
		for y := y0 - 1; y <= y1+1; y++ {
			for x := x0 - 1; x <= x1+1; x++ {
				ring := x < x0 || x > x1 || y < y0 || y > y1
				if ring && !w.In(x, y, z) {
					continue
				}
				if w.Solid(x, y, z) {
					any = any || !ring
				} else {
					full = false
				}
			}
		}
		if full && z1 < 0 {
			z0 = z + 1
		}
		if any && z >= z0 {
			z1 = z
		}
	}
	if z1 < z0 {
		return lo, hi, false
	}
	return [3]int{x0, y0, z0}, [3]int{x1, y1, z1}, true
}
