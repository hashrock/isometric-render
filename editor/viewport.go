package editor

import (
	"fmt"
	"image"
	"math"

	"github.com/egoist/mygo/plugins/game"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hashrock/isometric-render/engine"
	"github.com/hashrock/isometric-render/gpu"
)

const dt = 1.0 / game.Rate

// viewport adapts the editor to game.View.
type viewport struct{ e *Editor }

func (v viewport) Update(in *game.Input) { v.e.update(in) }
func (v viewport) Draw(p *ui.Painter, r ui.Rect, alpha float64) {
	v.e.draw(p, r)
}

// view returns the current camera bound to the viewport, in device pixels.
func (e *Editor) view() engine.View {
	return e.Scene.Camera.Bind(e.viewPx[0], e.viewPx[1])
}

// toFrame maps a viewport pixel to a pixel of the frame on screen.
func (e *Editor) toFrame(sx, sy float64) (float64, float64, bool) {
	f := e.frame
	if f == nil {
		return 0, 0, false
	}
	fv := f.frame.View
	fx, fy, _ := fv.Project(e.Scene.Camera.Focus)
	k := e.Scene.Camera.Zoom / f.key.cam.Zoom
	return fx + (sx-float64(e.viewPx[0])/2)/k, fy + (sy-float64(e.viewPx[1])/2)/k, true
}

func (e *Editor) update(in *game.Input) {
	e.now += dt
	e.playFrames()
	cam := &e.Scene.Camera
	if in.Pressed(ui.KeyTab) {
		if e.ctx != nil && e.ctx.Modifiers()&ui.Shift != 0 {
			e.togglePlay()
		} else {
			e.uiHidden.Set(!e.uiHidden.Peek())
		}
	}
	if e.playing.Peek() {
		e.playUpdate(in)
	} else {
		e.editUpdate(in)
	}
	// camera easing
	cam.Angle += (e.angleTo - cam.Angle) * 0.22
	if math.Abs(e.angleTo-cam.Angle) < 0.05 {
		cam.Angle = e.angleTo
	}
	if e.camAngle.Peek() != cam.Angle {
		e.camAngle.Set(cam.Angle)
	}
	z := cam.Zoom + (e.zoomTo-cam.Zoom)*0.25
	if math.Abs(e.zoomTo-z) < 0.01 {
		z = e.zoomTo
	}
	cam.Zoom = z
	k := 0.2
	if e.playing.Peek() {
		k = 0.1
	}
	cam.Focus = cam.Focus.Lerp(e.focusTo, k)
	if cam.Focus.Sub(e.focusTo).Len() < 0.002 {
		cam.Focus = e.focusTo
	}
}

func (e *Editor) editUpdate(in *game.Input) {
	v := e.view()
	// pan with the keys, in screen directions
	var dx, dy float64
	if in.Down(ui.KeyW) || in.Down(ui.KeyUp) {
		dy--
	}
	if in.Down(ui.KeyS) || in.Down(ui.KeyDown) {
		dy++
	}
	if in.Down(ui.KeyA) || in.Down(ui.KeyLeft) {
		dx--
	}
	if in.Down(ui.KeyD) || in.Down(ui.KeyRight) {
		dx++
	}
	if dx != 0 || dy != 0 {
		d := v.WorldDir(dx, dy).Mul(14 * dt * 20 / e.Scene.Camera.Zoom)
		e.focusTo = e.focusTo.Add(d)
	}
	if in.Pressed(ui.KeyQ) {
		e.angleTo -= 90
	}
	if in.Pressed(ui.KeyE) {
		e.angleTo += 90
	}
	if in.Pressed(ui.KeyEqual) {
		e.zoomTo = math.Min(e.zoomTo*1.25, 90)
	}
	if in.Pressed(ui.KeyMinus) {
		e.zoomTo = math.Max(e.zoomTo/1.25, 4)
	}
	if _, wy := in.Wheel(); wy != 0 {
		e.zoomTo = math.Min(math.Max(e.zoomTo*math.Exp(-float64(wy)*0.006), 2), 90)
	}
	for i, k := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9} {
		if in.Pressed(k) {
			e.slot.Set(i)
		}
	}
	for i, k := range []ui.Key{ui.KeyB, ui.KeyF, ui.KeyX, ui.KeyI, ui.KeyL, ui.KeyP, ui.KeyV} {
		if in.Pressed(k) {
			e.tool.Set(Tool(i))
		}
	}
	if in.Pressed(ui.KeyG) {
		e.planeMode.Set(!e.planeMode.Peek())
	}
	if e.onPartStage() {
		// on a part's stage the brackets cut its layers, , and . step frames
		if in.Pressed(ui.KeyBracketRight) {
			e.setCut(e.stage.cutOf() + 1)
		}
		if in.Pressed(ui.KeyBracketLeft) {
			e.setCut(e.stage.cutOf() - 1)
		}
		if in.Pressed(ui.KeyComma) {
			e.stepFrame(-1)
		}
		if in.Pressed(ui.KeyPeriod) {
			e.stepFrame(1)
		}
	} else if in.Pressed(ui.KeyBracketRight) || in.Pressed(ui.KeyPageUp) {
		e.layer.Set(min(e.layer.Peek()+1, e.Scene.World.H-1))
		e.planeMode.Set(true)
	}
	if !e.onPartStage() && (in.Pressed(ui.KeyBracketLeft) || in.Pressed(ui.KeyPageDown)) {
		e.layer.Set(max(e.layer.Peek()-1, 0))
		e.planeMode.Set(true)
	}
	if in.Pressed(ui.KeyR) {
		e.rot.Set((e.rot.Peek() + 1) % 4)
	}
	if in.Pressed(ui.KeyEnter) {
		e.Enter()
	}
	if in.Pressed(ui.KeyEscape) {
		if e.drag.active {
			e.drag = dragState{}
		} else if e.in.kind != insideNone {
			e.Leave()
		} else if e.stamp.Peek() != "" {
			e.stamp.Set("")
		}
	}
	e.pointer(in)
}

