// Package editor is the MyGo desktop editor of isometric scenes: a
// viewport with Minecraft-style placing and RPG-Maker-style painting, a
// block palette, lights, sprites, a play mode, and undo.
package editor

import (
	"fmt"
	"image"
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hashrock/isometric-render/engine"
	"github.com/hashrock/isometric-render/gpu"
)

var debug = os.Getenv("ISO_DEBUG") != ""

// Tool is what a click in the viewport does.
type Tool int

const (
	ToolPen    Tool = iota // place (left) / remove (right), drag to paint
	ToolRect               // drag a box, fill on release
	ToolErase              // remove, drag to dig
	ToolPick               // take the block under the cursor
	ToolLight              // place / remove point lights
	ToolSprite             // place / remove sprites
	ToolPaint              // replace the surface's blocks (left), take one (right)
)

var toolNames = []string{"Pen", "Rect", "Erase", "Pick", "Light", "Sprite", "Paint"}
var toolKeys = []string{"B", "F", "X", "I", "L", "P", "V"}

// Editor is the whole editing state.
type Editor struct {
	Path  string
	Scene *engine.Scene
	// Sync renders on the calling thread (headless screenshots, tests).
	Sync bool
	// ForceGPU draws with the shader even where MyGo renders on the CPU
	// (tests run the shader interpreted).
	ForceGPU bool

	// components
	built      *engine.World // the scene's blocks with the instances stamped
	owner      []int32       // per cell of built: the instance that placed it, or -1
	in         insideState
	insideName *ui.Signal[string] // what is being edited inside, "" for the scene
	rot        *ui.Signal[int]    // quarter turns of what is placed
	stamp      *ui.Signal[string] // the prefab the pen places, "" for blocks
	palTab     *ui.Signal[int]
	paletteVer *ui.Signal[int] // bumped when parts or prefabs are added
	icons      icons
	iconVer    int

	// export
	exportOpen *ui.Signal[bool]
	expSize    *ui.Signal[int]
	expQ       *ui.Signal[int]
	expFmt     *ui.Signal[int]     // 0 PNG, 1 GIF
	expLen     *ui.Signal[int]     // GIF length choice
	exporting  *ui.Signal[float64] // progress 0..1, -1 when idle
	weather    *ui.Signal[int]     // 0 clear, 1 rain, 2 snow
	look       *ui.Signal[int]     // index in engine.LookNames
	lookAmt    *ui.Signal[float64] // how strongly

	gpu       gpu.Renderer
	gpuOn     *ui.Signal[bool]
	usingGPU  bool
	spriteGen int

	// UI state, in signals the panels show.
	tool       *ui.Signal[Tool]
	slot       *ui.Signal[int] // hotbar slot 0..8
	hotbar     *ui.Signal[[9]engine.ID]
	layer      *ui.Signal[int]
	planeMode  *ui.Signal[bool]
	envName    *ui.Signal[string]
	playing    *ui.Signal[bool]
	status     *ui.Signal[string]
	spriteSel  *ui.Signal[string]
	lightCol   *ui.Signal[string]
	lightInt   *ui.Signal[float64]
	sunAz      *ui.Signal[float64]
	sunEl      *ui.Signal[float64]
	exposure   *ui.Signal[float64]
	quality    *ui.Signal[bool] // high quality bake when idle
	dirtyName  *ui.Signal[bool]
	outline    *ui.Signal[float64]
	camAngle   *ui.Signal[float64] // the camera's angle, for the sun dial
	layerGauge ui.Element
	stage      *stageState        // the prefab on its stage, nil in the scene
	stageName  *ui.Signal[string] // its name, "" in the scene
	stagePart  *ui.Signal[bool]   // the stage holds a part, not a prefab
	perf       perfMeter          // frame rate, with ISOFORGE_PERF set

	ctx    *ui.Context
	viewEl ui.Element

	// camera animation
	angleTo, zoomTo float64
	focusTo         engine.Vec3

	// bake state
	mu        sync.Mutex
	gen       int            // bumped on every change of what the bake sees
	baked     *bakeResult    // latest finished bake
	lastBake  [2]*bakeResult // the latest of each quality (draft, high), for the next to light only what changed
	baking    atomic.Bool    //
	hqPending time.Time      // when to start a high quality bake
	bakeMs    atomic.Int64   //
	renderMs  atomic.Int64   //
	rendering atomic.Bool    //
	frameRes  atomic.Pointer[renderResult]
	frame     *renderResult // the frame on screen
	wantKey   renderKey

	// composited image, double buffered for Bitmap.Update
	bmp      *ui.Bitmap
	bufs     [2]*image.RGBA
	bufI     int
	compKey  string
	viewPx   [2]int
	scale    float32
	viewRect ui.Rect

	// interaction
	hover     hoverInfo
	drag      dragState
	undo      []snapshot
	redo      []snapshot
	now       float64
	statusAt  float64
	lastStat  string
	vel       engine.Vec3 // play mode
	onGround  bool
	saveAgain bool
}

