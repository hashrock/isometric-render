package engine

import (
	"image"
	"math"
)

// Voxel models drawn in the scene itself: a model's blocks are placed in
// the world each frame, in the pose of the moment, and the renderers trace
// them along the same lines of sight as the blocks, so they turn with the
// camera at any angle, hide behind blocks and are lit from where they are.

// RigBox is one block of a model, placed in the world: a box around C
// along the unit axes Ax, H wide on each side of C along each.
type RigBox struct {
	C  Vec3
	Ax [3]Vec3
	H  Vec3
}

// Hit intersects the ray o + t·d with the box: the distance and the
// face's normal.
func (b *RigBox) Hit(o, d Vec3) (float64, Vec3, bool) {
	q := o.Sub(b.C)
	h := [3]float64{b.H.X, b.H.Y, b.H.Z}
	t0, t1 := math.Inf(-1), math.Inf(1)
	axis, sign := 0, 1.0
	for a := range 3 {
		p, v := q.Dot(b.Ax[a]), d.Dot(b.Ax[a])
		if math.Abs(v) < 1e-12 {
			if math.Abs(p) > h[a] {
				return 0, Vec3{}, false
			}
			continue
		}
		ta, tb := (-h[a]-p)/v, (h[a]-p)/v
		sg := -1.0
		if ta > tb {
			ta, tb = tb, ta
			sg = 1
		}
		if ta > t0 {
			t0, axis, sign = ta, a, sg
		}
		t1 = math.Min(t1, tb)
	}
	if t0 > t1 || t1 < 0 {
		return 0, Vec3{}, false
	}
	return t0, b.Ax[axis].Mul(sign), true
}

// Corners returns the box's eight corners.
func (b *RigBox) Corners() [8]Vec3 {
	var c [8]Vec3
	for i := range 8 {
		p := b.C
		for a, s := range [3]float64{b.H.X, b.H.Y, b.H.Z} {
			if i>>a&1 == 0 {
				s = -s
			}
			p = p.Add(b.Ax[a].Mul(s))
		}
		c[i] = p
	}
	return c
}

// Rig is a model placed for one frame: its blocks, its color and the
// light around it.
type Rig struct {
	Boxes []RigBox
	Alb   Vec3    // linear albedo
	Light [6]Vec3 // irradiance on faces facing +x, −x, +y, −y, +z, −z
}

// LightOn returns the irradiance on a face of normal n: the light of the
// six directions, weighted by how much the face looks along each.
func (r *Rig) LightOn(n Vec3) Vec3 {
	pick := func(v float64, pos, neg Vec3) Vec3 {
		if v >= 0 {
			return pos.Mul(v * v)
		}
		return neg.Mul(v * v)
	}
	return pick(n.X, r.Light[0], r.Light[1]).Add(pick(n.Y, r.Light[2], r.Light[3])).Add(pick(n.Z, r.Light[4], r.Light[5]))
}

// Voxel reports whether the sprite is drawn as a voxel model in the scene.
func (s *Sprite) Voxel() bool { return s != nil && s.Def.Voxel != "" }

// RigOf places entity e's model at time t, lit by L (nil: white light),
// or returns nil when its sprite is not a voxel model.
func RigOf(e *Entity, s *Sprite, L *Lighter, t float64) *Rig {
	if !s.Voxel() || s.Def.Voxel != "cat" {
		return nil
	}
	t += e.Phase
	var p catPose
	switch {
	case e.Air != 0:
		// from rising, through the top, to coming down
		u := math.Max(-1, math.Min(1, e.Air/(4.5*Scale)))
		if u > 0 {
			p = catJumpPose(1).lerp(catJumpPose(0), u)
		} else {
			p = catJumpPose(1).lerp(catJumpPose(2), -u)
		}
	case e.Moving:
		p = catTrot(2 * math.Pi * t * s.Def.FPS / catWalk)
	default:
		p = catStand(t)
	}
	scale := e.Scale
	if scale <= 0 {
		scale = 1
	}
	vox := catVox * catPPU / s.Def.PPU * scale // a voxel, in cells
	a := e.Facing * math.Pi / 180
	c, sn := math.Cos(a), math.Sin(a)
	turn := func(m Vec3) Vec3 { return Vec3{c*m.X - sn*m.Y, sn*m.X + c*m.Y, m.Z} }
	r := &Rig{Alb: Vec3{srgbToLinear(float64(catFur.R) / 255), srgbToLinear(float64(catFur.G) / 255), srgbToLinear(float64(catFur.B) / 255)}}
	for _, b := range catRig(p) {
		mid := b.lo.Add(b.hi).Mul(0.5)
		r.Boxes = append(r.Boxes, RigBox{
			C:  e.Pos.Add(turn(b.t.at(mid)).Mul(vox)),
			Ax: [3]Vec3{turn(b.t.ax[0]), turn(b.t.ax[1]), turn(b.t.ax[2])},
			H:  b.hi.Sub(b.lo).Mul(vox / 2),
		})
	}
	g := Vec3{e.Glow, e.Glow, e.Glow}
	for i, n := range [6]Vec3{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}} {
		if L == nil {
			r.Light[i] = Vec3{1, 1, 1}.Mul(0.75 + 0.25*n.Z)
			continue
		}
		r.Light[i] = L.At(e.Pos.Add(Vec3{0, 0, 8 * vox}).Add(n.Mul(6*vox)), n, false).Add(g)
	}
	return r
}