// ----- pointer -----

func (e *Editor) computeHover(sx, sy float64) hoverInfo {
	h := hoverInfo{sx: sx, sy: sy, inHotbar: e.hotbarAt(sx/float64(e.scale), sy/float64(e.scale))}
	v := e.view()
	w := e.built
	u := e.unit()
	fu := float64(u)
	inWorld := func(c [3]int) bool {
		return w.In(floorDiv(c[0], u), floorDiv(c[1], u), floorDiv(c[2], u))
	}
	if e.planeMode.Peek() && u == 1 {
		z := e.layer.Peek()
		p := v.OnPlane(sx, sy, float64(z))
		c := [3]int{int(math.Floor(p.X)), int(math.Floor(p.Y)), z}
		h.ok, h.place, h.target, h.point = true, c, c, engine.V(float64(c[0])+0.5, float64(c[1])+0.5, float64(z))
		h.inWorld = w.In(c[0], c[1], c[2])
		return h
	}
	// look along the line of sight, into parts
	p, d := v.Ray(sx, sy)
	far := float64(w.W + w.D + w.H)
	o := p.Add(d.Mul(2 * far))
	if hit := w.Trace(o, d.Mul(-1), 4*far, [3]int{-1, -1, -1}); hit.Hit && hit.Face >= 0 {
		f := hit.Ref()
		hp := o.Sub(d.Mul(hit.T))
		n := engine.FaceNormal[f.F]
		cellOf := func(q engine.Vec3) [3]int {
			return [3]int{int(math.Floor(q.X * fu)), int(math.Floor(q.Y * fu)), int(math.Floor(q.Z * fu))}
		}
		h.ok, h.hasFace, h.face = true, true, f
		h.target = cellOf(hp.Sub(n.Mul(0.01 / fu)))
		h.place = cellOf(hp.Add(n.Mul(0.01 / fu)))
		h.inWorld = inWorld(h.place)
		h.point = engine.V((float64(h.place[0])+0.5)/fu, (float64(h.place[1])+0.5)/fu, float64(h.place[2])/fu)
		if f.F == engine.FacePZ {
			h.point.Z = hp.Z
		}
		return h
	}
	q := v.OnPlane(sx, sy, 0)
	c := [3]int{int(math.Floor(q.X * fu)), int(math.Floor(q.Y * fu)), 0}
	h.ok, h.place, h.target, h.point = true, c, c, engine.V((float64(c[0])+0.5)/fu, (float64(c[1])+0.5)/fu, 0)
	h.inWorld = inWorld(c)
	return h
}

// lockPlane sets the drag's plane to the surface of the hovered face.
func (e *Editor) lockPlane(removing bool) {
	h := e.hover
	d := &e.drag
	d.removing = removing
	if !h.hasFace || e.planeMode.Peek() {
		d.axis = 2
		d.value = float64(h.place[2])
		d.start = h.place
		return
	}
	f := int(h.face.F)
	d.axis = f / 2
	neg := f%2 == 1
	if removing {
		d.start = h.target
		d.value = float64(h.target[d.axis])
		if !neg {
			d.value++
		}
	} else {
		d.start = h.place
		d.value = float64(h.place[d.axis])
		if neg {
			d.value++
		}
	}
}

// dragCell returns the cell of the locked plane under the pointer.
func (e *Editor) dragCell(sx, sy float64) ([3]int, bool) {
	d := &e.drag
	v := e.view()
	fu := float64(e.unit())
	p, ok := v.OnAxisPlane(sx, sy, d.axis, d.value/fu)
	if !ok {
		return [3]int{}, false
	}
	c := [3]int{int(math.Floor(p.X * fu)), int(math.Floor(p.Y * fu)), int(math.Floor(p.Z * fu))}
	c[d.axis] = d.start[d.axis]
	return c, true
}