type bakeResult struct {
	gen     int
	world   *engine.World
	lm      *engine.Lightmap
	lighter *engine.Lighter
	env     engine.Env
	high    bool
}

type gpuKey struct {
	b   *bakeResult
	gen int
}

type renderKey struct {
	gen     int
	high    bool
	cam     engine.Camera
	w, h    int
	margin  int
	env     engine.Env
	ol      float64
	anim    int // animation step, for animated parts and weather on the CPU path
	weather engine.Weather
}

type renderResult struct {
	key    renderKey
	frame  *engine.Frame
	bake   *bakeResult
	margin int
}

type hoverInfo struct {
	ok       bool
	face     engine.FaceRef
	hasFace  bool
	place    [3]int // cell a placement would fill
	target   [3]int // cell a removal would empty
	inWorld  bool
	point    engine.Vec3
	sx, sy   float64 // screen px
	inHotbar int     // slot under the pointer, -1
}

type dragState struct {
	active   bool
	button   int
	axis     int     // locked plane axis
	value    float64 // plane coordinate
	start    [3]int
	end      [3]int
	last     [3]int
	removing bool
	panning  bool
	px, py   float32
}

type snapshot struct {
	palette   []engine.BlockType
	prefabs   []*engine.Prefab
	instances []engine.Instance
	vox       []engine.ID
	lights    []engine.PointLight
	entities  []engine.Entity
}

// New makes an editor of scene s, saved at path ("" for a new file).
func New(s *engine.Scene, path string) *Editor {
	e := &Editor{Path: path, Scene: s}
	e.tool = ui.NewSignal(ToolPen)
	e.slot = ui.NewSignal(0)
	e.hotbar = ui.NewSignal([9]engine.ID{engine.BGrass, engine.BDirt, engine.BStone, engine.BPlanks, engine.BBrick, engine.BLeaves, engine.BWater, engine.BLamp, engine.BCrystal})
	e.layer = ui.NewSignal(0)
	e.planeMode = ui.NewSignal(false)
	e.envName = ui.NewSignal("custom")
	e.playing = ui.NewSignal(false)
	e.status = ui.NewSignal("")
	e.spriteSel = ui.NewSignal("")
	if len(s.Defs) > 0 {
		e.spriteSel.Set(s.Defs[0].Name)
	}
	e.lightCol = ui.NewSignal("#ffb15c")
	e.lightInt = ui.NewSignal(5.0)
	e.sunAz = ui.NewSignal(s.Env.SunAzimuth)
	e.sunEl = ui.NewSignal(s.Env.SunElevation)
	e.exposure = ui.NewSignal(s.Env.Exposure)
	e.quality = ui.NewSignal(true)
	e.dirtyName = ui.NewSignal(false)
	e.outline = ui.NewSignal(0.35)
	e.camAngle = ui.NewSignal(s.Camera.Angle)
	e.stageName = ui.NewSignal("")
	e.stagePart = ui.NewSignal(false)
	e.gpuOn = ui.NewSignal(true)
	e.insideName = ui.NewSignal("")
	e.rot = ui.NewSignal(0)
	e.stamp = ui.NewSignal("")
	e.palTab = ui.NewSignal(0)
	e.paletteVer = ui.NewSignal(0)
	e.exportOpen = ui.NewSignal(false)
	e.expSize = ui.NewSignal(1)
	e.expQ = ui.NewSignal(1)
	e.expFmt = ui.NewSignal(0)
	e.expLen = ui.NewSignal(1)
	e.exporting = ui.NewSignal(-1.0)
	e.weather = ui.NewSignal(int(s.Weather.Code()))
	e.look = ui.NewSignal(max(0, slices.Index(engine.LookNames, s.Look.Name)))
	e.lookAmt = ui.NewSignal(lookAmount(s.Look))
	if s.Camera.Zoom <= 0 {
		s.Camera.Zoom = 20
	}
	e.angleTo, e.zoomTo, e.focusTo = s.Camera.Angle, s.Camera.Zoom, s.Camera.Focus
	e.Scene.Sprites()
	e.changed()
	e.dirtyName.Set(false)
	return e
}

