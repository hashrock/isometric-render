package engine

import "math"

// K is the screen height of a vertical world unit relative to half a tile's
// width: the exact value for a 2:1 dimetric view (camera 30° above the
// ground), so that sprites, blocks and light agree on proportions.
var K = math.Sqrt(1.5)

// Camera is an isometric view: it looks at Focus from Angle degrees around
// the vertical axis, Zoom pixels per half tile width.
type Camera struct {
	Focus Vec3    `json:"focus"`
	Angle float64 `json:"angle"`
	Zoom  float64 `json:"zoom"`
}

// View is a camera bound to an image size, ready to project.
type View struct {
	Cam        Camera
	W, H       int
	Ex, Ey, Ez [2]float64 // screen vectors of the world axes
	D          Vec3       // unit vector toward the viewer
	cx, cy     float64
}

// Bind prepares cam for an image of w×h pixels.
func (cam Camera) Bind(w, h int) View {
	a := cam.Angle * math.Pi / 180
	c, s := math.Cos(a), math.Sin(a)
	S := cam.Zoom
	v := View{Cam: cam, W: w, H: h, cx: float64(w) / 2, cy: float64(h) / 2}
	v.Ex = [2]float64{(c - s) * S, (c + s) * S / 2}
	v.Ey = [2]float64{(-s - c) * S, (c - s) * S / 2}
	v.Ez = [2]float64{0, -K * S}
	v.D = Vec3{c + s, c - s, 1 / K}.Norm()
	return v
}

// Project returns the screen position and depth (larger is nearer) of p.
func (v *View) Project(p Vec3) (sx, sy, depth float64) {
	q := p.Sub(v.Cam.Focus)
	sx = v.cx + q.X*v.Ex[0] + q.Y*v.Ey[0] + q.Z*v.Ez[0]
	sy = v.cy + q.X*v.Ex[1] + q.Y*v.Ey[1] + q.Z*v.Ez[1]
	return sx, sy, q.Dot(v.D)
}

// OnPlane returns the world point at height z seen at screen sx, sy.
func (v *View) OnPlane(sx, sy, z float64) Vec3 {
	dz := z - v.Cam.Focus.Z
	px := sx - v.cx - dz*v.Ez[0]
	py := sy - v.cy - dz*v.Ez[1]
	a, b, c, d := v.Ex[0], v.Ey[0], v.Ex[1], v.Ey[1]
	det := a*d - b*c
	x := (px*d - b*py) / det
	y := (a*py - c*px) / det
	return Vec3{x + v.Cam.Focus.X, y + v.Cam.Focus.Y, z}
}

// ScreenDir returns the screen direction of a horizontal world direction.
func (v *View) ScreenDir(dx, dy float64) (float64, float64) {
	return dx*v.Ex[0] + dy*v.Ey[0], dx*v.Ex[1] + dy*v.Ey[1]
}

// WorldDir returns the horizontal world direction of a screen direction
// (sx right, sy down), normalized.
func (v *View) WorldDir(sx, sy float64) Vec3 {
	a, b, c, d := v.Ex[0], v.Ey[0], v.Ex[1], v.Ey[1]
	det := a*d - b*c
	x := (sx*d - b*sy) / det
	y := (a*sy - c*sx) / det
	return Vec3{x, y, 0}.Norm()
}

// Ray returns a point seen at screen sx, sy and the unit direction toward
// the viewer: every point P + t*D lies under that pixel.
func (v *View) Ray(sx, sy float64) (Vec3, Vec3) {
	return v.OnPlane(sx, sy, v.Cam.Focus.Z), v.D
}

// OnAxisPlane returns the point seen at sx, sy on the plane where
// coordinate axis (0 x, 1 y, 2 z) equals c, and whether it exists.
func (v *View) OnAxisPlane(sx, sy float64, axis int, c float64) (Vec3, bool) {
	p, d := v.Ray(sx, sy)
	comp := func(a Vec3) float64 { return [3]float64{a.X, a.Y, a.Z}[axis] }
	if math.Abs(comp(d)) < 1e-6 {
		return Vec3{}, false
	}
	t := (c - comp(p)) / comp(d)
	return p.Add(d.Mul(t)), true
}

// Pick returns the face of w seen at screen sx, sy, by walking the grid
// along the line of sight, as the GPU renderer does.
func (v *View) Pick(w *World, sx, sy float64) (FaceRef, bool) {
	p, d := v.Ray(sx, sy)
	far := float64(w.W + w.D + w.H)
	// start beyond the world on the viewer's side, look away from the viewer
	o := p.Add(d.Mul(2 * far))
	h := w.Trace(o, d.Mul(-1), 4*far, [3]int{-1, -1, -1})
	if !h.Hit || h.Face < 0 {
		return FaceRef{}, false
	}
	return h.Ref(), true
}

// Ref names the face a hit landed on.
func (h Hit) Ref() FaceRef {
	if h.Relief {
		return FaceRef{X: int16(h.Cell[0]), Y: int16(h.Cell[1]), Z: int16(h.Cell[2]), F: uint8(h.Face)}
	}
	return FaceRef{X: int16(h.Cell[0]), Y: int16(h.Cell[1]), Z: int16(h.Cell[2]), F: uint8(h.Face), S: uint16(h.Sub + 1), K: uint8(h.K)}
}