func (e *Editor) pointer(in *game.Input) {
	px, py, over := in.Pointer()
	if iw, ih := in.Size(); px >= 0 && py >= 0 && px < iw && py < ih {
		over = true
	}
	sx, sy := float64(px*e.scale), float64(py*e.scale)
	if over || e.drag.active {
		e.hover = e.computeHover(sx, sy)
	} else {
		e.hover.ok = false
	}
	d := &e.drag
	space := in.Down(ui.KeySpace)
	if !d.active {
		for b := range 3 {
			if !in.PointerPressed(b) || !over {
				continue
			}
			if b == 0 && e.hover.inHotbar >= 0 {
				e.slot.Set(e.hover.inHotbar)
				return
			}
			e.begin(b, space, px, py)
			if d.active && (in.PointerReleased(b) || !in.PointerDown(b)) {
				e.end() // pressed and let go within one step
			}
			break
		}
		return
	}
	if d.panning {
		v := e.view()
		ddx, ddy := float64(px-d.px)*float64(e.scale), float64(py-d.py)*float64(e.scale)
		if ddx != 0 || ddy != 0 {
			// move the focus opposite to the pointer, on the focus plane
			c := float64(e.viewPx[0]) / 2
			a := v.OnPlane(c, float64(e.viewPx[1])/2, e.Scene.Camera.Focus.Z)
			b := v.OnPlane(c+ddx, float64(e.viewPx[1])/2+ddy, e.Scene.Camera.Focus.Z)
			e.focusTo = e.focusTo.Sub(b.Sub(a))
			e.Scene.Camera.Focus = e.Scene.Camera.Focus.Sub(b.Sub(a))
		}
		d.px, d.py = px, py
	} else {
		e.dragMove(sx, sy)
	}
	if in.PointerReleased(d.button) || !in.PointerDown(d.button) {
		e.end()
	}
}

func (e *Editor) begin(button int, space bool, px, py float32) {
	d := &e.drag
	*d = dragState{active: true, button: button, px: px, py: py, last: [3]int{-999, -999, -999}}
	if button == 2 || space {
		d.panning = true
		return
	}
	h := e.hover
	if !h.ok {
		d.active = false
		return
	}
	tool := e.tool.Peek()
	remove := button == 1 || tool == ToolErase
	switch tool {
	case ToolPick:
		// a click takes what is there; a drag boxes cells into a prefab
		e.lockPlane(true)
		d.end = d.start
	case ToolLight:
		if remove {
			if !e.removeLightNear(h.point.Add(engine.V(0, 0, 0.8*engine.Scale)), 2*engine.Scale) {
				e.toast("No light here")
			}
		} else {
			e.addLight(h.point.Add(engine.V(0, 0, 0.8*engine.Scale)))
		}
		d.active = false
	case ToolCat:
		if remove {
			e.removeEntityNear(h.point, 1.2)
		} else {
			e.addCat(h.point)
		}
		d.active = false
	case ToolPen, ToolErase:
		if tool == ToolPen && !remove && e.stamp.Peek() != "" && e.in.kind == insideNone {
			e.placeInstance(h.place)
			d.active = false
			return
		}
		e.checkpoint()
		e.lockPlane(remove)
		e.paintAt(d.start)
	case ToolRect:
		e.lockPlane(remove)
		d.end = d.start
	case ToolPaint:
		if remove {
			e.pickAt(h)
			d.active = false
			return
		}
		e.checkpoint()
		e.paintSurface(h)
	}
}

// paintSurface replaces the block whose face is under the pointer.
func (e *Editor) paintSurface(h hoverInfo) {
	d := &e.drag
	if !h.ok || !h.hasFace || h.target == d.last {
		return
	}
	d.last = h.target
	if e.replaceCell(h.target, e.placing()) {
		e.changed()
	}
}

func (e *Editor) paintAt(c [3]int) {
	d := &e.drag
	if c == d.last {
		return
	}
	d.last = c
	b := e.placing()
	if d.removing {
		b = 0
	}
	if e.setCell(c, b) {
		e.changed()
	}
}

func (e *Editor) dragMove(sx, sy float64) {
	d := &e.drag
	c, ok := e.dragCell(sx, sy)
	if !ok {
		return
	}
	switch e.tool.Peek() {
	case ToolPaint:
		// along the surface, wherever the pointer goes
		e.paintSurface(e.hover)
	case ToolPen, ToolErase:
		e.paintAt(c)
	case ToolRect, ToolPick:
		d.end = c
	}
}