// Title is the window title.
func (e *Editor) Title() string {
	name := "untitled"
	if e.Path != "" {
		name = filepath.Base(e.Path)
	}
	return name + " — IsoForge"
}

// ----- changes, bake and render -----

// changed notes that blocks, lights or the environment changed.
func (e *Editor) changed() {
	e.rebuild()
	e.mu.Lock()
	e.gen++
	e.mu.Unlock()
	e.hqPending = time.Time{}
	if e.dirtyName != nil {
		e.dirtyName.Set(true)
	}
	e.kickBake(false)
}

// kickBake starts a bake of the current state unless one runs.
func (e *Editor) kickBake(high bool) {
	if e.Sync {
		e.bakeNow(high)
		return
	}
	if !e.baking.CompareAndSwap(false, true) {
		return
	}
	e.mu.Lock()
	gen := e.gen
	e.mu.Unlock()
	w := e.built.Clone()
	env := e.Scene.Env
	lights := append([]engine.PointLight(nil), e.Scene.Lights...)
	go func() {
		defer e.baking.Store(false)
		e.bake(gen, w, env, lights, high)
		e.wake()
	}()
}

func (e *Editor) bakeNow(high bool) {
	e.mu.Lock()
	gen := e.gen
	e.mu.Unlock()
	e.bake(gen, e.built.Clone(), e.Scene.Env, append([]engine.PointLight(nil), e.Scene.Lights...), high)
}

func (e *Editor) bake(gen int, w *engine.World, env engine.Env, lights []engine.PointLight, high bool) {
	t := time.Now()
	q := engine.QualityDraft
	if high {
		q = engine.QualityHigh
	}
	qi := 0
	if high {
		qi = 1
	}
	L := engine.NewLighter(w, env, lights, q)
	e.mu.Lock()
	prev := e.lastBake[qi]
	e.mu.Unlock()
	var lm *engine.Lightmap
	if prev != nil {
		// light again only what the changes since reach
		lm = L.Rebake(prev.lm, L.Affected(prev.lighter))
	} else {
		lm = L.Bake()
	}
	e.bakeMs.Store(time.Since(t).Milliseconds())
	res := &bakeResult{gen: gen, world: w, lm: lm, lighter: L, env: env, high: high}
	e.mu.Lock()
	e.lastBake[qi] = res
	if e.baked == nil || gen > e.baked.gen || (gen == e.baked.gen && high) {
		e.baked = res
	}
	e.mu.Unlock()
}

// tick runs every frame: it starts bakes and renders as needed.
func (e *Editor) tick(pw, ph int, cpu bool) {
	e.mu.Lock()
	b, gen := e.baked, e.gen
	e.mu.Unlock()
	if debug {
		log.Printf("tick %dx%d gen=%d baked=%v baking=%v rendering=%v frame=%v res=%v", pw, ph, gen, b != nil, e.baking.Load(), e.rendering.Load(), e.frame != nil, e.frameRes.Load() != nil)
	}
	if b == nil || b.gen < gen {
		e.kickBake(false)
	} else if !b.high && e.quality.Peek() {
		// refine once things are still
		if e.hqPending.IsZero() {
			e.hqPending = time.Now().Add(350 * time.Millisecond)
		} else if time.Now().After(e.hqPending) && !e.drag.active {
			e.kickBake(true)
		}
	}
	if b == nil || !cpu {
		return
	}
	// pick up a finished render
	if r := e.frameRes.Load(); r != nil && r != e.frame {
		e.frame = r
	}
	margin := int(48 * e.scale)
	if e.playing.Peek() {
		margin = int(160 * e.scale)
	}
	key := renderKey{gen: b.gen, high: b.high, cam: e.Scene.Camera, w: pw, h: ph, margin: margin, env: b.env, ol: e.outline.Peek()}
	key.weather = e.Scene.Weather
	if b.world.Animated() || key.weather.Kind != "" {
		key.anim = int(e.now * 12)
	}
	if e.frame != nil && e.frame.bake == b && e.frame.key.w == pw && e.frame.key.h == ph &&
		e.frame.key.cam.Angle == key.cam.Angle && e.frame.key.cam.Zoom == key.cam.Zoom && e.frame.key.env == key.env && e.frame.key.ol == key.ol && e.frame.key.anim == key.anim && e.frame.key.weather == key.weather {
		// same picture but for the focus: shift it while the shift stays in the margin
		f := e.frame
		dv := f.frame.View
		x, y, _ := dv.Project(e.Scene.Camera.Focus)
		dx, dy := x-float64(f.frame.W)/2, y-float64(f.frame.H)/2
		if math.Abs(dx) < float64(f.margin)*0.8 && math.Abs(dy) < float64(f.margin)*0.8 {
			if math.Abs(dx)+math.Abs(dy) < 0.5 || e.cameraMoving() {
				return
			}
		}
	}
	if e.wantKey == key && e.rendering.Load() {
		return
	}
	e.wantKey = key
	ssaa := max(1, int(math.Round(2/float64(max(e.scale, 1)))))
	job := func() {
		t := time.Now()
		fr := engine.Render(b.world, b.lm, b.env, key.cam, engine.RenderOpts{W: pw + 2*margin, H: ph + 2*margin, SSAA: ssaa, Outline: key.ol, Time: float64(key.anim) / 12, Weather: key.weather, Lights: b.lighter.Sources()})
		e.renderMs.Store(time.Since(t).Milliseconds())
		e.frameRes.Store(&renderResult{key: key, frame: fr, bake: b, margin: margin})
	}
	if e.Sync {
		job()
		e.frame = e.frameRes.Load()
		return
	}
	if e.rendering.CompareAndSwap(false, true) {
		go func() {
			defer e.rendering.Store(false)
			job()
			e.wake()
		}()
	}
}

