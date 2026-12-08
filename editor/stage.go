package editor

import (
	"fmt"
	"math"
	"strings"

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
	part       engine.ID // the entry shown on the stage, the frame being edited; 0 for a prefab
	fresh      bool      // the part was made for the stage: Discard drops it
	first      engine.ID // the part's first entry in the scene, 0 when fresh
	def        engine.PartDef
	frames     [][]uint8      // the part's frames, the one shown in part's entry
	cut        int            // the part's layers shown (0 or res: all); see partaids.go
	above      []uint8        // the shown frame's layers the cut hides
	n          int            // cells across the part: 1, or 2 for a big part
	parts      []engine.ID    // the entries shown, a cell's share each (parts[0] is part)
	big        engine.BigPart // the big part as it was opened (its name, tags, turn)
	bigPrefab  string         // the prefab the big part is, "" when fresh
	at         [3]int         // the prefab's min corner on the stage, the part's cell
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

// stageScene is a scene of world w with main's light, look, characters and
// copies of its prefabs, so that Discard leaves them as they were.
func stageScene(main *engine.Scene, w *engine.World) *engine.Scene {
	sc := &engine.Scene{World: w, Env: main.Env, Defs: main.Defs, Look: main.Look}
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
// voxel and frame by frame; id 0 makes a new part of the block in the
// hotbar slot. The stage shows one frame at a time, in an entry of its
// own; Done writes every frame back.
func (e *Editor) EditPart(id engine.ID) {
	if e.stage != nil {
		e.LeaveStage(true)
	}
	if e.in.kind != insideNone {
		e.Leave()
	}
	main := e.Scene
	var d engine.PartDef
	var first engine.ID
	fresh := id == 0
	if fresh {
		src := e.currentBlock()
		base := "part"
		sub := make([]uint8, engine.Sub*engine.Sub*engine.Sub)
		if b := main.World.Block(src); b != nil {
			base, _ = engine.SplitTurn(b.Name)
			if i := strings.LastIndex(base, "#"); i > 0 {
				base = base[:i]
			}
			base += "-part"
		}
		if b := main.World.Block(src); b != nil && b.IsPart() {
			if pd, _, ok := main.World.PartOf(src); ok {
				d = pd
				d.Tags = ""
			}
		} else {
			// the material, with its relief
			tmp := &engine.World{Palette: main.World.Palette}
			if pid := tmp.NewPart("tmp", src); pid != 0 {
				copy(sub, tmp.Palette[pid].Part)
			}
			d.Sub = sub
		}
		if d.Sub == nil {
			d.Sub = sub
		}
		d.Name = e.freeName(base)
	} else {
		var ok bool
		if d, first, ok = main.World.PartOf(id); !ok {
			return
		}
	}
	frames := [][]uint8{append([]uint8(nil), d.Sub...)}
	for _, f := range d.More {
		frames = append(frames, append([]uint8(nil), f...))
	}
	st := &stageState{main: main, name: d.Name, fresh: fresh, first: first, def: d}
	if !e.openCanvas(st, 1, frames, d.FPS) {
		return
	}
	if !fresh && e.inLibrary(d.Name) {
		e.toast(fmt.Sprintf("Editing “%s” for this scene only — Save to library to keep the change for every scene", d.Name))
		return
	}
	e.toast(fmt.Sprintf("Editing part “%s” — click to add voxels, right click to carve, Done to finish", d.Name))
}

// openCanvas opens part st (frames, each (n·Sub)³ voxels) on its stage,
// magnified: n×n×n cells on a floor, each showing its share of the frame
// shown in an entry of its own.
func (e *Editor) openCanvas(st *stageState, n int, frames [][]uint8, fps float64) bool {
	main := st.main
	side := 3 + 2*n // floor cells across
	pal := clonePalette(main.World.Palette)
	w := stageFloor(side, side, 2+n, pal)
	at := [3]int{side / 2, side / 2, 1}
	if n > 1 {
		at = [3]int{side/2 - n/2, side/2 - n/2, 1}
	}
	for o := range n * n * n {
		name := st.name
		if n > 1 {
			name = fmt.Sprintf("%s:%d", st.name, o)
		}
		id := w.NewPart(name, 0)
		if id == 0 {
			e.toast("The palette is full")
			return false
		}
		if n > 1 {
			w.Palette[id].Tags = "piece stage"
		}
		ox, oy, oz := fineCoords(o, n)
		w.Set(at[0]+ox, at[1]+oy, at[2]+oz, id)
		st.parts = append(st.parts, id)
	}
	st.part, st.n, st.frames, st.at = st.parts[0], n, frames, at
	st.before, st.undo, st.redo = e.snapshot(), e.undo, e.redo
	st.angle, st.zoom, st.focus = e.angleTo, e.zoomTo, e.focusTo
	sc := stageScene(main, w)
	zoom := 90.0
	if n > 1 {
		zoom = 52
	}
	half := float64(n) / 2
	sc.Camera = engine.Camera{Angle: main.Camera.Angle, Focus: engine.V(float64(at[0])+half, float64(at[1])+half, float64(at[2])+0.4*float64(n)), Zoom: zoom}
	e.stage = st
	e.undo, e.redo = nil, nil
	e.swapScene(sc)
	e.in = insideState{kind: insidePart, cell: at, n: n, part: st.part, name: st.name, zoom: zoom, focus: sc.Camera.Focus}
	e.insideName.Set(st.name)
	e.partRes.Set(n * engine.Sub)
	e.partCut.Set(n * engine.Sub)
	e.stagePart.Set(true)
	e.stageName.Set(st.name)
	e.frameIdx.Set(0)
	e.frameCount.Set(len(frames))
	if fps <= 0 {
		fps = 6
	}
	e.frameFPS.Set(fps)
	e.framePlay.Set(false)
	e.onion.Set(false)
	e.stamp.Set("")
	e.showSub(frames[0])
	e.changed()
	return true
}

// NewBigPart makes a big part — 2×2×2 cells carved as one block of 8×8×8
// voxels — of the block in the hotbar slot filling it (a part there is
// scaled up, frames and all), and opens it on its stage.
func (e *Editor) NewBigPart() { e.EditBigPart("") }

// EditBigPart opens prefab name, a big part (Scene.IsBigPart), on the
// part's stage as one canvas of 8×8×8 voxels, frame by frame; "" makes a
// new one. Done writes its pieces back: every placed copy follows.
func (e *Editor) EditBigPart(name string) {
	if e.stage != nil {
		e.LeaveStage(true)
	}
	if e.in.kind != insideNone {
		e.Leave()
	}
	main := e.Scene
	var d engine.BigPart
	const r = engine.BigSub
	if name == "" {
		src := e.currentBlock()
		base := "big"
		var subs [][]uint8
		if b := main.World.Block(src); b != nil {
			base, _ = engine.SplitTurn(b.Name)
			if i := strings.LastIndex(base, "#"); i > 0 {
				base = base[:i]
			}
			base += "-big"
			if pd, _, ok := main.World.PartOf(src); ok && b.IsPart() && !b.IsPiece() {
				subs, d.FPS = append([][]uint8{pd.Sub}, pd.More...), pd.FPS
			}
		}
		if subs == nil {
			// the material, with its relief, in every cell
			sub := make([]uint8, engine.Sub*engine.Sub*engine.Sub)
			tmp := &engine.World{Palette: main.World.Palette}
			if mb := main.World.Block(src); mb != nil && !mb.IsPart() {
				if pid := tmp.NewPart("tmp", src); pid != 0 {
					copy(sub, tmp.Palette[pid].Part)
				}
			}
			f := make([]uint8, r*r*r)
			for i := range f {
				x, y, z := fineCoords(i, r)
				f[i] = sub[engine.SubIndex(x%engine.Sub, y%engine.Sub, z%engine.Sub)]
			}
			d.Frames = [][]uint8{f}
		}
		for _, sub := range subs {
			// a part scaled up: each voxel 2×2×2
			f := make([]uint8, r*r*r)
			for i := range f {
				x, y, z := fineCoords(i, r)
				f[i] = sub[engine.SubIndex(x/2, y/2, z/2)]
			}
			d.Frames = append(d.Frames, f)
		}
		d.Name, d.Turn = e.freeBigName(base), true
	} else {
		var ok bool
		if d, ok = main.BigPartOf(name); !ok {
			e.EditPrefab(name)
			return
		}
	}
	frames := make([][]uint8, len(d.Frames))
	for k, f := range d.Frames {
		frames[k] = append([]uint8(nil), f...)
	}
	label := name
	if label == "" {
		label = d.Name
	}
	st := &stageState{main: main, name: label, fresh: name == "", big: d, bigPrefab: name}
	if !e.openCanvas(st, 2, frames, d.FPS) {
		return
	}
	e.toast(fmt.Sprintf("Editing big part “%s” (8×8×8 voxels in 2×2×2 cells) — click to add voxels, right click to carve, Done to finish", label))
}

// freeBigName is a name free for a big part's prefab and its pieces.
func (e *Editor) freeBigName(base string) string {
	name := base
	taken := func(n string) bool {
		return e.Scene.World.Named(n) != 0 || e.Scene.Prefab(n) != nil || e.Scene.World.Named(n+".0") != 0
	}
	for i := 2; taken(name); i++ {
		name = fmt.Sprintf("%s-%d", base, i)
	}
	return name
}

// stageBig is the big part on the stage as it stands.
func (e *Editor) stageBig() engine.BigPart {
	st := e.stage
	e.keepFrame()
	d := st.big
	d.Frames = st.frames
	d.FPS = 0
	if len(st.frames) > 1 {
		d.FPS = e.frameFPS.Peek()
	}
	return d
}

// writeBig writes the big part on the stage to scene main, as its prefab
// (a new one when the stage made it); entries that moved are followed in
// the hotbar.
func (e *Editor) writeBig(main *engine.Scene, st *stageState) error {
	d := e.stageBig()
	name := st.bigPrefab
	if name == "" {
		name = d.Name
	}
	moved, err := main.SetBigPart(name, d)
	if err != nil {
		return err
	}
	st.name = name
	if len(moved) > 0 {
		hb := e.hotbar.Peek()
		for i, v := range hb {
			if to, ok := moved[v]; ok {
				hb[i] = to
			}
		}
		e.hotbar.Set(hb)
	}
	return nil
}

// keepFrame stores the frame shown into the part's frames.
func (e *Editor) keepFrame() {
	st := e.stage
	if st == nil || st.part == 0 {
		return
	}
	copy(st.frames[e.frameIdx.Peek()], e.shownFull())
}

// showFrame shows frame k of the part on the stage, keeping the one shown
// if keep.
func (e *Editor) showFrame(k int, keep bool) {
	st := e.stage
	if st == nil || st.part == 0 {
		return
	}
	if keep {
		e.keepFrame()
	}
	k = ((k % len(st.frames)) + len(st.frames)) % len(st.frames)
	e.showSub(st.frames[k])
	e.frameIdx.Set(k)
	e.frameCount.Set(len(st.frames))
	e.iconsChanged()
	e.changed()
}

// addFrame puts a copy of the frame shown after it, and shows the copy.
func (e *Editor) addFrame() {
	st := e.stage
	if st == nil || st.part == 0 {
		return
	}
	e.framePlay.Set(false)
	e.keepFrame()
	k := e.frameIdx.Peek()
	cp := append([]uint8(nil), st.frames[k]...)
	st.frames = append(st.frames[:k+1], append([][]uint8{cp}, st.frames[k+1:]...)...)
	e.showFrame(k+1, false)
}

// dropFrame removes the frame shown, unless it is the only one.
func (e *Editor) dropFrame() {
	st := e.stage
	if st == nil || st.part == 0 || len(st.frames) < 2 {
		return
	}
	e.framePlay.Set(false)
	k := e.frameIdx.Peek()
	st.frames = append(st.frames[:k], st.frames[k+1:]...)
	e.showFrame(min(k, len(st.frames)-1), false)
}

// playFrames steps the part's frames at its fps while the preview plays.
func (e *Editor) playFrames() {
	st := e.stage
	if st == nil || st.part == 0 || !e.framePlay.Peek() || len(st.frames) < 2 {
		return
	}
	if k := int(e.now*e.frameFPS.Peek()) % len(st.frames); k != e.frameIdx.Peek() {
		e.showFrame(k, true)
	}
}

// writePart writes part d to scene main: as a new part when the stage
// made it, else over the part it came from, which may move (the hotbar
// follows). st.first is where it is after.
func (e *Editor) writePart(main *engine.Scene, st *stageState, d engine.PartDef) error {
	w := main.World
	if st.first == 0 {
		at := len(w.Palette)
		if err := w.AddPart(d); err != nil {
			return err
		}
		st.first = engine.ID(at)
		return nil
	}
	old := st.first
	n := (1 + len(st.def.More))
	stride := 1
	if st.def.Turn {
		stride = 4
	}
	at, err := main.SetPart(old, d)
	if err != nil {
		return err
	}
	st.first = at
	if at != old {
		hb := e.hotbar.Peek()
		for i, v := range hb {
			if v >= old && int(v) < int(old)+n*stride {
				hb[i] = at + (v-old)%engine.ID(stride)
			}
		}
		e.hotbar.Set(hb)
	}
	return nil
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
	big := st.n > 1
	if keep && big {
		if err := e.writeBig(main, st); err != nil {
			e.toast("The big part was not written: " + err.Error())
			keep = false
		}
	} else if keep && st.part != 0 {
		d, _ := e.stageDef()
		if err := e.writePart(main, st, d); err != nil {
			e.toast("The part was not written: " + err.Error())
			keep = false
		}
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
	e.framePlay.Set(false)
	e.partCut.Set(engine.Sub)
	e.partRes.Set(engine.Sub)
	e.undo, e.redo = st.undo, st.redo
	if keep {
		e.undo = append(e.undo, st.before)
		e.redo = nil
	}
	e.swapScene(main)
	e.angleTo, e.zoomTo, e.focusTo = st.angle, st.zoom, st.focus
	main.Camera.Angle, main.Camera.Zoom, main.Camera.Focus = st.angle, st.zoom, st.focus
	switch {
	case big && keep:
		// ready to place
		e.stamp.Set(st.name)
		e.rot.Set(0)
		e.tool.Set(ToolPen)
		e.palTab.Set(2)
		e.paletteVer.Set(e.paletteVer.Peek() + 1)
		e.toast(fmt.Sprintf("Big part “%s” written — click to place it; every copy follows", st.name))
	case big && st.fresh:
		e.toast("New big part dropped")
	case big:
		e.toast("Big part left as it was")
	case st.part != 0 && keep:
		// ready to place
		hb := e.hotbar.Peek()
		hb[e.slot.Peek()] = st.first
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
	e.iconsChanged()
	e.paletteVer.Set(e.paletteVer.Peek() + 1)
	e.changed()
}