func (e *Editor) end() {
	d := &e.drag
	if d.active && !d.panning && e.tool.Peek() == ToolRect {
		e.checkpoint()
		b := e.placing()
		if d.removing {
			b = 0
		}
		e.fillBox(d.start, d.end, b)
	}
	if d.active && !d.panning && e.tool.Peek() == ToolPick {
		if d.start == d.end || e.in.kind != insideNone {
			e.pickAt(e.hover)
		} else {
			e.makePrefab(d.start, d.end)
		}
	}
	*d = dragState{}
}

// ----- play mode -----

func (e *Editor) hero() *engine.Entity {
	sp := e.Scene.Sprites()
	for i := range e.Scene.Entities {
		en := &e.Scene.Entities[i]
		if sp[en.Sprite] != nil {
			return en
		}
	}
	return nil
}

func (e *Editor) togglePlay() {
	if e.playing.Peek() {
		e.playing.Set(false)
		if h := e.hero(); h != nil {
			h.Moving, h.Air = false, 0
		}
		return
	}
	h := e.hero()
	if h == nil {
		e.toast("Place a cat (P) to play")
		return
	}
	e.drag = dragState{}
	e.playing.Set(true)
	e.vel = engine.Vec3{}
	e.focusTo = h.Pos.Add(engine.V(0, 0, 0.8*engine.Scale))
	e.toast("Play — WASD to walk, Space to jump, Tab to edit")
}

// solidAround reports whether a body of radius r with feet at p overlaps blocks.
func (e *Editor) solidAround(p engine.Vec3, r float64) bool {
	w := e.built
	for _, o := range [4][2]float64{{-r, -r}, {r, -r}, {-r, r}, {r, r}} {
		x, y := int(math.Floor(p.X+o[0])), int(math.Floor(p.Y+o[1]))
		if x < 0 || y < 0 || x >= w.W || y >= w.D {
			return true
		}
		for z := int(math.Floor(p.Z + 0.01)); z <= int(math.Floor(p.Z+1.5*engine.Scale)); z++ {
			if w.Solid(x, y, z) {
				return true
			}
		}
	}
	return false
}

func (e *Editor) groundUnder(p engine.Vec3, r float64) float64 {
	w := e.built
	g := -100.0
	for _, o := range [4][2]float64{{-r, -r}, {r, -r}, {-r, r}, {r, r}} {
		x, y := int(math.Floor(p.X+o[0])), int(math.Floor(p.Y+o[1]))
		for z := min(int(math.Floor(p.Z+0.01)), w.H-1); z >= 0; z-- {
			if w.Solid(x, y, z) {
				g = math.Max(g, float64(z+1))
				break
			}
		}
	}
	return g
}

func (e *Editor) playUpdate(in *game.Input) {
	h := e.hero()
	if h == nil {
		e.playing.Set(false)
		return
	}
	v := e.view()
	var dx, dy float64
	if in.Down(ui.KeyW) || in.Down(ui.KeyUp) {
		dy--
	}
	if in.Down(ui.KeyS) || in.Down(ui.KeyDown) {
		dy++
	}
	if in.Down(ui.KeyA) || in.Down(ui.KeyLeft) {
		dx--
	}
	if in.Down(ui.KeyD) || in.Down(ui.KeyRight) {
		dx++
	}
	if in.Pressed(ui.KeyQ) {
		e.angleTo -= 90
	}
	if in.Pressed(ui.KeyE) {
		e.angleTo += 90
	}
	if _, wy := in.Wheel(); wy != 0 {
		e.zoomTo = math.Min(math.Max(e.zoomTo*math.Exp(-float64(wy)*0.006), 2), 90)
	}
	// distances in cells; a character is about two cells across
	const r = 0.22 * engine.Scale
	h.Moving = dx != 0 || dy != 0
	if h.Moving {
		// screen up is half as tall: walk the same speed on screen both ways
		dir := v.WorldDir(dx, dy*0.5)
		h.Facing = math.Atan2(dir.Y, dir.X) * 180 / math.Pi
		step := dir.Mul(4.2 * engine.Scale * dt)
		for _, mv := range []engine.Vec3{{X: step.X}, {Y: step.Y}} {
			np := h.Pos.Add(mv)
			if !e.solidAround(np, r) {
				h.Pos = np
				continue
			}
			// step up a cell or two
			for k := 1; k <= engine.Scale && e.onGround; k++ {
				if up := np.Add(engine.V(0, 0, float64(k))); !e.solidAround(up, r) {
					h.Pos = up
					break
				}
			}
		}
	}
	if in.Pressed(ui.KeySpace) && e.onGround {
		e.vel.Z = 7.5 * engine.Scale
	}
	e.vel.Z -= 24 * engine.Scale * dt
	h.Pos.Z += e.vel.Z * dt
	g := e.groundUnder(h.Pos, r)
	e.onGround = false
	if h.Pos.Z <= g {
		h.Pos.Z, e.vel.Z, e.onGround = g, 0, true
	}
	if e.vel.Z > 0 && e.solidAround(h.Pos, r) {
		h.Pos.Z = math.Floor(h.Pos.Z)
		e.vel.Z = 0
	}
	h.Air = 0
	if !e.onGround {
		h.Air = e.vel.Z
	}
	if h.Pos.Z < -20 { // fell off the world
		h.Pos = engine.V(float64(e.Scene.World.W)/2, float64(e.Scene.World.D)/2, float64(e.Scene.World.H))
	}
	e.focusTo = h.Pos.Add(engine.V(0, 0, 0.8*engine.Scale))
}

