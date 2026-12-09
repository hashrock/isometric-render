package editor

import (
	"fmt"
	"image"
	"image/gif"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hashrock/isometric-render/engine"
)

// flat makes a 16×16 grass floor scene with the cat on it.
func flat() *engine.Scene {
	s := engine.NewScene(16, 16, 8)
	s.World.Fill(0, 0, 0, 15, 15, 0, engine.BGrass)
	s.Camera = engine.Camera{Focus: engine.V(8, 8, 1), Zoom: 24}
	s.Entities = []engine.Entity{{Name: "cat", Sprite: s.AddCat(), Pos: engine.V(4.5, 4.5, 1), Facing: 90, Silhouette: true}}
	return s
}

type rig struct {
	t  *testing.T
	e  *Editor
	tt *ui.Tester
}

func newRig(t *testing.T, s *engine.Scene) *rig {
	e := New(s, "")
	e.Sync = true
	tt := ui.NewTester(e.View, 1200, 800)
	r := &rig{t, e, tt}
	r.steps(3)
	return r
}

// steps runs n frames of 1/60 s, so the game loop updates.
func (r *rig) steps(n int) {
	for range n {
		r.tt.Advance(time.Second / 60)
	}
}

// at returns the window point where world point p shows.
func (r *rig) at(p engine.Vec3) ui.Point {
	v := r.e.view()
	x, y := r.e.toDIP(&v, p)
	return ui.Point{X: x, Y: y}
}

func (r *rig) click(p engine.Vec3, button int) {
	pt := r.at(p)
	r.tt.MoveTo(pt)
	r.steps(1)
	r.tt.PressButton(pt, button, 1)
	r.steps(1)
	r.tt.ReleaseButton(pt, button)
	r.steps(2)
}

func (r *rig) key(k ui.Key) {
	r.tt.KeyPress(0, k)
	r.steps(1)
	r.tt.KeyRelease(0, k)
	r.steps(1)
}

func (r *rig) shot(name string) {
	if os.Getenv("SHOTS") == "" {
		return
	}
	os.MkdirAll("../out/test", 0o755)
	f, _ := os.Create("../out/test/" + name + ".png")
	defer f.Close()
	png.Encode(f, r.tt.Image())
}

func TestPlaceRemoveUndo(t *testing.T) {
	r := newRig(t, flat())
	w := r.e.Scene.World
	top := engine.V(8.5, 8.5, 1) // the top face of block 8,8,0
	r.click(top, 0)
	if got := w.Get(8, 8, 1); got != engine.BGrass {
		t.Fatalf("left click placed %d at 8,8,1, want grass", got)
	}
	r.shot("placed")
	// now the cursor is over the new block's top: right click removes it
	r.click(engine.V(8.5, 8.5, 2), 1)
	if w.Solid(8, 8, 1) {
		t.Fatalf("right click did not remove 8,8,1")
	}
	r.tt.Key(ui.Cmd, ui.KeyZ)
	r.steps(1)
	if !w.Solid(8, 8, 1) {
		t.Fatalf("undo did not bring back 8,8,1")
	}
	// hotbar slot 3 is stone
	r.key(ui.Key3)
	if r.e.slot.Peek() != 2 {
		t.Fatalf("key 3 chose slot %d", r.e.slot.Peek())
	}
	r.click(engine.V(5.5, 8.5, 1), 0)
	if got := w.Get(5, 8, 1); got != engine.BStone {
		t.Fatalf("placed %d, want stone", got)
	}
}

func TestSideFacePlacement(t *testing.T) {
	s := flat()
	s.World.Fill(8, 8, 1, 8, 8, 3, engine.BStone) // a pillar
	r := newRig(t, s)
	// the +X face of the pillar's middle block, seen from the default view
	r.click(engine.V(9, 8.5, 2.5), 0)
	if !r.e.Scene.World.Solid(9, 8, 2) {
		t.Fatalf("clicking the +X face did not place at 9,8,2")
	}
}

func TestDragPaintsOnAPlane(t *testing.T) {
	r := newRig(t, flat())
	w := r.e.Scene.World
	a, b := r.at(engine.V(3.5, 10.5, 1)), r.at(engine.V(9.5, 10.5, 1))
	r.tt.MoveTo(a)
	r.steps(1)
	r.tt.PressButton(a, 0, 1)
	r.steps(1)
	for i := 1; i <= 12; i++ {
		p := ui.Point{X: a.X + (b.X-a.X)*float32(i)/12, Y: a.Y + (b.Y-a.Y)*float32(i)/12}
		r.tt.MoveTo(p)
		r.steps(1)
	}
	r.tt.ReleaseButton(b, 0)
	r.steps(2)
	for x := 3; x <= 9; x++ {
		if !w.Solid(x, 10, 1) {
			t.Errorf("drag skipped %d,10,1", x)
		}
		if w.Solid(x, 10, 2) {
			t.Errorf("drag stacked up at %d,10,2", x)
		}
	}
	r.shot("drag")
}

func TestRectTool(t *testing.T) {
	r := newRig(t, flat())
	r.key(ui.KeyF)
	if r.e.tool.Peek() != ToolRect {
		t.Fatal("F did not choose the rect tool")
	}
	a, b := r.at(engine.V(2.5, 2.5, 1)), r.at(engine.V(5.5, 4.5, 1))
	r.tt.MoveTo(a)
	r.steps(1)
	r.tt.PressButton(a, 0, 1)
	r.steps(1)
	r.tt.MoveTo(b)
	r.steps(2)
	r.tt.ReleaseButton(b, 0)
	r.steps(2)
	n := 0
	for y := 2; y <= 4; y++ {
		for x := 2; x <= 5; x++ {
			if r.e.Scene.World.Solid(x, y, 1) {
				n++
			}
		}
	}
	if n != 12 {
		t.Fatalf("rect filled %d of 12 cells", n)
	}
}

func TestLayerMode(t *testing.T) {
	r := newRig(t, flat())
	r.key(ui.KeyBracketRight)
	r.key(ui.KeyBracketRight)
	r.key(ui.KeyBracketRight)
	if !r.e.planeMode.Peek() || r.e.layer.Peek() != 3 {
		t.Fatalf("layer mode %v at %d", r.e.planeMode.Peek(), r.e.layer.Peek())
	}
	r.click(engine.V(6.5, 6.5, 3), 0)
	if !r.e.Scene.World.Solid(6, 6, 3) {
		t.Fatal("layer click did not place at z=3")
	}
	r.shot("layer")
}

func TestLightsAndCats(t *testing.T) {
	r := newRig(t, flat())
	r.key(ui.KeyL)
	r.click(engine.V(10.5, 10.5, 1), 0)
	if len(r.e.Scene.Lights) != 1 {
		t.Fatalf("%d lights after a light click", len(r.e.Scene.Lights))
	}
	r.click(engine.V(10.5, 10.5, 1), 1)
	if len(r.e.Scene.Lights) != 0 {
		t.Fatalf("right click left %d lights", len(r.e.Scene.Lights))
	}
	r.key(ui.KeyP)
	r.click(engine.V(12.5, 6.5, 1), 0)
	if n := len(r.e.Scene.Entities); n != 2 || r.e.Scene.Entities[1].Sprite != "cat" {
		t.Fatalf("%d entities after placing a cat", n)
	}
	r.click(engine.V(12.5, 6.5, 1), 1)
	if n := len(r.e.Scene.Entities); n != 1 {
		t.Fatalf("right click left %d cats", n)
	}
	r.e.Undo()
	if n := len(r.e.Scene.Entities); n != 2 {
		t.Fatalf("undo brought back %d cats, want 2", n)
	}
}