// Trace returns the nearest block of the rig on the ray o + t·d.
func (r *Rig) Trace(o, d Vec3) (float64, Vec3, bool) {
	best, bn, ok := math.Inf(1), Vec3{}, false
	for i := range r.Boxes {
		if t, n, hit := r.Boxes[i].Hit(o, d); hit && t < best {
			best, bn, ok = t, n, true
		}
	}
	return best, bn, ok
}

// drawRig draws a rig into dst over frame f, with depth tests against the
// blocks: 3×3 samples a pixel for its edges.
func drawRig(dst *image.RGBA, f *Frame, r *Rig, silhouette bool) {
	v := &f.View
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i := range r.Boxes {
		for _, p := range r.Boxes[i].Corners() {
			x, y, _ := v.Project(p)
			x0, y0, x1, y1 = math.Min(x0, x), math.Min(y0, y), math.Max(x1, x), math.Max(y1, y)
		}
	}
	exp := f.Env.Exposure
	const ss = 3
	for y := max(int(y0), 0); y < min(int(y1)+1, f.H); y++ {
		for x := max(int(x0), 0); x < min(int(x1)+1, f.W); x++ {
			j := y*f.W + x
			var acc Vec3
			cov, hidden := 0, 0
			for sy := range ss {
				for sx := range ss {
					p, d := v.Ray(float64(x)+(float64(sx)+0.5)/ss, float64(y)+(float64(sy)+0.5)/ss)
					o := p.Add(d.Mul(1000))
					t, n, ok := r.Trace(o, d.Mul(-1))
					if !ok {
						continue
					}
					hp := o.Sub(d.Mul(t))
					dep := float32(hp.Sub(v.Cam.Focus).Dot(v.D))
					if f.Depth[j] > dep+0.02 {
						hidden++
						continue
					}
					c := r.Alb.Hadamard(r.LightOn(n))
					if f.Env.Fog > 0 && f.DepthMax > f.DepthMin {
						far := 1 - math.Max(0, math.Min(1, float64((dep-f.DepthMin)/(f.DepthMax-f.DepthMin))))
						bg := f.BgTop.Lerp(f.BgBottom, (float64(y)+0.5)/float64(f.H)).Mul(1 / math.Max(exp, 1e-3))
						c = c.Lerp(bg, f.Env.Fog*far*far)
					}
					acc = acc.Add(tonemap(c.Mul(exp)))
					cov++
				}
			}
			p := dst.Pix[j*4:]
			if cov == 0 {
				if silhouette && hidden > ss*ss/2 {
					p[0] = uint8(float64(p[0])*0.55 + 0.45*170)
					p[1] = uint8(float64(p[1])*0.55 + 0.45*205)
					p[2] = uint8(float64(p[2])*0.55 + 0.45*255)
				}
				continue
			}
			a := float64(cov) / (ss * ss)
			c := acc.Mul(1 / float64(cov))
			mix := func(old uint8, nv float64) uint8 { return toSRGB8(srgbLUT[old]*(1-a) + nv*a) }
			p[0], p[1], p[2] = mix(p[0], c.X), mix(p[1], c.Y), mix(p[2], c.Z)
		}
	}
}