// ----- drawing -----

func (e *Editor) draw(p *ui.Painter, r ui.Rect) {
	e.scale = p.Scale()
	e.viewRect = r
	pw, ph := max(int(r.W*e.scale), 1), max(int(r.H*e.scale), 1)
	e.viewPx = [2]int{pw, ph}
	useGPU := e.gpuOn.Peek() && (p.Accelerated() || e.ForceGPU)
	e.usingGPU = useGPU
	e.perf.frame(fmt.Sprintf("gpu=%v %dx%d weather=%q", useGPU, pw, ph, e.Scene.Weather.Kind))
	e.tick(pw, ph, !useGPU)
	e.updateStatus()
	p.Fill(r, s.Hex(e.Scene.Env.BgBottom), 0)
	if useGPU {
		e.mu.Lock()
		b := e.baked
		e.mu.Unlock()
		if b == nil {
			p.Text(ui.ShapeText("Baking light…", s.FontSize(14), 0), r.X+20, r.Y+20, s.RGB(80, 80, 90))
			return
		}
		sp := e.Scene.Sprites()
		e.gpu.Upload(b, b.world, b.lm, b.lighter)
		p.Clip(r, 0, func() {
			for range perfRepeat {
				e.gpu.Draw(p, r, gpu.Frame{Cam: e.Scene.Camera, Env: b.env, Entities: e.Scene.Entities, Sprites: sp,
					Lighter: b.lighter, Time: e.now, Outline: e.outline.Peek(), Weather: e.Scene.Weather})
			}
			gpu.DrawLook(p, r, e.Scene.Look, e.now)
			e.drawOverlay(p, r)
		})
		e.drawHUD(p, r)
		return
	}
	f := e.frame
	if f == nil {
		p.Text(ui.ShapeText("Baking light…", s.FontSize(14), 0), r.X+20, r.Y+20, s.RGB(80, 80, 90))
		return
	}
	e.composite(f)
	// place the frame: shifted and scaled to the current focus and zoom
	fx, fy, _ := f.frame.View.Project(e.Scene.Camera.Focus)
	k := e.Scene.Camera.Zoom / f.key.cam.Zoom
	sc := float64(e.scale)
	x0 := (float64(pw)/2 - fx*k) / sc
	y0 := (float64(ph)/2 - fy*k) / sc
	dst := ui.Rect{X: r.X + float32(x0), Y: r.Y + float32(y0), W: float32(float64(f.frame.W) * k / sc), H: float32(float64(f.frame.H) * k / sc)}
	p.Clip(r, 0, func() {
		p.Image(e.bmp, dst, ui.FillBox)
		gpu.DrawLook(p, r, e.Scene.Look, e.now)
		e.drawOverlay(p, r)
	})
	e.drawHUD(p, r)
}

// composite draws the characters over the frame into the bitmap.
func (e *Editor) composite(f *renderResult) {
	sp := e.Scene.Sprites()
	key := fmt.Sprintf("%p %d", f, int(e.now*24))
	for _, en := range e.Scene.Entities {
		key += fmt.Sprintf("|%.3f,%.3f,%.3f,%.0f,%v,%.0f", en.Pos.X, en.Pos.Y, en.Pos.Z, en.Facing, en.Moving, en.Air)
	}
	if key == e.compKey && e.bmp != nil {
		return
	}
	e.compKey = key
	e.bufI ^= 1
	b := e.bufs[e.bufI]
	if b == nil || b.Bounds().Dx() != f.frame.W || b.Bounds().Dy() != f.frame.H {
		b = image.NewRGBA(f.frame.Img.Bounds())
		e.bufs[e.bufI] = b
	}
	copy(b.Pix, f.frame.Img.Pix)
	engine.Composite(b, f.frame, f.bake.lighter, e.Scene.Entities, sp, e.now)
	if e.bmp == nil {
		e.bmp = ui.NewBitmap(b)
	} else {
		e.bmp.Update(b)
	}
}

func (e *Editor) toDIP(v *engine.View, p engine.Vec3) (float32, float32) {
	x, y, _ := v.Project(p)
	return e.viewRect.X + float32(x)/e.scale, e.viewRect.Y + float32(y)/e.scale
}