// wake asks the viewport to draw again, from any goroutine.
func (e *Editor) wake() {
	if e.ctx != nil {
		e.ctx.Post(func() { e.viewEl.Repaint() })
	}
}

func (e *Editor) cameraMoving() bool {
	c := e.Scene.Camera
	return math.Abs(c.Focus.X-e.focusTo.X)+math.Abs(c.Focus.Y-e.focusTo.Y)+math.Abs(c.Focus.Z-e.focusTo.Z) > 0.01
}

// ----- edits -----

func (e *Editor) snapshot() snapshot {
	s := e.Scene
	sn := snapshot{vox: append([]engine.ID(nil), s.World.Vox...), lights: append([]engine.PointLight(nil), s.Lights...), entities: append([]engine.Entity(nil), s.Entities...),
		palette: clonePalette(s.World.Palette), instances: append([]engine.Instance(nil), s.Instances...)}
	for _, p := range s.Prefabs {
		q := *p
		q.Vox = append([]engine.ID(nil), p.Vox...)
		q.Children = append([]engine.Instance(nil), p.Children...)
		sn.prefabs = append(sn.prefabs, &q)
	}
	return sn
}

func (e *Editor) restore(sn snapshot) {
	s := e.Scene
	copy(s.World.Vox, sn.vox)
	grew := len(sn.palette) != len(s.World.Palette) || len(sn.prefabs) != len(s.Prefabs)
	s.World.Palette = sn.palette
	s.Prefabs = sn.prefabs
	s.Instances = sn.instances
	if e.in.kind == insidePart && int(e.in.part) >= len(s.World.Palette) || e.in.kind == insidePrefab && e.in.inst >= len(s.Instances) {
		e.in = insideState{}
		e.insideName.Set("")
	}
	if grew {
		e.paletteVer.Set(e.paletteVer.Peek() + 1)
	}
	e.iconsChanged()
	s.Lights = append([]engine.PointLight(nil), sn.lights...)
	s.Entities = append([]engine.Entity(nil), sn.entities...)
	e.changed()
}

// checkpoint records the state before an edit, for undo.
func (e *Editor) checkpoint() {
	e.undo = append(e.undo, e.snapshot())
	if len(e.undo) > 200 {
		e.undo = e.undo[1:]
	}
	e.redo = nil
}

func (e *Editor) Undo() {
	if len(e.undo) == 0 {
		return
	}
	e.redo = append(e.redo, e.snapshot())
	sn := e.undo[len(e.undo)-1]
	e.undo = e.undo[:len(e.undo)-1]
	e.restore(sn)
	e.toast("Undo")
}

func (e *Editor) Redo() {
	if len(e.redo) == 0 {
		return
	}
	e.undo = append(e.undo, e.snapshot())
	sn := e.redo[len(e.redo)-1]
	e.redo = e.redo[:len(e.redo)-1]
	e.restore(sn)
	e.toast("Redo")
}

func (e *Editor) currentBlock() engine.ID { return e.hotbar.Peek()[e.slot.Peek()] }