func TestRotateAndZoom(t *testing.T) {
	r := newRig(t, flat())
	r.key(ui.KeyE)
	r.steps(60)
	if a := r.e.Scene.Camera.Angle; math.Abs(a-90) > 0.01 {
		t.Fatalf("angle %v after E, want 90", a)
	}
	z := r.e.Scene.Camera.Zoom
	r.key(ui.KeyEqual)
	r.steps(40)
	if r.e.Scene.Camera.Zoom <= z {
		t.Fatalf("zoom did not grow: %v", r.e.Scene.Camera.Zoom)
	}
	// placing still lands where the cursor is after rotating
	r.click(engine.V(8.5, 8.5, 1), 0)
	if !r.e.Scene.World.Solid(8, 8, 1) {
		t.Fatal("placing after rotation missed")
	}
	r.shot("rotated")
}

func TestPlayWalksAndCollides(t *testing.T) {
	s := flat()
	s.World.Fill(7, 0, 1, 7, 15, 3, engine.BStone) // a wall three cells high at x=7
	r := newRig(t, s)
	r.tt.KeyPress(ui.Shift, ui.KeyTab)
	r.steps(1)
	r.tt.KeyRelease(ui.Shift, ui.KeyTab)
	r.steps(1)
	if !r.e.playing.Peek() {
		t.Fatal("⇧Tab did not start play")
	}
	h := r.e.hero()
	start := h.Pos
	// walk toward +X: in the default view +X is screen right-down
	r.tt.KeyPress(0, ui.KeyD)
	r.tt.KeyPress(0, ui.KeyS)
	r.steps(150)
	r.tt.KeyRelease(0, ui.KeyD)
	r.tt.KeyRelease(0, ui.KeyS)
	r.steps(5)
	if h.Pos.X <= start.X+1 {
		t.Fatalf("hero did not walk: %v → %v", start, h.Pos)
	}
	if h.Pos.X > 7-0.4 {
		t.Fatalf("hero walked through the wall: %v", h.Pos)
	}
	if h.Pos.Z != 1 {
		t.Fatalf("hero not on the ground: z=%v", h.Pos.Z)
	}
	r.shot("play")
	// two cells (what was a block) are a step: lower the wall and walk over it
	s.World.Fill(7, 0, 3, 7, 15, 3, engine.BAir)
	r.e.changed()
	r.tt.KeyPress(0, ui.KeyD)
	r.tt.KeyPress(0, ui.KeyS)
	r.steps(90)
	r.tt.KeyRelease(0, ui.KeyD)
	r.tt.KeyRelease(0, ui.KeyS)
	r.steps(30)
	if h.Pos.X < 7.5 {
		t.Fatalf("hero did not step over a one-block ledge: %v", h.Pos)
	}
	r.tt.KeyPress(ui.Shift, ui.KeyTab)
	r.steps(1)
	r.tt.KeyRelease(ui.Shift, ui.KeyTab)
	r.steps(1)
	if r.e.playing.Peek() {
		t.Fatal("⇧Tab did not stop play")
	}
}

// TestAsyncPipeline runs bakes and renders on goroutines, as the app does,
// and checks the viewport gets a frame and follows an edit.
func TestAsyncPipeline(t *testing.T) {
	e := New(flat(), "")
	tt := ui.NewTester(e.View, 1200, 800)
	wait := func(cond func() bool) bool {
		for range 300 {
			tt.Advance(time.Second / 60)
			if cond() {
				return true
			}
			time.Sleep(5 * time.Millisecond)
		}
		return false
	}
	if !wait(func() bool { return e.frame != nil }) {
		t.Fatal("no frame from the async renderer")
	}
	first := e.frame
	e.checkpoint()
	e.Scene.World.Set(8, 8, 1, engine.BLamp)
	e.changed()
	if !wait(func() bool { return e.frame != first && e.frame.bake.world.Get(8, 8, 1) == engine.BLamp }) {
		t.Fatal("the frame did not follow the edit")
	}
	if !wait(func() bool { return e.frame.bake.high }) {
		t.Fatal("no high quality refinement")
	}
}

// TestGPUViewport draws the viewport with the shader (interpreted, as MyGo
// does without a GPU) and places a block through it.
func TestGPUViewport(t *testing.T) {
	e := New(flat(), "")
	e.Sync, e.ForceGPU = true, true
	tt := ui.NewTester(e.View, 900, 560)
	r := &rig{t, e, tt}
	r.steps(2)
	if !e.usingGPU {
		t.Fatal("the viewport did not draw with the shader")
	}
	r.click(engine.V(8.5, 8.5, 1), 0)
	if !e.Scene.World.Solid(8, 8, 1) {
		t.Fatal("placing through the GPU viewport missed")
	}
	r.steps(1)
	r.shot("gpu-viewport")
	img := tt.Image()
	// the viewport is not blank: the floor's green shows in its middle
	vr, _ := tt.Find("Viewport")
	c := img.RGBAAt(int(vr.X+vr.W/2), int(vr.Y+vr.H/2))
	if c.G < 60 || c.G < c.B {
		t.Fatalf("viewport center %v is not the lit floor", c)
	}
}

// hover moves the pointer over world point p and lets a frame pass.
func (r *rig) hover(p engine.Vec3) {
	r.tt.MoveTo(r.at(p))
	r.steps(2)
}

func (r *rig) drag(a, b engine.Vec3, button int) {
	pa, pb := r.at(a), r.at(b)
	r.tt.MoveTo(pa)
	r.steps(1)
	r.tt.PressButton(pa, button, 1)
	r.steps(1)
	for i := 1; i <= 6; i++ {
		f := float32(i) / 6
		r.tt.MoveTo(ui.Point{X: pa.X + (pb.X-pa.X)*f, Y: pa.Y + (pb.Y-pa.Y)*f})
		r.steps(1)
	}
	r.tt.ReleaseButton(pb, button)
	r.steps(2)
}

// TestCarvePart turns a block into a part with Enter, carves a sub-voxel
// out of it, and sees every copy of the part follow.
func TestCarvePart(t *testing.T) {
	s := flat()
	s.World.Set(8, 8, 1, engine.BStone)
	s.World.Set(4, 8, 1, engine.BStone)
	r := newRig(t, s)
	w := r.e.Scene.World
	r.hover(engine.V(8.5, 8.5, 2))
	r.key(ui.KeyEnter)
	id := w.Get(8, 8, 1)
	bt := w.Block(id)
	if r.e.in.kind != insidePart || bt == nil || !bt.IsPart() {
		t.Fatalf("Enter did not open a part: %+v", r.e.in)
	}
	// a copy elsewhere
	w.Set(4, 8, 1, id)
	r.e.changed()
	// erase the top middle sub-voxels: the cursor is on the cell's top
	r.key(ui.KeyX)
	r.click(engine.V(8.4, 8.4, 2), 0)
	r.click(engine.V(8.6, 8.6, 2), 0)
	n := 0
	for _, m := range bt.Part {
		if m == 0 {
			n++
		}
	}
	if n < 2 {
		t.Fatalf("erasing inside the part removed %d sub-voxels", n)
	}
	// placing on a carved floor puts a sub-voxel back, inside the cell
	r.key(ui.KeyB)
	r.key(ui.Key4) // planks
	r.click(engine.V(8.4, 8.4, 1+(engine.Sub-1.0)/engine.Sub), 0)
	planks := 0
	for _, m := range bt.Part {
		if engine.ID(m) == engine.BPlanks {
			planks++
		}
	}
	if planks != 1 {
		t.Fatalf("placing inside the part set %d planks", planks)
	}
	if w.Get(4, 8, 1) != id {
		t.Fatal("the copy lost its part")
	}
	r.shot("carve-part")
	r.key(ui.KeyEscape)
	if r.e.in.kind != insideNone {
		t.Fatal("Esc did not leave the part")
	}
	// undo goes back step by step to the plain stone
	for range 6 {
		r.tt.Key(ui.Cmd, ui.KeyZ)
		r.steps(1)
	}
	if w.Get(8, 8, 1) != engine.BStone {
		t.Fatalf("undo did not bring the stone back: %d", w.Get(8, 8, 1))
	}
}

