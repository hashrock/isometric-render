package editor

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/hashrock/isometric-render/engine"
)

// The stage: one prefab, or one part, taken out of the scene onto a floor
// of its own, to edit alone with every tool. Done writes it back, and
// every copy in the scene follows; Discard leaves it as it was. The whole
// visit is one step of the scene's undo.

const stageMargin = 3 // empty cells around the prefab, and room to grow
const stageRoom = 8   // how far past its size it may grow

type stageState struct {
	main       *engine.Scene
	name       string
	part       engine.ID // the part on the stage, 0 for a prefab
	fresh      bool      // the part was made for the stage: Discard drops it
	at         [3]int    // the prefab's min corner on the stage, the part's cell
	size       *ui.Signal[[3]int]
	before     snapshot // the scene as it was, for undo
	undo, redo []snapshot
	angle      float64
	zoom       float64
	focus      engine.Vec3
}

// EditPrefab opens prefab name on its stage.
func (e *Editor) EditPrefab(name string) {
	if e.stage != nil {
		e.LeaveStage(true)
	}
	if e.in.kind != insideNone {
		e.Leave()
	}
	main := e.Scene
	p := main.Prefab(name)
	if p == nil {
		return
	}
	sz := p.Size
	m := stageMargin
	// copies, so that Discard leaves parts and prefabs as they were
	w := stageFloor(sz[0]+2*m+stageRoom, sz[1]+2*m+stageRoom, sz[2]+1+stageRoom, clonePalette(main.World.Palette))
	at := [3]int{m, m, 1}
	for z := range sz[2] {
		for y := range sz[1] {
			for x := range sz[0] {
				w.Set(at[0]+x, at[1]+y, at[2]+z, p.Get(x, y, z))
			}
		}
	}
	sc := stageScene(main, w)
	for _, c := range p.Children {
		c.At = [3]int{c.At[0] + at[0], c.At[1] + at[1], c.At[2] + at[2]}
		sc.Instances = append(sc.Instances, c)
	}
	st := &stageState{main: main, name: name, at: at, size: ui.NewSignal(sz), before: e.snapshot(),
		undo: e.undo, redo: e.redo, angle: e.angleTo, zoom: e.zoomTo, focus: e.focusTo}
	// look at it from the scene's side, near enough to fill the view
	vw, vh := float64(e.viewPx[0]), float64(e.viewPx[1])
	if vw <= 0 || vh <= 0 {
		vw, vh = 1000, 700
	}
	across := float64(sz[0]+sz[1]) + 2
	tall := float64(sz[0]+sz[1])/2 + engine.K*float64(sz[2]) + 2
	sc.Camera = engine.Camera{Angle: main.Camera.Angle,
		Focus: engine.V(float64(at[0])+float64(sz[0])/2, float64(at[1])+float64(sz[1])/2, float64(at[2])+float64(sz[2])/3),
		Zoom:  math.Max(6, math.Min(90, math.Min(0.55*vw/across, 0.55*vh/tall)))}
	e.stage = st
	e.undo, e.redo = nil, nil
	e.swapScene(sc)
	e.stageName.Set(name)
	e.stamp.Set("")
	e.toast(fmt.Sprintf("Editing prefab “%s” on its own — Done writes it back to every copy", name))
}

// stageFloor is an empty world of w×d×h cells on a checkered floor, to
// count cells by.
func stageFloor(w, d, h int, pal []engine.BlockType) *engine.World {
	wd := &engine.World{W: w, D: d, H: h, Palette: pal, Vox: make([]engine.ID, w*d*h)}
	light, dark := engine.BWhite, engine.BStone
	if c := wd.Named("concrete"); c != 0 {
		dark = c
	}
	for y := range d {
		for x := range w {
			b := light
			if (x+y)%2 == 1 {
				b = dark
			}
			wd.Set(x, y, 0, b)
		}
	}
	return wd
}

// stageScene is a scene of world w with main's light, look, sprites and
// copies of its prefabs, so that Discard leaves them as they were.
func stageScene(main *engine.Scene, w *engine.World) *engine.Scene {
	sc := &engine.Scene{World: w, Env: main.Env, Defs: main.Defs, Dir: main.Dir, Look: main.Look}
	for _, q := range main.Prefabs {
		c := *q
		c.Vox = append(engine.Cells(nil), q.Vox...)
		c.Children = append([]engine.Instance(nil), q.Children...)
		sc.Prefabs = append(sc.Prefabs, &c)
	}
	return sc
}

// NewPart makes a part of the block in the hotbar slot (a copy, if it is
// a part already) and opens it on its stage, to carve.
func (e *Editor) NewPart() {
	e.EditPart(0)
}