func (e *Editor) wireBox(p *ui.Painter, v *engine.View, a, b [3]int, c s.Color, width float32) {
	k := 1 / float64(e.unit())
	lo := engine.V(float64(min(a[0], b[0])), float64(min(a[1], b[1])), float64(min(a[2], b[2]))).Mul(k)
	hi := engine.V(float64(max(a[0], b[0])+1), float64(max(a[1], b[1])+1), float64(max(a[2], b[2])+1)).Mul(k)
	e.wireBoxV(p, v, lo, hi, c, width)
}

// wireBoxV draws the edges of the box between world points lo and hi.
func (e *Editor) wireBoxV(p *ui.Painter, v *engine.View, lo, hi engine.Vec3, c s.Color, width float32) {
	var pts [8][2]float32
	for i := range 8 {
		q := engine.V(pick(i&1, lo.X, hi.X), pick(i&2, lo.Y, hi.Y), pick(i&4, lo.Z, hi.Z))
		pts[i][0], pts[i][1] = e.toDIP(v, q)
	}
	for _, ed := range [12][2]int{{0, 1}, {2, 3}, {4, 5}, {6, 7}, {0, 2}, {1, 3}, {4, 6}, {5, 7}, {0, 4}, {1, 5}, {2, 6}, {3, 7}} {
		line(p, pts[ed[0]][0], pts[ed[0]][1], pts[ed[1]][0], pts[ed[1]][1], width, c)
	}
}

func pick(bit int, a, b float64) float64 {
	if bit != 0 {
		return b
	}
	return a
}

func (e *Editor) faceOutline(p *ui.Painter, v *engine.View, f engine.FaceRef, fill, line s.Color) {
	var path ui.Path
	for i, uv := range [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}} {
		x, y := e.toDIP(v, f.Point(uv[0], uv[1]))
		if i == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	path.Close()
	p.FillPath(&path, fill)
	p.StrokePath(&path, 1.5, line)
}

func (e *Editor) drawOverlay(p *ui.Painter, r ui.Rect) {
	if e.playing.Peek() {
		return
	}
	v := e.view()
	w := e.Scene.World
	tool := e.tool.Peek()
	// the layer grid
	if e.planeMode.Peek() {
		z := float64(e.layer.Peek())
		gc := s.RGBA(255, 255, 255, 0.28)
		for x := 0; x <= w.W; x++ {
			x0, y0 := e.toDIP(&v, engine.V(float64(x), 0, z))
			x1, y1 := e.toDIP(&v, engine.V(float64(x), float64(w.D), z))
			line(p, x0, y0, x1, y1, 1, gc)
		}
		for y := 0; y <= w.D; y++ {
			x0, y0 := e.toDIP(&v, engine.V(0, float64(y), z))
			x1, y1 := e.toDIP(&v, engine.V(float64(w.W), float64(y), z))
			line(p, x0, y0, x1, y1, 1, gc)
		}
	}
	// lights and cats as gizmos for their tools
	if tool == ToolLight {
		for _, l := range e.Scene.Lights {
			x, y := e.toDIP(&v, l.Pos)
			var c ui.Path
			c.Circle(x, y, 7)
			p.FillPath(&c, s.Hex(l.Color))
			p.StrokePath(&c, 2, s.RGB(255, 255, 255))
			gx, gy := e.toDIP(&v, engine.V(l.Pos.X, l.Pos.Y, math.Floor(l.Pos.Z-0.5)))
			line(p, x, y+7, gx, gy, 1, s.RGBA(255, 255, 255, 0.6))
		}
	}
	if tool == ToolCat {
		for _, en := range e.Scene.Entities {
			x, y := e.toDIP(&v, en.Pos)
			var c ui.Path
			c.Circle(x, y, 5)
			p.StrokePath(&c, 1.5, s.RGB(255, 230, 120))
		}
	}
	// the box of the prefab on its stage
	if st := e.stage; st != nil && st.part == 0 {
		sz := st.size.Peek()
		lo := engine.V(float64(st.at[0]), float64(st.at[1]), float64(st.at[2]))
		e.wireBoxV(p, &v, lo, lo.Add(engine.V(float64(sz[0]), float64(sz[1]), float64(sz[2]))), s.RGB(120, 230, 160), 2)
	}
	// what is being edited inside
	switch e.in.kind {
	case insidePart:
		c := e.in.cell
		n := float64(max(e.in.n, 1))
		lo := engine.V(float64(c[0]), float64(c[1]), float64(c[2]))
		e.wireBoxV(p, &v, lo, lo.Add(engine.V(n, n, n)), s.RGB(255, 200, 90), 2)
		e.drawPartAids(p, &v)
	case insidePrefab:
		in := e.Scene.Instances[e.in.inst]
		if pf := e.Scene.Prefab(in.Prefab); pf != nil {
			fp := pf.Footprint(in.Rot)
			lo := engine.V(float64(in.At[0]), float64(in.At[1]), float64(in.At[2]))
			e.wireBoxV(p, &v, lo, lo.Add(engine.V(float64(fp[0]), float64(fp[1]), float64(fp[2]))), s.RGB(255, 200, 90), 2)
		}
	}
	d := e.drag
	if d.active && !d.panning && (tool == ToolRect || tool == ToolPick && d.start != d.end) {
		c := s.RGB(120, 200, 255)
		if tool == ToolPick {
			if lo, hi, ok := e.prefabBox(d.start, d.end); ok {
				e.wireBox(p, &v, lo, hi, s.RGB(255, 230, 120), 2)
			}
			return
		} else if d.removing {
			c = s.RGB(255, 110, 110)
		}
		e.wireBox(p, &v, d.start, d.end, c, 2)
		return
	}
	h := e.hover
	if !h.ok || h.inHotbar >= 0 {
		return
	}
	if tool == ToolPen && e.stamp.Peek() != "" && e.in.kind == insideNone {
		if a, b, ok := e.stampBox(h.place); ok {
			e.wireBox(p, &v, a, b, s.RGB(120, 200, 255), 1.6)
		}
		return
	}
	switch tool {
	case ToolPen, ToolRect:
		if h.hasFace {
			e.faceOutline(p, &v, h.face, s.RGBA(255, 255, 255, 0.12), s.RGBA(255, 255, 255, 0.8))
		}
		if h.inWorld {
			e.wireBox(p, &v, h.place, h.place, s.RGBA(255, 255, 255, 0.55), 1.2)
		}
	case ToolPaint:
		if h.hasFace {
			e.faceOutline(p, &v, h.face, s.RGBA(120, 200, 255, 0.25), s.RGB(120, 200, 255))
			e.wireBox(p, &v, h.target, h.target, s.RGBA(120, 200, 255, 0.7), 1.4)
		}
	case ToolErase:
		if h.hasFace || e.planeMode.Peek() {
			e.wireBox(p, &v, h.target, h.target, s.RGB(255, 110, 110), 1.8)
		}
	case ToolPick:
		if h.hasFace {
			e.faceOutline(p, &v, h.face, s.RGBA(255, 230, 120, 0.2), s.RGB(255, 230, 120))
		}
	case ToolLight, ToolCat:
		x, y := e.toDIP(&v, h.point)
		var c ui.Path
		c.Circle(x, y, 6)
		p.StrokePath(&c, 2, s.RGB(255, 255, 255))
		if tool == ToolLight {
			x2, y2 := e.toDIP(&v, h.point.Add(engine.V(0, 0, 0.8*engine.Scale)))
			line(p, x, y, x2, y2, 1.5, s.RGB(255, 255, 255))
			var c2 ui.Path
			c2.Circle(x2, y2, 6)
			p.FillPath(&c2, s.Hex(e.lightCol.Peek()))
		}
	}
}