// TestPrefabs places library prefabs, turns one, edits one copy inside
// and sees the others change, and boxes blocks into a new prefab.
func TestPrefabs(t *testing.T) {
	s := flat()
	s.AddLibraryPrefabs()
	r := newRig(t, s)
	sc := r.e.Scene
	r.e.stamp.Set("streetlamp")
	r.click(engine.V(4.5, 4.5, 1), 0)
	r.key(ui.KeyR)
	r.click(engine.V(10.5, 4.5, 1), 0)
	if len(sc.Instances) != 2 || sc.Instances[1].Rot != 1 {
		t.Fatalf("instances %+v", sc.Instances)
	}
	// a lamp is 2×2 cells across and 8 tall, its head in the top two
	head := func(x0 int) int {
		n := 0
		for z := 7; z <= 8; z++ {
			for y := 4; y <= 5; y++ {
				for x := x0; x <= x0+1; x++ {
					if r.e.built.Solid(x, y, z) {
						n++
					}
				}
			}
		}
		return n
	}
	if head(4) == 0 || head(10) == 0 || !r.e.built.Solid(4, 4, 3) {
		t.Fatal("the lamps are not in the built world")
	}
	// edit one lamp: take off its head; the other loses it too
	r.e.stamp.Set("")
	r.hover(engine.V(4.5, 4.5, 3.5))
	r.key(ui.KeyEnter)
	if r.e.in.kind != insidePrefab {
		t.Fatalf("Enter did not open the prefab: %+v", r.e.in)
	}
	for z := 7; z <= 8; z++ {
		for y := 4; y <= 5; y++ {
			for x := 4; x <= 5; x++ {
				r.e.setCell([3]int{x, y, z}, 0)
			}
		}
	}
	r.e.changed()
	if head(4) != 0 {
		t.Fatal("could not edit the prefab")
	}
	if head(10) != 0 {
		t.Fatal("the other lamp kept its head")
	}
	r.key(ui.KeyEscape)
	// right click on an instance removes it
	r.click(engine.V(10.5, 4.5, 3.5), 1)
	if len(sc.Instances) != 1 {
		t.Fatalf("right click left %d instances", len(sc.Instances))
	}
	// box a little wall into a prefab with the pick tool
	sc.World.Fill(2, 10, 1, 5, 10, 2, engine.BBrick)
	r.e.changed()
	r.key(ui.KeyI)
	r.drag(engine.V(2.5, 10.5, 3), engine.V(5.5, 10.5, 3), 0)
	pf := sc.Prefab("kit")
	if pf == nil || sc.World.Solid(3, 10, 1) || !r.e.built.Solid(3, 10, 1) {
		t.Fatalf("no prefab made: %+v", sc.Prefabs[len(sc.Prefabs)-1].Name)
	}
	if r.e.stamp.Peek() != "kit" {
		t.Fatal("the new prefab is not ready to place")
	}
	r.click(engine.V(9.5, 12.5, 1), 0)
	if !r.e.built.Solid(9, 12, 2) {
		t.Fatal("placing the new prefab put nothing down")
	}
	r.e.palTab.Set(2)
	r.steps(2)
	r.shot("prefabs")
	if _, ok := r.tt.Find("kit"); !ok {
		t.Fatal("the prefab tab does not list the new prefab")
	}
}

// TestTurnedParts places a chair turned with R.
func TestTurnedParts(t *testing.T) {
	r := newRig(t, flat())
	w := r.e.Scene.World
	chair := w.Named("chair.0") // a piece of the library's chair
	hb := r.e.hotbar.Peek()
	hb[0] = chair
	r.e.hotbar.Set(hb)
	r.key(ui.KeyR)
	r.click(engine.V(8.5, 8.5, 1), 0)
	if got := w.Palette[w.Get(8, 8, 1)].Name; got != "chair.0@w" {
		t.Fatalf("placed %q", got)
	}
	r.e.palTab.Set(1)
	r.steps(2)
	r.shot("parts-tab")
}

// TestExport writes the view as a PNG at twice its size.
func TestExport(t *testing.T) {
	r := newRig(t, flat())
	p := filepath.Join(t.TempDir(), "shot.png")
	r.e.Export(p, 1, 0)
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := r.e.exportSize(1); img.Bounds().Dx() != w || img.Bounds().Dy() != h || w != 2*r.e.viewPx[0] {
		t.Fatalf("exported %v, want %d×%d", img.Bounds(), w, h)
	}
	if r.e.exporting.Peek() != -1 {
		t.Fatal("export still shows progress")
	}
	// the export panel opens from the toolbar
	if err := r.tt.Click("Export"); err != nil {
		t.Fatal(err)
	}
	r.steps(2)
	r.shot("export-panel")
	if _, ok := r.tt.Find("Export quality"); !ok {
		t.Fatal("the export panel did not open")
	}
}

// TestWeatherToggle: the weather switch reaches the scene and the picture.
func TestWeatherToggle(t *testing.T) {
	r := newRig(t, flat())
	if err := r.tt.Click("Rain"); err != nil {
		t.Fatal(err)
	}
	r.steps(3)
	if r.e.Scene.Weather.Kind != "rain" {
		t.Fatalf("weather is %q after clicking Rain", r.e.Scene.Weather.Kind)
	}
	if r.e.frame == nil || r.e.frame.key.weather.Kind != "rain" {
		t.Fatal("the picture was not drawn with rain")
	}
	r.shot("weather-rain")
	if err := r.tt.Click("Clear"); err != nil {
		t.Fatal(err)
	}
	r.steps(2)
	if r.e.Scene.Weather.Kind != "" {
		t.Fatal("Clear did not stop the rain")
	}
}

// TestExportGIF writes a looping GIF of the view, and the panel offers it.
func TestExportGIF(t *testing.T) {
	r := newRig(t, flat())
	r.e.Scene.Weather.Kind = "snow"
	p := filepath.Join(t.TempDir(), "loop.gif")
	r.e.ExportGIF(p, 0, 0, 1)
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gif.DecodeAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != 13 || g.Image[0].Bounds().Dx() != r.e.viewPx[0] {
		t.Fatalf("%d frames of %v", len(g.Image), g.Image[0].Bounds())
	}
	if err := r.tt.Click("Export"); err != nil {
		t.Fatal(err)
	}
	r.steps(2)
	if err := r.tt.Click("GIF"); err != nil {
		t.Fatal(err)
	}
	r.steps(2)
	r.shot("export-gif-panel")
	if _, ok := r.tt.Find("GIF length"); !ok {
		t.Fatal("the GIF length choice did not show")
	}
}