// EditPart opens part id on its stage, magnified, to carve it voxel by
// voxel; id 0 makes a new part of the block in the hotbar slot.
func (e *Editor) EditPart(id engine.ID) {
	if e.stage != nil {
		e.LeaveStage(true)
	}
	if e.in.kind != insideNone {
		e.Leave()
	}
	main := e.Scene
	const n = 5
	w := stageFloor(n, n, 3, clonePalette(main.World.Palette))
	fresh := id == 0
	if fresh {
		src := e.currentBlock()
		base := "part"
		if b := w.Block(src); b != nil {
			base, _ = engine.SplitTurn(b.Name)
			base += "-part"
		}
		if b := w.Block(src); b != nil && b.IsPart() {
			id = w.NewPart(e.freeName(base), 0)
			if id != 0 {
				copy(w.Palette[id].Part, b.Part)
				w.Palette[id].Color = b.Color
				w.UpdatePart(id)
			}
		} else {
			id = w.NewPart(e.freeName(base), src)
		}
		if id == 0 {
			e.toast("The palette is full")
			return
		}
	}
	bt := w.Block(id)
	if bt == nil || !bt.IsPart() {
		return
	}
	at := [3]int{n / 2, n / 2, 1}
	w.Set(at[0], at[1], at[2], id)
	sc := stageScene(main, w)
	sc.Camera = engine.Camera{Angle: main.Camera.Angle, Focus: engine.V(float64(at[0])+0.5, float64(at[1])+0.5, float64(at[2])+0.4), Zoom: 90}
	st := &stageState{main: main, name: bt.Name, part: id, fresh: fresh, at: at, before: e.snapshot(),
		undo: e.undo, redo: e.redo, angle: e.angleTo, zoom: e.zoomTo, focus: e.focusTo}
	e.stage = st
	e.undo, e.redo = nil, nil
	e.swapScene(sc)
	e.in = insideState{kind: insidePart, cell: at, part: id, name: bt.Name, zoom: 90, focus: sc.Camera.Focus}
	e.insideName.Set(bt.Name)
	e.stageName.Set(bt.Name)
	e.stagePart.Set(true)
	e.stamp.Set("")
	e.changed()
	e.toast(fmt.Sprintf("Editing part “%s” — click to add voxels, right click to carve, Done to finish", bt.Name))
}

// LeaveStage goes back to the scene, writing the prefab or part back if
// keep.
func (e *Editor) LeaveStage(keep bool) {
	st := e.stage
	if st == nil {
		return
	}
	e.in = insideState{}
	e.insideName.Set("")
	sc := e.Scene
	main := st.main
	if keep && st.part != 0 {
		// the part's voxels live in the palette, and so do new parts
		main.World.Palette = sc.World.Palette
	}
	if keep && st.part == 0 {
		// the stage's prefabs are the truth now: undo inside it may have
		// replaced them with copies
		main.Prefabs = sc.Prefabs
		main.World.Palette = sc.World.Palette
		if p := main.Prefab(st.name); p != nil {
			sz := st.size.Peek()
			np := engine.NewPrefab(p.Name, sz[0], sz[1], sz[2])
			for z := range sz[2] {
				for y := range sz[1] {
					for x := range sz[0] {
						np.Set(x, y, z, sc.World.Get(st.at[0]+x, st.at[1]+y, st.at[2]+z))
					}
				}
			}
			p.Size, p.Vox = np.Size, np.Vox
			p.Children = nil
			for _, c := range sc.Instances {
				c.At = [3]int{c.At[0] - st.at[0], c.At[1] - st.at[1], c.At[2] - st.at[2]}
				p.Children = append(p.Children, c)
			}
		}
	}
	main.Look = sc.Look // the look is the editor's, whichever scene shows
	e.stage = nil
	e.stageName.Set("")
	e.stagePart.Set(false)
	e.undo, e.redo = st.undo, st.redo
	if keep {
		e.undo = append(e.undo, st.before)
		e.redo = nil
	}
	e.swapScene(main)
	e.angleTo, e.zoomTo, e.focusTo = st.angle, st.zoom, st.focus
	main.Camera.Angle, main.Camera.Zoom, main.Camera.Focus = st.angle, st.zoom, st.focus
	switch {
	case st.part != 0 && keep:
		// ready to place
		hb := e.hotbar.Peek()
		hb[e.slot.Peek()] = st.part
		e.hotbar.Set(hb)
		e.palTab.Set(1)
		e.toast(fmt.Sprintf("Part “%s” is in the hotbar: click to place it", st.name))
	case st.part != 0 && st.fresh:
		e.toast("New part dropped")
	case st.part != 0:
		e.toast("Part left as it was")
	case keep:
		e.toast(fmt.Sprintf("Prefab “%s” written back", st.name))
	default:
		e.toast("Prefab left as it was")
	}
}

// resizeStage grows or shrinks the prefab's box along axis a by d cells,
// on its far side.
func (e *Editor) resizeStage(a, d int) {
	st := e.stage
	if st == nil || st.part != 0 {
		return
	}
	sz := st.size.Peek()
	room := [3]int{e.Scene.World.W - st.at[0], e.Scene.World.D - st.at[1], e.Scene.World.H - st.at[2]}
	sz[a] = max(1, min(sz[a]+d, room[a]))
	st.size.Set(sz)
	e.dirtyName.Set(true)
}

// swapScene shows another scene in the editor, keeping the editor's
// settings.
func (e *Editor) swapScene(sc *engine.Scene) {
	e.Scene = sc
	e.in = insideState{}
	e.insideName.Set("")
	e.drag = dragState{}
	e.angleTo, e.zoomTo, e.focusTo = sc.Camera.Angle, sc.Camera.Zoom, sc.Camera.Focus
	e.mu.Lock()
	e.baked = nil
	e.lastBake = [2]*bakeResult{}
	e.mu.Unlock()
	e.frame = nil
	e.frameRes.Store(nil)
	sc.Sprites()
	e.spriteGen++
	e.iconsChanged()
	e.paletteVer.Set(e.paletteVer.Peek() + 1)
	e.changed()
}