// hotbar geometry, in DIPs from the viewport's corner
const slotSize, slotGap = 46, 6

func (e *Editor) hotbarRect() ui.Rect {
	w := float32(9*slotSize + 8*slotGap + 16)
	return ui.Rect{X: (e.viewRect.W - w) / 2, Y: e.viewRect.H - slotSize - 28, W: w, H: slotSize + 16}
}

func (e *Editor) hotbarAt(x, y float64) int {
	if e.playing.Peek() {
		return -1
	}
	hb := e.hotbarRect()
	if float32(x) < hb.X || float32(y) < hb.Y || float32(x) > hb.X+hb.W || float32(y) > hb.Y+hb.H {
		return -1
	}
	i := int((float32(x) - hb.X - 8) / (slotSize + slotGap))
	return min(max(i, 0), 8)
}

func (e *Editor) drawHUD(p *ui.Painter, r ui.Rect) {
	panel := s.RGBA(18, 20, 28, 0.72)
	white, muted := s.RGB(255, 255, 255), s.RGB(190, 195, 210)
	if e.playing.Peek() {
		l := ui.ShapeText("PLAY  ·  WASD walk  ·  Space jump  ·  Q/E rotate  ·  Tab edit", s.FontSize(13), 0)
		p.Fill(ui.Rect{X: r.X + 12, Y: r.Y + 12, W: l.Width + 24, H: l.Height + 14}, panel, 8)
		p.Text(l, r.X+24, r.Y+19, white)
		return
	}
	hb := e.hotbarRect()
	hb.X += r.X
	hb.Y += r.Y
	p.Fill(hb, panel, 12)
	bar := e.hotbar.Peek()
	sel := e.slot.Peek()
	for i := range 9 {
		box := ui.Rect{X: hb.X + 8 + float32(i)*(slotSize+slotGap), Y: hb.Y + 8, W: slotSize, H: slotSize}
		if i == sel {
			p.Fill(box, s.RGBA(255, 255, 255, 0.16), 8)
			p.Border(box, s.RGB(255, 255, 255), 2, 8)
		} else {
			p.Fill(box, s.RGBA(255, 255, 255, 0.05), 8)
		}
		if bt := e.Scene.World.Block(bar[i]); bt != nil {
			if bt.IsPart() {
				if bmp := e.partIcon(bar[i], e.viewEl); bmp != nil {
					p.Image(bmp, ui.Rect{X: box.X + 3, Y: box.Y + 3, W: box.W - 6, H: box.H - 6}, ui.Contain)
				}
			} else {
				DrawCube(p, box.X+box.W/2, box.Y+box.H/2+2, 13, bt)
			}
		}
		p.Text(ui.ShapeText(fmt.Sprint(i+1), s.FontSize(10), 0), box.X+4, box.Y+2, muted)
	}
	label := ""
	if bt := e.Scene.World.Block(bar[sel]); bt != nil {
		label = bt.Name
	}
	if st := e.stamp.Peek(); st != "" {
		label = "prefab " + st
	}
	if r := e.rot.Peek(); r != 0 && label != "" {
		label += "  ↻ " + [4]string{"", "west", "north", "east"}[r]
	}
	if label != "" {
		l := ui.ShapeText(label, s.FontSize(12), 0)
		lx, ly := hb.X+(hb.W-l.Width)/2, hb.Y-l.Height-10
		p.Fill(ui.Rect{X: lx - 10, Y: ly - 4, W: l.Width + 20, H: l.Height + 8}, panel, (l.Height+8)/2)
		p.Text(l, lx, ly, white)
	}
	// mode tag
	tag := toolNames[e.tool.Peek()]
	if e.planeMode.Peek() {
		tag += fmt.Sprintf("  ·  layer %d", e.layer.Peek())
	}
	l := ui.ShapeText(tag, s.FontSize(12), 0)
	p.Fill(ui.Rect{X: r.X + 12, Y: r.Y + 12, W: l.Width + 20, H: l.Height + 10}, panel, 8)
	p.Text(l, r.X+22, r.Y+17, white)
}