// TestPaintTool: Paint swaps the blocks of a surface for the slot's, and
// adds none; a drag paints across it; right click takes a block.
func TestPaintTool(t *testing.T) {
	r := newRig(t, flat())
	w := r.e.Scene.World
	r.key(ui.KeyV)
	if r.e.tool.Peek() != ToolPaint {
		t.Fatal("V did not choose Paint")
	}
	r.key(ui.Key3) // stone
	r.click(engine.V(8.5, 8.5, 1), 0)
	if w.Get(8, 8, 0) != engine.BStone || w.Get(8, 8, 1) != 0 {
		t.Fatalf("painted %d under, %d over; want stone under, nothing over", w.Get(8, 8, 0), w.Get(8, 8, 1))
	}
	r.drag(engine.V(3.5, 3.5, 1), engine.V(3.5, 7.5, 1), 0)
	n := 0
	for y := 3; y <= 7; y++ {
		if w.Get(3, y, 0) == engine.BStone {
			n++
		}
		if w.Get(3, y, 1) != 0 {
			t.Fatal("a drag of Paint added blocks")
		}
	}
	if n < 4 {
		t.Fatalf("a drag painted %d of 5 cells", n)
	}
	r.tt.Key(ui.Cmd, ui.KeyZ)
	r.steps(1)
	if w.Get(3, 5, 0) != engine.BGrass {
		t.Fatal("undo did not take the paint back")
	}
	// right click takes what is there into the slot
	r.key(ui.Key1)
	r.click(engine.V(8.5, 8.5, 1), 1)
	if r.e.currentBlock() != engine.BStone {
		t.Fatalf("right click took %d", r.e.currentBlock())
	}
}

// TestPrefabStage: a prefab edited alone on its stage changes every copy
// when done, nothing when discarded, and undoes in one step.
func TestPrefabStage(t *testing.T) {
	s := flat()
	s.AddLibraryPrefabs()
	r := newRig(t, s)
	main := r.e.Scene
	r.e.stamp.Set("streetlamp")
	r.click(engine.V(4.5, 4.5, 1), 0)
	r.click(engine.V(10.5, 4.5, 1), 0)
	before := append(engine.Cells(nil), main.Prefab("streetlamp").Vox...)
	size := main.Prefab("streetlamp").Size

	r.e.EditPrefab("streetlamp")
	r.steps(2)
	st := r.e.stage
	if st == nil || r.e.Scene == main || r.e.stageName.Peek() != "streetlamp" {
		t.Fatal("the stage did not open")
	}
	r.shot("prefab-stage")
	// paint its post (its lowest cell) and widen it by one
	sw := r.e.Scene.World
	post := [3]int{-1, -1, -1}
	for y := range size[1] {
		for x := range size[0] {
			if sw.Get(st.at[0]+x, st.at[1]+y, st.at[2]) != 0 && post[0] < 0 {
				post = [3]int{st.at[0] + x, st.at[1] + y, st.at[2]}
			}
		}
	}
	if post[0] < 0 {
		t.Fatal("the lamp is not on the stage")
	}
	if !r.e.replaceCell(post, engine.BCrystal) {
		t.Fatal("could not paint the post")
	}
	r.e.resizeStage(0, 1)
	r.e.LeaveStage(true)
	r.steps(2)
	p := main.Prefab("streetlamp")
	if r.e.Scene != main || p.Size[0] != size[0]+1 {
		t.Fatalf("back in the scene %v, size %v", r.e.Scene == main, p.Size)
	}
	if p.Get(post[0]-st.at[0], post[1]-st.at[1], 0) != engine.BCrystal {
		t.Fatal("the painted cell was not written back")
	}
	// both copies follow
	n := 0
	for x := range 16 {
		for y := range 16 {
			if r.e.built.Get(x, y, 1) == engine.BCrystal {
				n++
			}
		}
	}
	if n != 2 {
		t.Fatalf("%d copies show the change, want 2", n)
	}
	// one undo takes it all back
	r.tt.Key(ui.Cmd, ui.KeyZ)
	r.steps(1)
	if q := r.e.Scene.Prefab("streetlamp"); q.Size != size || !slicesEqual(q.Vox, before) {
		t.Fatal("undo did not restore the prefab")
	}
	// discarding leaves it alone
	r.e.EditPrefab("streetlamp")
	r.e.Scene.World.Fill(0, 0, 1, 2, 2, 1, engine.BBrick)
	r.e.changed()
	r.e.LeaveStage(false)
	if q := r.e.Scene.Prefab("streetlamp"); !slicesEqual(q.Vox, before) {
		t.Fatal("discard changed the prefab")
	}
}