func (e *Editor) addLight(p engine.Vec3) {
	e.checkpoint()
	e.Scene.Lights = append(e.Scene.Lights, engine.PointLight{Pos: p, Color: e.lightCol.Peek(), Intensity: e.lightInt.Peek(), Radius: 9 * engine.Scale, Size: 0.3 * engine.Scale})
	e.changed()
}

// removeNear removes the light or entity nearest p within r.
func (e *Editor) removeLightNear(p engine.Vec3, r float64) bool {
	best, bi := r, -1
	for i, l := range e.Scene.Lights {
		if d := l.Pos.Sub(p).Len(); d < best {
			best, bi = d, i
		}
	}
	if bi < 0 {
		return false
	}
	e.checkpoint()
	e.Scene.Lights = append(e.Scene.Lights[:bi], e.Scene.Lights[bi+1:]...)
	e.changed()
	return true
}

func (e *Editor) addEntity(p engine.Vec3) {
	name := e.spriteSel.Peek()
	if name == "" {
		e.toast("No sprite selected: import one in the right panel")
		return
	}
	e.checkpoint()
	n := 1
	for _, en := range e.Scene.Entities {
		if strings.HasPrefix(en.Name, name) {
			n++
		}
	}
	en := engine.Entity{Name: fmt.Sprintf("%s%d", name, n), Sprite: name, Pos: p, Facing: 90}
	if sp, _ := e.Scene.Sprites(); sp[name] != nil && sp[name].Def.Character() {
		en.Silhouette = true
	}
	e.Scene.Entities = append(e.Scene.Entities, en)
	e.dirtyName.Set(true)
}

func (e *Editor) removeEntityNear(p engine.Vec3, r float64) bool {
	best, bi := r, -1
	for i, en := range e.Scene.Entities {
		if d := en.Pos.Sub(p).Len(); d < best {
			best, bi = d, i
		}
	}
	if bi < 0 {
		return false
	}
	e.checkpoint()
	e.Scene.Entities = append(e.Scene.Entities[:bi], e.Scene.Entities[bi+1:]...)
	e.dirtyName.Set(true)
	return true
}

// SetEnv applies a lighting preset.
func (e *Editor) SetEnv(name string) {
	e.Scene.Env = engine.EnvPreset(name)
	e.envName.Set(name)
	e.sunAz.Set(e.Scene.Env.SunAzimuth)
	e.sunEl.Set(e.Scene.Env.SunElevation)
	e.exposure.Set(e.Scene.Env.Exposure)
	e.changed()
}

// ImportSprite adds a sprite asset from a file and selects it.
func (e *Editor) ImportSprite(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	def := engine.SpriteDef{Name: name, Src: path, PPU: 16}
	if strings.HasPrefix(string(data), "GIF8") {
		def.Layout = "gif"
	} else {
		cfg, _, err := image.DecodeConfig(strings.NewReader(string(data)))
		if err != nil {
			return err
		}
		switch {
		case cfg.Width*4 == cfg.Height*3: // 3×4 frames of a square-ish cell
			def.Layout = "rpgmaker"
			def.FPS = 6
			def.PPU = float64(cfg.Height/4) * 0.8 / engine.Scale
		default:
			def.Layout = "strip"
			def.FrameW = cfg.Height
			def.FPS = 6
			def.PPU = float64(cfg.Height) * 0.8 / engine.Scale
		}
	}
	if e.Path != "" {
		if rel, err := filepath.Rel(filepath.Dir(e.Path), path); err == nil && !strings.HasPrefix(rel, "..") {
			def.Src = rel
		}
	}
	for i, d := range e.Scene.Defs {
		if d.Name == name {
			e.Scene.Defs = append(e.Scene.Defs[:i], e.Scene.Defs[i+1:]...)
			break
		}
	}
	e.Scene.Defs = append(e.Scene.Defs, def)
	e.Scene.ReloadSprites()
	e.spriteGen++
	if _, errs := e.Scene.Sprites(); len(errs) > 0 {
		return errs[0]
	}
	e.spriteSel.Set(name)
	e.tool.Set(ToolSprite)
	e.toast("Imported " + name + " (" + def.Layout + ")")
	return nil
}

func (e *Editor) toast(msg string) {
	if e.ctx != nil {
		e.ctx.Toast(msg)
	}
}

// Save writes the scene to its path.
func (e *Editor) Save() error {
	if e.Path == "" {
		return fmt.Errorf("no path")
	}
	if err := e.Scene.Save(e.Path); err != nil {
		return err
	}
	e.dirtyName.Set(false)
	e.toast("Saved " + filepath.Base(e.Path))
	return nil
}
