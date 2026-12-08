package editor

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/hashrock/isometric-render/engine"
)

// The prefab stage: one prefab taken out of the scene onto a floor of its
// own, to edit alone with every tool. Done writes it back, and every copy
// in the scene follows; Discard leaves it as it was. The whole visit is
// one step of the scene's undo.

const stageMargin = 3 // empty cells around the prefab, and room to grow
const stageRoom = 8   // how far past its size it may grow

type stageState struct {
	main       *engine.Scene
	name       string
	at         [3]int // the prefab's min corner on the stage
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
	w := &engine.World{W: sz[0] + 2*m + stageRoom, D: sz[1] + 2*m + stageRoom, H: sz[2] + 1 + stageRoom, Palette: clonePalette(main.World.Palette)}
	w.Vox = make([]engine.ID, w.W*w.D*w.H)
	// a checkered floor, to count cells by
	light, dark := engine.BWhite, engine.BStone
	if c := w.Named("concrete"); c != 0 {
		dark = c
	}
	for y := range w.D {
		for x := range w.W {
			b := light
			if (x+y)%2 == 1 {
				b = dark
			}
			w.Set(x, y, 0, b)
		}
	}
	at := [3]int{m, m, 1}
	for z := range sz[2] {
		for y := range sz[1] {
			for x := range sz[0] {
				w.Set(at[0]+x, at[1]+y, at[2]+z, p.Get(x, y, z))
			}
		}
	}
	sc := &engine.Scene{World: w, Env: main.Env, Defs: main.Defs, Dir: main.Dir, Look: main.Look}
	for _, q := range main.Prefabs {
		c := *q
		c.Vox = append(engine.Cells(nil), q.Vox...)
		c.Children = append([]engine.Instance(nil), q.Children...)
		sc.Prefabs = append(sc.Prefabs, &c)
	}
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

// LeaveStage goes back to the scene, writing the prefab back if keep.
func (e *Editor) LeaveStage(keep bool) {
	st := e.stage
	if st == nil {
		return
	}
	if e.in.kind != insideNone {
		e.Leave()
	}
	sc := e.Scene
	main := st.main
	if keep {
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
	e.undo, e.redo = st.undo, st.redo
	if keep {
		e.undo = append(e.undo, st.before)
		e.redo = nil
	}
	e.swapScene(main)
	e.angleTo, e.zoomTo, e.focusTo = st.angle, st.zoom, st.focus
	main.Camera.Angle, main.Camera.Zoom, main.Camera.Focus = st.angle, st.zoom, st.focus
	if keep {
		e.toast(fmt.Sprintf("Prefab “%s” written back", st.name))
	} else {
		e.toast("Prefab left as it was")
	}
}

// resizeStage grows or shrinks the prefab's box along axis a by d cells,
// on its far side.
func (e *Editor) resizeStage(a, d int) {
	st := e.stage
	if st == nil {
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