func slicesEqual(a, b engine.Cells) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestLookPanel: a look chosen in the panel reaches the scene, is saved
// with it, and is in the exported picture.
func TestLookPanel(t *testing.T) {
	r := newRig(t, flat())
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.png")
	r.e.Export(plain, 1, 0)
	if err := r.tt.Click("Cinema"); err != nil {
		t.Fatal(err)
	}
	r.steps(3)
	if r.e.Scene.Look != (engine.Look{Name: "cinema", Amount: 1, Tilt: engine.DefaultLook.Tilt}) {
		t.Fatalf("look is %+v after clicking Cinema", r.e.Scene.Look)
	}
	r.shot("look-cinema")
	sp := filepath.Join(dir, "scene.json")
	if err := r.e.Scene.Save(sp); err != nil {
		t.Fatal(err)
	}
	back, err := engine.Load(sp)
	if err != nil || back.Look != r.e.Scene.Look {
		t.Fatalf("the look did not survive saving: %+v, %v", back.Look, err)
	}
	styled := filepath.Join(dir, "styled.png")
	r.e.Export(styled, 1, 0)
	read := func(p string) image.Image {
		f, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		img, err := png.Decode(f)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	a, c := read(plain), read(styled)
	if a.Bounds() != c.Bounds() {
		t.Fatalf("the look changed the size: %v, %v", a.Bounds(), c.Bounds())
	}
	// cinema's black bars: the top row is black
	if r0, g0, b0, _ := c.At(c.Bounds().Dx()/2, 1).RGBA(); r0+g0+b0 > 0x300 {
		t.Fatal("no black bar at the top of the exported picture")
	}
	if r0, _, _, _ := a.At(a.Bounds().Dx()/2, 1).RGBA(); r0 < 0x1000 {
		t.Fatal("the plain picture is black at the top")
	}
}

// TestNewPart: the Parts tab's button makes a part of the slot's block
// and opens it alone; carved there and Done, it is in the hotbar to place.
// Discarded, the new part is gone.
func TestNewPart(t *testing.T) {
	r := newRig(t, flat())
	w := r.e.Scene.World
	stone := w.Named("stone")
	hb := r.e.hotbar.Peek()
	hb[r.e.slot.Peek()] = stone
	r.e.hotbar.Set(hb)
	r.e.palTab.Set(1)
	r.steps(2)
	r.shot("parts-empty")
	n := len(w.Palette)
	if err := r.tt.Click("New part"); err != nil {
		t.Fatal(err)
	}
	r.steps(3)
	st := r.e.stage
	if st == nil || st.part == 0 || r.e.in.kind != insidePart {
		t.Fatal("the new part did not open on its stage")
	}
	full := func() int {
		c := 0
		for _, v := range r.e.Scene.World.Palette[st.part].Part {
			if v != 0 {
				c++
			}
		}
		return c
	}
	before := full()
	// carve the top corner nearest the viewer
	a := st.at
	r.click(engine.V(float64(a[0])+0.9, float64(a[1])+0.9, float64(a[2])+1), 1)
	r.steps(2)
	r.shot("part-stage")
	if full() != before-1 {
		t.Fatalf("carving left %d of %d voxels", full(), before)
	}
	r.key(ui.KeyEscape) // stays: a part on its stage is left with Done
	if r.e.stage == nil {
		t.Fatal("Esc left the part's stage")
	}
	if err := r.tt.Click("Done"); err != nil {
		t.Fatal(err)
	}
	r.steps(2)
	w = r.e.Scene.World
	if r.e.stage != nil || len(w.Palette) != n+1 || !w.Palette[n].IsPart() {
		t.Fatalf("Done did not bring the part back: %d entries, was %d", len(w.Palette), n)
	}
	if r.e.currentBlock() != engine.ID(n) {
		t.Fatal("the new part is not in the hotbar slot")
	}
	r.click(engine.V(8.5, 8.5, 1), 0)
	if w.Get(8, 8, 1) != engine.ID(n) {
		t.Fatal("the new part was not placed")
	}
	r.steps(2)
	r.shot("parts-mine")
	if _, ok := r.tt.Find("stone-part"); !ok {
		t.Fatal("the Parts tab does not list the new part")
	}
	// a second one, discarded
	if err := r.tt.Click("New part"); err != nil {
		t.Fatal(err)
	}
	r.steps(2)
	if err := r.tt.Click("Discard"); err != nil {
		t.Fatal(err)
	}
	if len(r.e.Scene.World.Palette) != n+1 {
		t.Fatal("a discarded new part stayed")
	}
}

// TestAnimatedPart: frames made on the part's stage animate the part, and
// opened again with a frame removed it stops, its placed copies following.
func TestAnimatedPart(t *testing.T) {
	r := newRig(t, flat())
	stone := r.e.Scene.World.Named("stone")
	hb := r.e.hotbar.Peek()
	hb[r.e.slot.Peek()] = stone
	r.e.hotbar.Set(hb)
	r.e.NewPart()
	r.steps(2)
	a := r.e.stage.at
	carve := func(dx, dy float64) {
		r.click(engine.V(float64(a[0])+dx, float64(a[1])+dy, float64(a[2])+1), 1)
		r.steps(1)
	}
	carve(0.9, 0.9)
	if err := r.tt.Click("Add a frame: a copy of this one, after it"); err != nil {
		t.Fatal(err)
	}
	r.steps(1)
	if r.e.frameCount.Peek() != 2 || r.e.frameIdx.Peek() != 1 {
		t.Fatalf("frames %d, showing %d", r.e.frameCount.Peek(), r.e.frameIdx.Peek())
	}
	carve(0.1, 0.9)
	r.steps(1)
	r.shot("part-frames")
	if err := r.tt.Click("Done"); err != nil {
		t.Fatal(err)
	}
	r.steps(1)
	w := r.e.Scene.World
	id := r.e.currentBlock()
	b := w.Palette[id]
	if b.Frames != 2 || b.FPS <= 0 {
		t.Fatalf("the part has %d frames at %g fps", b.Frames, b.FPS)
	}
	f1 := w.Palette[w.FrameOf(id, 1)].Part
	if string(b.Part) == string(f1) {
		t.Fatal("the frames are the same")
	}
	r.click(engine.V(8.5, 8.5, 1), 0)
	if w.Get(8, 8, 1) != id || !w.Animated() {
		t.Fatal("the animated part was not placed")
	}
	// again, down to one frame
	r.e.EditPart(id)
	r.steps(1)
	if r.e.frameCount.Peek() != 2 {
		t.Fatalf("reopened with %d frames", r.e.frameCount.Peek())
	}
	r.e.dropFrame()
	if err := r.tt.Click("Done"); err != nil {
		t.Fatal(err)
	}
	r.steps(1)
	w = r.e.Scene.World
	v := w.Get(8, 8, 1)
	if v == id || w.Palette[v].Frames > 1 || r.e.currentBlock() != v {
		t.Fatalf("after removing a frame the placed copy is %d (was %d), %d frames", v, id, w.Palette[v].Frames)
	}
}

// TestMain keeps the tests off the user's own library.
func TestMain(m *testing.M) {
	dir, _ := os.MkdirTemp("", "isoforge-library")
	os.Setenv("ISOFORGE_LIBRARY", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// stonePart opens a new animated part cut from stone on its stage, one
// voxel carved in its second frame.
func stonePart(r *rig) {
	stone := r.e.Scene.World.Named("stone")
	hb := r.e.hotbar.Peek()
	hb[r.e.slot.Peek()] = stone
	r.e.hotbar.Set(hb)
	r.e.palTab.Set(1)
	r.steps(1)
	if err := r.tt.Click("New part"); err != nil {
		r.t.Fatal(err)
	}
	r.steps(2)
	if err := r.tt.Click("Add a frame: a copy of this one, after it"); err != nil {
		r.t.Fatal(err)
	}
	a := r.e.stage.at
	r.click(engine.V(float64(a[0])+0.9, float64(a[1])+0.9, float64(a[2])+1), 1)
	r.steps(1)
}

// TestLibrary: a part saved to My library shows in another scene's Parts
// tab, and a click adds it to that scene's palette and hotbar.
func TestLibrary(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ISOFORGE_LIBRARY", dir)
	r := newRig(t, flat())
	stonePart(r)
	if err := r.tt.Click("Save to library: keep this part for every scene"); err != nil {
		t.Fatal(err)
	}
	r.steps(2)
	r.shot("part-stage-library")
	b, err := os.ReadFile(filepath.Join(dir, "stone-part.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if d, err := engine.ParsePart(r.e.Scene.World.Palette, string(b)); err != nil || len(d.More) != 1 || d.FPS <= 0 {
		t.Fatalf("the library file has %d more frames at %g fps (%v)", len(d.More), d.FPS, err)
	}
	if err := r.tt.Click("Done"); err != nil {
		t.Fatal(err)
	}
	r.steps(1)
	if _, ok := r.tt.Find("Library: stone-part"); !ok {
		t.Fatal("the saved part is not in MY LIBRARY")
	}

	// another scene
	r2 := newRig(t, flat())
	w := r2.e.Scene.World
	if w.Named("stone-part") != 0 {
		t.Fatal("the new scene has the part already")
	}
	r2.e.palTab.Set(1)
	r2.steps(2)
	r2.shot("parts-library")
	if err := r2.tt.Click("Library: stone-part"); err != nil {
		t.Fatal(err)
	}
	r2.steps(1)
	id := w.Named("stone-part")
	if id == 0 || r2.e.currentBlock() != id || w.Palette[id].Frames != 2 {
		t.Fatalf("clicking the library part gave entry %d, hotbar %d", id, r2.e.currentBlock())
	}
	n := len(w.Palette)
	r2.tt.Click("Library: stone-part") // again: chooses the one there
	r2.steps(1)
	if len(w.Palette) != n {
		t.Fatal("a second click added the part again")
	}
	r2.shot("parts-library-chosen")
	// the hotbar holds a part: New part copies it
	if _, ok := r2.tt.Find("Copy “stone-part” as a new part"); !ok {
		t.Fatal("the New part button does not say it copies")
	}

	// a part of materials the scene lacks is skipped
	os.WriteFile(filepath.Join(dir, "odd.txt"), []byte("name: odd\nlegend: m=unobtanium\nlayer 0\nmmmm\nmmmm\nmmmm\nmmmm\n"), 0o644)
	r2.e.loadLibrary()
	r2.steps(1)
	n = len(w.Palette)
	if err := r2.tt.Click("Library: odd"); err != nil {
		t.Fatal(err)
	}
	r2.steps(1)
	if len(w.Palette) != n || w.Named("odd") != 0 {
		t.Fatal("a part of a missing material was added")
	}
}

// TestPartExportImport: a part's text, as exported, dropped on another
// scene adds the same part, and puts it in the hotbar.
func TestPartExportImport(t *testing.T) {
	r := newRig(t, flat())
	stonePart(r)
	name, text, err := r.e.stagePartText()
	if err != nil || name != "stone-part" {
		t.Fatal(name, err)
	}
	if err := r.tt.Click("Done"); err != nil {
		t.Fatal(err)
	}
	r.steps(1)
	src := r.e.Scene.World
	sid := src.Named(name)
	if got := src.PartText(sid); got != text {
		t.Fatalf("the exported text differs from the part's:\n%s\nvs\n%s", text, got)
	}
	f := filepath.Join(t.TempDir(), "stone-part.txt")
	os.WriteFile(f, []byte(text), 0o644)

	r2 := newRig(t, flat())
	r2.e.dropFiles([]string{f})
	r2.steps(2)
	w := r2.e.Scene.World
	id := w.Named(name)
	if id == 0 || r2.e.currentBlock() != id || r2.e.palTab.Peek() != 1 {
		t.Fatalf("the dropped part is entry %d, hotbar %d", id, r2.e.currentBlock())
	}
	if w.PartText(id) != text {
		t.Fatal("the imported part differs")
	}
	for k := range 2 {
		if string(w.Palette[w.FrameOf(id, k)].Part) != string(src.Palette[src.FrameOf(sid, k)].Part) {
			t.Fatalf("frame %d differs", k)
		}
	}
	// dropped again: written over, not added twice
	n := len(w.Palette)
	r2.e.dropFiles([]string{f})
	if len(w.Palette) != n {
		t.Fatal("a second drop added the part again")
	}
	r2.e.Undo()
	r2.e.Undo()
	if r2.e.Scene.World.Named(name) != 0 {
		t.Fatal("undo did not take the import back")
	}
}

// partCount counts the filled sub-voxels of sub, of material m if m > 0.
func partCount(sub []uint8, m engine.ID) int {
	n := 0
	for _, v := range sub {
		if v != 0 && (m == 0 || engine.ID(v) == m) {
			n++
		}
	}
	return n
}

// TestPartAids: on a part's stage, Clear, Fill and Turn are each one undo
// step; Mirror X places two voxels; the layer cut hides the upper layers
// without losing them; the onion skin leaves the data alone; , and . step
// the frames.
func TestPartAids(t *testing.T) {
	r := newRig(t, flat())
	stone := r.e.Scene.World.Named("stone")
	planks := r.e.Scene.World.Named("planks")
	hb := r.e.hotbar.Peek()
	hb[r.e.slot.Peek()] = stone
	r.e.hotbar.Set(hb)
	r.e.NewPart()
	r.steps(2)
	st := r.e.stage
	a := st.at
	shown := func() []uint8 { return r.e.Scene.World.Palette[st.part].Part }
	full := len(shown())
	if partCount(shown(), 0) != full {
		t.Fatalf("a new stone part has %d of %d voxels", partCount(shown(), 0), full)
	}
	r.shot("part-aids")

	// Clear and Fill, each undone in one step
	if err := r.tt.Click("Clear"); err != nil {
		t.Fatal(err)
	}
	r.steps(1)
	if n := partCount(shown(), 0); n != 0 {
		t.Fatalf("Clear left %d voxels", n)
	}
	r.tt.Key(ui.Cmd, ui.KeyZ)
	r.steps(1)
	if n := partCount(shown(), 0); n != full {
		t.Fatalf("undo after Clear: %d voxels", n)
	}
	if err := r.tt.Click("Material planks"); err != nil { // the material strip
		t.Fatal(err)
	}
	if r.e.currentBlock() != planks {
		t.Fatal("the material strip did not set the slot")
	}
	if err := r.tt.Click("Fill"); err != nil {
		t.Fatal(err)
	}
	r.steps(1)
	if n := partCount(shown(), planks); n != full {
		t.Fatalf("Fill made %d planks", n)
	}
	r.tt.Key(ui.Cmd, ui.KeyZ)
	r.steps(1)
	if n := partCount(shown(), stone); n == 0 || partCount(shown(), planks) != 0 {
		t.Fatalf("undo after Fill: %d stone, %d planks", n, partCount(shown(), planks))
	}

	// Mirror X: one click on the empty floor places two voxels
	r.e.clearFrame()
	r.steps(1)
	if err := r.tt.Click("Mirror X"); err != nil {
		t.Fatal(err)
	}
	r.click(engine.V(float64(a[0])+0.1, float64(a[1])+0.6, float64(a[2])), 0)
	if n := partCount(shown(), 0); n != 2 {
		t.Fatalf("a mirrored click placed %d voxels", n)
	}
	if shown()[engine.SubIndex(0, 2, 0)] == 0 || shown()[engine.SubIndex(3, 2, 0)] == 0 {
		t.Fatalf("the mirrored voxels are not at x 0 and 3: %v", shown()[:16])
	}
	r.shot("part-mirror")
	r.e.mirrorX.Set(false)

	// Turn: the voxel at 0,0,0 moves; undo brings it back
	r.e.clearFrame()
	shown()[engine.SubIndex(0, 0, 0)] = uint8(stone)
	r.e.Scene.World.UpdatePart(st.part)
	before := append([]uint8(nil), shown()...)
	if err := r.tt.Click("Turn"); err != nil {
		t.Fatal(err)
	}
	r.steps(1)
	if want := engine.TurnPart(before); string(shown()) != string(want) || string(shown()) == string(before) {
		t.Fatal("Turn did not turn the frame")
	}
	r.tt.Key(ui.Cmd, ui.KeyZ)
	r.steps(1)
	if string(shown()) != string(before) {
		t.Fatal("undo did not turn it back")
	}

	// the cut: a full frame, two layers shown, the top shown one carved
	r.e.setVisible(stone)
	// keys go to the viewport once it has been clicked: a click on the
	// full part changes nothing
	if err := r.tt.Click("Viewport"); err != nil {
		t.Fatal(err)
	}
	r.steps(1)
	r.key(ui.KeyBracketLeft)
	r.key(ui.KeyBracketLeft)
	if r.e.partCut.Peek() != 2 {
		t.Fatalf("[ [ left %d layers", r.e.partCut.Peek())
	}
	for i, v := range shown() {
		if _, _, z := engine.SubCoords(i); z >= 2 && v != 0 {
			t.Fatal("a hidden layer still shows")
		}
	}
	r.shot("part-cut")
	r.click(engine.V(float64(a[0])+0.9, float64(a[1])+0.9, float64(a[2])+0.5), 1)
	if n := partCount(r.e.shownFull(), 0); n != full-1 {
		t.Fatalf("carving under the cut left %d of %d", n, full)
	}
	// placing on the cut's top does not reach the hidden layers
	r.click(engine.V(float64(a[0])+0.4, float64(a[1])+0.4, float64(a[2])+0.5), 0)
	if n := partCount(r.e.shownFull(), 0); n != full-1 {
		t.Fatalf("placing onto a hidden layer: %d", n)
	}
	// Turn and undo under the cut keep the hidden layers
	r.e.turnFrame()
	r.tt.Key(ui.Cmd, ui.KeyZ)
	r.steps(1)
	if n := partCount(r.e.shownFull(), 0); n != full-1 {
		t.Fatalf("turn and undo under the cut: %d", n)
	}

	// frames: add one, carve it, step with , and . and look at the onion
	if err := r.tt.Click("Add a frame: a copy of this one, after it"); err != nil {
		t.Fatal(err)
	}
	r.steps(1)
	r.e.clearFrame()
	if r.e.frameIdx.Peek() != 1 || r.e.partCut.Peek() != 2 {
		t.Fatalf("frame %d, cut %d", r.e.frameIdx.Peek(), r.e.partCut.Peek())
	}
	saved := r.e.partSnapshot()
	if err := r.tt.Click("Onion skin"); err != nil {
		t.Fatal(err)
	}
	r.steps(2)
	r.hover(engine.V(float64(a[0])+0.5, float64(a[1])+0.5, float64(a[2])))
	r.shot("part-onion")
	r.click(engine.V(float64(a[0])+2.5, float64(a[1])+0.5, float64(a[2])), 0) // the floor: focus, no change
	if now := r.e.partSnapshot(); fmtSnap(now) != fmtSnap(saved) {
		t.Fatal("the onion skin changed the part")
	}
	r.key(ui.KeyComma)
	if r.e.frameIdx.Peek() != 0 || partCount(r.e.shownFull(), 0) != full-1 {
		t.Fatalf(", went to frame %d with %d voxels", r.e.frameIdx.Peek(), partCount(r.e.shownFull(), 0))
	}
	r.key(ui.KeyPeriod)
	if r.e.frameIdx.Peek() != 1 || partCount(r.e.shownFull(), 0) != full/2 {
		t.Fatalf(". went to frame %d with %d voxels", r.e.frameIdx.Peek(), partCount(r.e.shownFull(), 0))
	}

	// Done with layers hidden keeps every one
	if err := r.tt.Click("Done"); err != nil {
		t.Fatal(err)
	}
	r.steps(1)
	w := r.e.Scene.World
	id := r.e.currentBlock()
	if n := partCount(w.Palette[id].Part, 0); n != full-1 {
		t.Fatalf("Done under the cut wrote %d voxels in frame 1", n)
	}
	if n := partCount(w.Palette[w.FrameOf(id, 1)].Part, 0); n != full/2 {
		t.Fatalf("Done under the cut wrote %d voxels in frame 2", n)
	}
	if r.e.partCut.Peek() != engine.Sub {
		t.Fatal("the cut stayed after Done")
	}
}

func fmtSnap(p *partSnap) string {
	out := fmt.Sprint(p.idx, p.cut, p.above)
	for _, f := range p.frames {
		out += string(f)
	}
	return out
}

// TestEditsStayHigh: once lit at high quality, an edit is lit again at
// high quality at once (only what changed), so shadows do not change
// after a drag; a change of the sun goes through a draft first.
func TestEditsStayHigh(t *testing.T) {
	r := newRig(t, flat())
	r.e.quality.Set(true)
	r.e.bakeNow(true)
	r.click(engine.V(8.5, 8.5, 1), 0)
	r.steps(1)
	if b := r.e.baked; b == nil || !b.high || b.gen != r.e.gen {
		t.Fatal("the edit was not lit at high quality at once")
	}
	r.e.Scene.Env.SunAzimuth += 30
	r.e.changed()
	if b := r.e.baked; b.high && b.gen == r.e.gen {
		t.Fatal("a change of the sun was lit at high quality at once")
	}
}

// bigFine returns the world point at the middle of the top face of voxel
// x, y, z (0–7) of the big part on its stage.
func bigTop(r *rig, x, y, z int) engine.Vec3 {
	a := r.e.stage.at
	const u = 1.0 / engine.Sub
	return engine.V(float64(a[0])+(float64(x)+0.5)*u, float64(a[1])+(float64(y)+0.5)*u, float64(a[2])+float64(z+1)*u)
}

// stoneBig opens a new big part of stone on its stage.
func stoneBig(r *rig) {
	stone := r.e.Scene.World.Named("stone")
	hb := r.e.hotbar.Peek()
	hb[r.e.slot.Peek()] = stone
	r.e.hotbar.Set(hb)
	r.e.palTab.Set(1)
	r.steps(2)
	r.shot("parts-new-big")
	if err := r.tt.Click("New big part"); err != nil {
		r.t.Fatal(err)
	}
	r.steps(2)
}

// TestBigPart: a new big part is carved across its cells, given a frame,
// and written back as a prefab of 2×2×2 animated pieces, ready to place;
// one undo takes it back.
func TestBigPart(t *testing.T) {
	r := newRig(t, flat())
	main := r.e.Scene
	n := len(main.World.Palette)
	stoneBig(r)
	st := r.e.stage
	if st == nil || st.n != 2 || len(st.parts) != 8 || r.e.in.kind != insidePart || r.e.in.n != 2 {
		t.Fatal("the big part did not open on its stage")
	}
	const full = engine.BigSub * engine.BigSub * engine.BigSub
	if c := partCount(r.e.shownFull(), 0); c != full {
		t.Fatalf("a new stone big part has %d of %d voxels", c, full)
	}
	// carve the top corners of two cells
	r.click(bigTop(r, 0, 0, 7), 1)
	r.click(bigTop(r, 7, 7, 7), 1)
	f := r.e.shownFull()
	if partCount(f, 0) != full-2 || f[engine.BigIndex(0, 0, 7)] != 0 || f[engine.BigIndex(7, 7, 7)] != 0 {
		t.Fatalf("carving left %d voxels", partCount(f, 0))
	}
	// in the cells' own entries: octants 4 and 7
	pal := r.e.Scene.World.Palette
	if pal[st.parts[4]].Part[engine.SubIndex(0, 0, 3)] != 0 || pal[st.parts[7]].Part[engine.SubIndex(3, 3, 3)] != 0 {
		t.Fatal("the carved voxels are not in their cells")
	}
	r.shot("big-part-stage")
	if err := r.tt.Click("Add a frame: a copy of this one, after it"); err != nil {
		t.Fatal(err)
	}
	r.steps(1)
	r.click(bigTop(r, 7, 0, 7), 1)
	if r.e.frameCount.Peek() != 2 || partCount(r.e.shownFull(), 0) != full-3 {
		t.Fatalf("frame 2: %d frames, %d voxels", r.e.frameCount.Peek(), partCount(r.e.shownFull(), 0))
	}
	r.e.stepFrame(-1)
	if partCount(r.e.shownFull(), 0) != full-2 {
		t.Fatal("frame 1 changed")
	}
	if err := r.tt.Click("Done"); err != nil {
		t.Fatal(err)
	}
	r.steps(2)
	if r.e.stage != nil || r.e.Scene != main {
		t.Fatal("Done did not go back to the scene")
	}
	name := r.e.stamp.Peek()
	if name != "stone-big" || !main.IsBigPart(name) || r.e.palTab.Peek() != 2 {
		t.Fatalf("stamp %q, big %v", name, main.IsBigPart(name))
	}
	d, _ := main.BigPartOf(name)
	if len(d.Frames) != 2 || d.FPS <= 0 || !d.Turn || partCount(d.Frames[1], 0) != full-3 || d.Frames[1][engine.BigIndex(7, 0, 7)] != 0 {
		t.Fatalf("written: %d frames at %g fps", len(d.Frames), d.FPS)
	}
	if len(main.World.Palette) != n+2*4*8 {
		t.Fatalf("%d entries added, want 64", len(main.World.Palette)-n)
	}
	r.shot("big-part-prefabs")
	if _, ok := r.tt.Find(name); !ok {
		t.Fatal("the Prefabs tab does not list the big part")
	}
	// Pen places it, animated
	r.click(engine.V(8.5, 8.5, 1), 0)
	if len(main.Instances) != 1 || main.Instances[0].Prefab != name || !r.e.built.Animated() {
		t.Fatal("the big part was not placed, animated")
	}
	r.shot("big-part-placed")
	r.tt.Key(ui.Cmd, ui.KeyZ)
	r.steps(1)
	r.tt.Key(ui.Cmd, ui.KeyZ)
	r.steps(1)
	if r.e.Scene.Prefab(name) != nil || len(r.e.Scene.World.Palette) != n {
		t.Fatal("two undos did not take the placement and the big part back")
	}
	// a new one, discarded
	stoneBig(r)
	r.e.LeaveStage(false)
	if r.e.Scene.Prefab("stone-big") != nil || len(r.e.Scene.World.Palette) != n {
		t.Fatal("a discarded big part stayed")
	}
}

// TestBigPartChair: the library's chair opens from the Prefabs tab in the
// big part's editor; a voxel changed there changes every placed copy.
func TestBigPartChair(t *testing.T) {
	s := flat()
	s.Instances = append(s.Instances, engine.Instance{Prefab: "chair", At: [3]int{3, 3, 1}}, engine.Instance{Prefab: "chair", At: [3]int{10, 3, 1}, Rot: 1})
	r := newRig(t, s)
	main := r.e.Scene
	if !main.IsBigPart("chair") {
		t.Fatal("the chair is not a big part")
	}
	r.e.palTab.Set(2)
	r.steps(2)
	if rect, ok := r.tt.Find("chair"); ok {
		r.tt.PressButton(rect.Center(), 0, 2)
		r.tt.ReleaseButton(rect.Center(), 0)
		r.steps(2)
	}
	if r.e.stage == nil {
		r.e.EditBigPart("chair") // off the list's screen
		r.steps(2)
	}
	st := r.e.stage
	if st == nil || st.n != 2 || r.e.stageName.Peek() != "chair" {
		t.Fatal("the chair did not open in the big part's editor")
	}
	r.shot("big-part-chair")
	before, _ := main.BigPartOf("chair")
	// the highest voxel nearest the viewer
	f := r.e.shownFull()
	best := -1
	for i, m := range f {
		x, y, z := fineCoords(i, engine.BigSub)
		if m != 0 && (best < 0 || z*100+x+y > func() int { bx, by, bz := fineCoords(best, engine.BigSub); return bz*100 + bx + by }()) {
			best = i
		}
	}
	x, y, z := fineCoords(best, engine.BigSub)
	r.click(bigTop(r, x, y, z), 1)
	if r.e.shownFull()[best] != 0 {
		t.Fatalf("the click did not carve voxel %d,%d,%d", x, y, z)
	}
	if err := r.tt.Click("Done"); err != nil {
		t.Fatal(err)
	}
	r.steps(2)
	after, _ := main.BigPartOf("chair")
	if after.Frames[0][best] != 0 || partCount(after.Frames[0], 0) != partCount(before.Frames[0], 0)-1 {
		t.Fatal("the chair was not written back")
	}
	// both copies, the turned one too, show the change
	o := x/engine.Sub + 2*(y/engine.Sub) + 4*(z/engine.Sub)
	piece := main.World.Named(fmt.Sprintf("chair.%d", o))
	if main.World.Palette[piece].Part[engine.SubIndex(x%engine.Sub, y%engine.Sub, z%engine.Sub)] != 0 {
		t.Fatal("the piece did not change")
	}
	r.e.rebuild()
	found := 0
	for _, c := range r.e.built.Vox {
		if c == piece || c == main.World.Turned(piece, 1) {
			found++
		}
	}
	if found != 2 {
		t.Fatalf("%d placed copies show the changed piece", found)
	}
	r.shot("big-part-chair-done")
	// one undo brings it back
	r.tt.Key(ui.Cmd, ui.KeyZ)
	r.steps(1)
	if d, _ := r.e.Scene.BigPartOf("chair"); string(d.Frames[0]) != string(before.Frames[0]) {
		t.Fatal("undo did not bring the chair back")
	}
	// the cell-level stage is still there
	r.e.EditPrefab("chair")
	if r.e.stage == nil || r.e.stage.part != 0 {
		t.Fatal("the chair's cell-level stage did not open")
	}
	r.e.LeaveStage(false)
}

// TestBigPartAids: on a big part's stage the mirrors reach across the
// middle into the other cells, and the layer cut runs through the upper
// cells, keeping what it hides.
func TestBigPartAids(t *testing.T) {
	r := newRig(t, flat())
	stoneBig(r)
	st := r.e.stage
	const R = engine.BigSub
	const full = R * R * R
	pal := func() []engine.BlockType { return r.e.Scene.World.Palette }
	r.e.clearFrame()
	r.steps(1)
	if err := r.tt.Click("Mirror X"); err != nil {
		t.Fatal(err)
	}
	if err := r.tt.Click("Mirror Y"); err != nil {
		t.Fatal(err)
	}
	// a click on the floor under voxel 1, 2 places four, one in each
	// lower cell
	a := st.at
	r.click(engine.V(float64(a[0])+1.5/engine.Sub, float64(a[1])+2.5/engine.Sub, float64(a[2])), 0)
	f := r.e.shownFull()
	if partCount(f, 0) != 4 {
		t.Fatalf("a mirrored click placed %d voxels", partCount(f, 0))
	}
	for _, c := range [][3]int{{1, 2, 0}, {6, 2, 0}, {1, 5, 0}, {6, 5, 0}} {
		if f[engine.BigIndex(c[0], c[1], c[2])] == 0 {
			t.Fatalf("no voxel at %v", c)
		}
	}
	for o := range 4 {
		if partCount(pal()[st.parts[o]].Part, 0) != 1 {
			t.Fatalf("cell %d holds %d voxels", o, partCount(pal()[st.parts[o]].Part, 0))
		}
	}
	r.shot("big-part-mirror")
	r.e.mirrorX.Set(false)
	r.e.mirrorY.Set(false)
	// one undo takes the click back
	r.tt.Key(ui.Cmd, ui.KeyZ)
	r.steps(1)
	if partCount(r.e.shownFull(), 0) != 0 {
		t.Fatal("undo left the mirrored voxels")
	}

	// the cut: full, then layers 1–5 shown
	r.e.setVisible(r.e.Scene.World.Named("stone"))
	if err := r.tt.Click("Viewport"); err != nil {
		t.Fatal(err)
	}
	r.steps(1)
	for range 3 {
		r.key(ui.KeyBracketLeft)
	}
	if r.e.partCut.Peek() != 5 {
		t.Fatalf("[ [ [ left %d layers", r.e.partCut.Peek())
	}
	for o := 4; o < 8; o++ {
		p := pal()[st.parts[o]].Part
		for i, m := range p {
			if _, _, z := engine.SubCoords(i); (z == 0) != (m != 0) {
				t.Fatalf("upper cell %d: layer %d shows %v", o, z, m != 0)
			}
		}
	}
	r.shot("big-part-cut")
	r.click(bigTop(r, 7, 7, 4), 1)
	if c := partCount(r.e.shownFull(), 0); c != full-1 || r.e.shownFull()[engine.BigIndex(7, 7, 4)] != 0 {
		t.Fatalf("carving under the cut left %d of %d", c, full)
	}
	r.e.turnFrame()
	if c := partCount(r.e.shownFull(), 0); c != full-1 {
		t.Fatalf("turning under the cut left %d", c)
	}
	if err := r.tt.Click("Done"); err != nil {
		t.Fatal(err)
	}
	r.steps(1)
	d, _ := r.e.Scene.BigPartOf("stone-big")
	if c := partCount(d.Frames[0], 0); c != full-1 {
		t.Fatalf("Done under the cut wrote %d voxels", c)
	}
	// turned a quarter: 7,7 goes to 0,7
	if d.Frames[0][engine.BigIndex(0, 7, 4)] != 0 {
		t.Fatal("the turn was not written")
	}
}

// TestHideUI hides the panels with Tab and brings them back.
func TestHideUI(t *testing.T) {
	r := newRig(t, flat())
	r.key(ui.KeyTab)
	if !r.e.uiHidden.Peek() || r.e.playing.Peek() {
		t.Fatal("Tab did not hide the panels")
	}
	if _, ok := r.tt.Find("Palette"); ok {
		t.Fatal("the palette is still shown")
	}
	r.key(ui.KeyTab)
	if r.e.uiHidden.Peek() {
		t.Fatal("Tab did not bring the panels back")
	}
}