// DrawCube draws a small isometric cube of a block type centered at cx, cy.
func DrawCube(p *ui.Painter, cx, cy, a float32, bt *engine.BlockType) {
	top, side := bt.Swatch()
	if bt.Emissive() {
		top, side = top.Mul(1.3), side.Mul(1.15)
	}
	col := func(c engine.Vec3, k float64) s.Color {
		r, g, b := engine.SRGB8(c.Mul(k))
		return s.RGB(r, g, b)
	}
	h := a * 1.15
	cy -= h / 2
	var t, l, rr ui.Path
	t.MoveTo(cx, cy-a/2).LineTo(cx+a, cy).LineTo(cx, cy+a/2).LineTo(cx-a, cy).Close()
	l.MoveTo(cx-a, cy).LineTo(cx, cy+a/2).LineTo(cx, cy+a/2+h).LineTo(cx-a, cy+h).Close()
	rr.MoveTo(cx+a, cy).LineTo(cx, cy+a/2).LineTo(cx, cy+a/2+h).LineTo(cx+a, cy+h).Close()
	p.FillPath(&t, col(top, 1.0))
	p.FillPath(&l, col(side, 0.78))
	p.FillPath(&rr, col(side, 0.58))
}

func (e *Editor) updateStatus() {
	if e.now-e.statusAt < 0.2 {
		return
	}
	e.statusAt = e.now
	h := e.hover
	st := ""
	if h.ok {
		c := h.target
		name := "—"
		if h.hasFace {
			if bt := e.Scene.World.Block(e.Scene.World.Get(c[0], c[1], c[2])); bt != nil {
				name = bt.Name
			}
		}
		st = fmt.Sprintf("%d, %d, %d  %s   ·   ", c[0], c[1], c[2], name)
	}
	q := "draft"
	e.mu.Lock()
	if e.baked != nil && e.baked.high {
		q = "high"
	}
	e.mu.Unlock()
	render := fmt.Sprintf("CPU render %dms", e.renderMs.Load())
	if e.usingGPU {
		render = "GPU render"
	}
	st += fmt.Sprintf("%d blocks  ·  %d lights  ·  %d cats  ·  bake %dms (%s)  ·  %s", e.Scene.World.Count(), len(e.Scene.Lights), len(e.Scene.Entities), e.bakeMs.Load(), q, render)
	if st != e.lastStat {
		e.lastStat = st
		if e.ctx != nil && !e.Sync {
			e.ctx.Post(func() { e.status.Set(st) })
		} else {
			e.status.Set(st)
		}
	}
}

// line strokes a straight line at any angle (Painter.Line draws only
// horizontal and vertical ones).
func line(p *ui.Painter, x0, y0, x1, y1, width float32, c s.Color) {
	var path ui.Path
	path.MoveTo(x0, y0)
	path.LineTo(x1, y1)
	p.StrokePath(&path, width, c)
}
