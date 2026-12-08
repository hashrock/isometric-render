package engine

import (
	"image"
	"image/color"
	"math"
)

// The black cat: a rig of voxel blocks (a voxel is an eighth of a cell),
// each turning at its joint, drawn into a sprite sheet in the "dir8"
// layout: 8 rows, one per screen heading (row r faces r×45° on the
// screen, 0 right, 90 down), and 12 columns: standing, a trot of 8, and
// a jump of 3 (rising, at the top, coming down).
//
// The trot moves its parts out of step: the diagonal legs swing in
// pairs, the hind ones a little behind the front; the hips rise after
// the shoulders, the head after the hips, and the tail's wave runs down
// it from the root.

const (
	catVox    = 1.0 / 8 // a voxel, in cells
	catPPU    = 24      // art pixels per cell height
	catW      = 108     // frame size, art pixels
	catH      = 104
	catFootY  = 24 // the feet, art pixels above the frame's bottom
	catBodyW  = 76 // how wide it stands, for its shadow
	catWalk   = 8
	catJump   = 3
	catFrames = 1 + catWalk + catJump
)

// fur: the cat is all black
var catFur = color.RGBA{0x34, 0x30, 0x3d, 255}

// xform places a part: its axes (columns of a rotation) and its origin,
// in the model's voxels (x along the body to the head, y across, z up,
// the feet's middle at the origin).
type xform struct {
	ax [3]Vec3
	o  Vec3
}

var ident = xform{ax: [3]Vec3{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}}

func (t xform) at(p Vec3) Vec3 {
	return t.o.Add(t.ax[0].Mul(p.X)).Add(t.ax[1].Mul(p.Y)).Add(t.ax[2].Mul(p.Z))
}

func (t xform) dir(p Vec3) Vec3 {
	return t.ax[0].Mul(p.X).Add(t.ax[1].Mul(p.Y)).Add(t.ax[2].Mul(p.Z))
}

// then is t moved to its point p and turned by r there: a child's frame.
func (t xform) then(p Vec3, r [3]Vec3) xform {
	return xform{ax: [3]Vec3{t.dir(r[0]), t.dir(r[1]), t.dir(r[2])}, o: t.at(p)}
}

// pitch turns about y, raising +x (and swinging a leg's foot forward)
// for positive degrees.
func pitch(deg float64) [3]Vec3 {
	a := deg * math.Pi / 180
	c, s := math.Cos(a), math.Sin(a)
	return [3]Vec3{{c, 0, s}, {0, 1, 0}, {-s, 0, c}}
}

// yaw turns about z, +x toward +y.
func yaw(deg float64) [3]Vec3 {
	a := deg * math.Pi / 180
	c, s := math.Cos(a), math.Sin(a)
	return [3]Vec3{{c, s, 0}, {-s, c, 0}, {0, 0, 1}}
}

func turn(a, b [3]Vec3) [3]Vec3 {
	t := xform{ax: a}
	return [3]Vec3{t.dir(b[0]), t.dir(b[1]), t.dir(b[2])}
}

// catBox is one block of the rig, a box in its part's frame.
type catBox struct {
	t        xform
	lo, hi   Vec3 // in the part's frame
	min, max Vec3 // its bounds in the model, for culling
}

func (b *catBox) bound() {
	b.min, b.max = V(math.Inf(1), math.Inf(1), math.Inf(1)), V(math.Inf(-1), math.Inf(-1), math.Inf(-1))
	for i := range 8 {
		p := b.t.at(V(pick(i&1, b.lo.X, b.hi.X), pick(i&2, b.lo.Y, b.hi.Y), pick(i&4, b.lo.Z, b.hi.Z)))
		b.min = V(math.Min(b.min.X, p.X), math.Min(b.min.Y, p.Y), math.Min(b.min.Z, p.Z))
		b.max = V(math.Max(b.max.X, p.X), math.Max(b.max.Y, p.Y), math.Max(b.max.Z, p.Z))
	}
}

func pick(bit int, a, b float64) float64 {
	if bit != 0 {
		return b
	}
	return a
}

// hit intersects the ray o + t·d with the box: the distance and the
// face's normal, in the model.
func (b *catBox) hit(o, d Vec3) (float64, Vec3, bool) {
	q := o.Sub(b.t.o)
	lo := [3]float64{b.lo.X, b.lo.Y, b.lo.Z}
	hi := [3]float64{b.hi.X, b.hi.Y, b.hi.Z}
	t0, t1 := math.Inf(-1), math.Inf(1)
	axis, sign := 0, 1.0
	for a := range 3 {
		p, v := q.Dot(b.t.ax[a]), d.Dot(b.t.ax[a])
		if math.Abs(v) < 1e-12 {
			if p < lo[a] || p > hi[a] {
				return 0, Vec3{}, false
			}
			continue
		}
		ta, tb := (lo[a]-p)/v, (hi[a]-p)/v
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
	return t0, b.t.ax[axis].Mul(sign), true
}

// catPose is where the rig's joints are.
type catPose struct {
	chest, hips  float64       // heights of the shoulders and hips, voxels
	sway         float64       // the body's turn, degrees
	legs         [4][2]float64 // front left, front right, hind left, hind right: swing and bend, degrees
	nod, headBob float64
	tail         [4][2]float64 // each piece's pitch (from the last) and yaw, degrees
}

// catPoseAt returns frame f's pose: 0 standing, 1..8 the trot, then the
// jump.
func catPoseAt(f int) catPose {
	switch {
	case f == 0:
		return catStand(0)
	case f <= catWalk:
		return catTrot(float64(f-1) / catWalk * 2 * math.Pi)
	}
	return catJumpPose(f - 1 - catWalk)
}

// catStand is the cat standing, its tail swaying slowly at time t.
func catStand(t float64) catPose {
	var p catPose
	p.legs = [4][2]float64{{0, 0}, {0, 0}, {14, -24}, {14, -24}}
	p.tail = [4][2]float64{{28, 0}, {-22, 0}, {-30, 0}, {-38, 0}}
	// breathing, and the tail's tip wandering
	p.chest = 0.15 * math.Sin(t*2.2)
	p.hips = 0.1 * math.Sin(t*2.2-0.5)
	for i := range p.tail {
		p.tail[i][1] = (3 + 4*float64(i)) * math.Sin(t*1.3-0.7*float64(i))
	}
	return p
}

// catTrot is the trot at phase ph (radians, a stride each turn).
func catTrot(ph float64) catPose {
	var p catPose
	const lag = 0.55 // the hind legs follow the front ones
	leg := func(psi, reach, rest, fold float64) [2]float64 {
		lift := math.Pow(math.Max(0, math.Cos(psi)), 1.4) // swinging forward, off the ground
		return [2]float64{rest + reach*math.Sin(psi), -fold*lift + (-rest * 1.7)}
	}
	p.legs[0] = leg(ph, 30, 0, 75)
	p.legs[3] = leg(ph+lag, 26, 14, 60)
	p.legs[1] = leg(ph+math.Pi, 30, 0, 75)
	p.legs[2] = leg(ph+math.Pi+lag, 26, 14, 60)
	// a bounce each step: the shoulders, then the hips, then the head
	p.chest = 0.75 * math.Cos(2*ph)
	p.hips = 0.75 * math.Cos(2*ph-0.9)
	p.headBob = 0.6 * math.Cos(2*ph-1.5)
	p.nod = 5 * math.Sin(2*ph-1.7)
	p.sway = 4 * math.Sin(ph-0.6)
	for i := range p.tail {
		p.tail[i][1] = (8 + 6*float64(i)) * math.Sin(ph-0.8*float64(i+1))
	}
	p.tail[0][0] = 38 + 6*math.Cos(2*ph-2)
	p.tail[1][0], p.tail[2][0], p.tail[3][0] = -14, -24, -32
	return p
}

// catJumpPose is the jump's pose k: 0 rising, 1 at the top, 2 coming down.
func catJumpPose(k int) catPose {
	var p catPose
	switch k {
	case 0: // rising: pushed off with the hind legs, the front ones tucked
		p.chest, p.hips = 1.8, -0.9
		p.legs = [4][2]float64{{62, -100}, {54, -105}, {-52, 10}, {-60, 14}}
		p.nod = -10
		p.tail = [4][2]float64{{66, 0}, {10, 4}, {6, 6}, {4, 6}}
	case 1: // at the top: drawn into a ball
		p.chest, p.hips = 1.2, 1.4
		p.legs = [4][2]float64{{70, -135}, {64, -130}, {62, -125}, {56, -120}}
		p.nod = -4
		p.tail = [4][2]float64{{80, 0}, {-30, 8}, {-34, 10}, {-38, 10}}
	default: // coming down: the front paws reach for the ground
		p.chest, p.hips = -1.2, 1.4
		p.legs = [4][2]float64{{42, 6}, {34, 4}, {40, -110}, {32, -105}}
		p.nod = 10
		p.tail = [4][2]float64{{8, 0}, {-8, -6}, {-14, -8}, {-20, -8}}
	}
	return p
}

// lerp blends pose p toward q by k.
func (p catPose) lerp(q catPose, k float64) catPose {
	l := func(a, b float64) float64 { return a + (b-a)*k }
	r := catPose{chest: l(p.chest, q.chest), hips: l(p.hips, q.hips), sway: l(p.sway, q.sway), nod: l(p.nod, q.nod), headBob: l(p.headBob, q.headBob)}
	for i := range r.legs {
		r.legs[i] = [2]float64{l(p.legs[i][0], q.legs[i][0]), l(p.legs[i][1], q.legs[i][1])}
		r.tail[i] = [2]float64{l(p.tail[i][0], q.tail[i][0]), l(p.tail[i][1], q.tail[i][1])}
	}
	return r
}

// catRig builds the cat's blocks in pose p, facing +x.
func catRig(p catPose) []catBox {
	var bs []catBox
	add := func(t xform, lo, hi Vec3) {
		b := catBox{t: t, lo: lo, hi: hi}
		b.bound()
		bs = append(bs, b)
	}
	// the body: its shoulders at x 1.5, its hips at x −5.5
	const span = 7.0
	mid := 6.5 + (p.chest+p.hips)/2
	body := ident.then(V(-1, 0, mid), turn(yaw(p.sway), pitch(math.Atan2(p.chest-p.hips, span)*180/math.Pi)))
	add(body, V(-6.5, -3, -2.5), V(4.5, 3, 1.5)) // the upper edges rounded:
	add(body, V(-6.5, -2, 1.5), V(4.5, 2, 2.5))
	// legs: a thigh and a shin, turning at the shoulder or hip and the knee
	for i, l := range p.legs {
		x, y := 2.5, -2.0 // front left
		if i >= 2 {
			x = -4.5
		}
		if i%2 == 1 {
			y = 2
		}
		thigh := body.then(V(x, y, -1.5), pitch(l[0]))
		add(thigh, V(-1, -1, -2.6), V(1, 1, 0.5))
		shin := thigh.then(V(0, 0, -2.6), pitch(l[1]))
		add(shin, V(-0.9, -0.9, -2.4), V(0.9, 0.9, 0.2))
	}
	// the head, a little behind the body's bounce, its corners rounded
	head := body.then(V(4, 0, 0.5+p.headBob), turn(pitch(-math.Atan2(p.chest-p.hips, span)*180/math.Pi*0.7), pitch(-p.nod)))
	add(head, V(-1, -4, 0.5), V(5, 4, 5.5))
	add(head, V(-1, -3, -0.5), V(5, 3, 6.5))
	add(head, V(5, -2, 0.5), V(6, 2, 2.5)) // the muzzle
	for _, sd := range []float64{-1, 1} {
		for k := range 3 {
			w := 3 - float64(k) // the ear narrows to its tip
			y0, y1 := 4-w, 4.0
			if sd < 0 {
				y0, y1 = -4, -4+w
			}
			add(head, V(0, y0, 6.5+float64(k)), V(2, y1, 7.5+float64(k)))
		}
	}
	// the tail, from the back of the hips, each piece following the last
	t := body.then(V(-6.5, 0, 1.2), pitch(0))
	for _, s := range p.tail {
		// the root leans back from straight up (a positive pitch tilts +z
		// toward -x); the rest curl on from the last
		t = t.then(V(0, 0, 0), turn(yaw(s[1]), pitch(s[0])))
		add(t, V(-0.8, -0.8, -0.3), V(0.8, 0.8, 2.3))
		t = t.then(V(0, 0, 2), pitch(0))
	}
	return bs
}

// catDef is the black cat's sprite, at the old scale (Upgrade halves PPU).
func catDef() SpriteDef {
	return SpriteDef{Name: "cat", Src: "builtin:cat", Layout: "dir8", FPS: 14, PPU: catPPU * Scale, FootY: catFootY, Walk: catWalk, Jump: catJump, BodyW: catBodyW, Voxel: "cat"}
}

// catSheet draws the cat's sprite sheet.
func catSheet() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, catW*catFrames, catH*8))
	rigs := make([][]catBox, catFrames)
	for f := range rigs {
		rigs[f] = catRig(catPoseAt(f))
	}
	s := catPPU / K                // art pixels per cell, along a screen axis's half tile
	dw := Vec3{1, 1, 1 / K}.Norm() // toward the viewer, camera angle 0
	fur := Vec3{srgbToLinear(float64(catFur.R) / 255), srgbToLinear(float64(catFur.G) / 255), srgbToLinear(float64(catFur.B) / 255)}
	const ss = 4
	for r := range 8 {
		phi := float64(r*45-45) * math.Pi / 180
		c, sn := math.Cos(phi), math.Sin(phi)
		// world to model and back: undo the heading, in voxels
		toModel := func(v Vec3) Vec3 {
			return Vec3{(c*v.X + sn*v.Y) / catVox, (-sn*v.X + c*v.Y) / catVox, v.Z / catVox}
		}
		toWorld := func(m Vec3) Vec3 {
			return Vec3{(c*m.X - sn*m.Y) * catVox, (sn*m.X + c*m.Y) * catVox, m.Z * catVox}
		}
		// the art pixel a model point is seen at
		toPx := func(m Vec3) (float64, float64) {
			w := toWorld(m)
			g := w.Sub(dw.Mul(w.Z / dw.Z))
			return (g.X-g.Y)*s + catW/2, (g.X+g.Y)*s/2 + (catH - catFootY)
		}
		d := toModel(dw.Mul(-1))
		for f, bs := range rigs {
			// each block's box on the picture
			type span struct{ x0, y0, x1, y1 float64 }
			boxes := make([]span, len(bs))
			for i, b := range bs {
				sp := span{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
				for k := range 8 {
					x, y := toPx(V(pick(k&1, b.min.X, b.max.X), pick(k&2, b.min.Y, b.max.Y), pick(k&4, b.min.Z, b.max.Z)))
					sp = span{math.Min(sp.x0, x), math.Min(sp.y0, y), math.Max(sp.x1, x), math.Max(sp.y1, y)}
				}
				boxes[i] = sp
			}
			for py := range catH {
				for px := range catW {
					var near []int
					for i, sp := range boxes {
						if float64(px+1) >= sp.x0 && float64(px) <= sp.x1 && float64(py+1) >= sp.y0 && float64(py) <= sp.y1 {
							near = append(near, i)
						}
					}
					if len(near) == 0 {
						continue
					}
					var acc Vec3
					cov := 0.0
					for j := range ss {
						for i := range ss {
							// the ground point seen at this sample
							a := (float64(px) + (float64(i)+0.5)/ss - catW/2) / s
							b := (float64(py) + (float64(j)+0.5)/ss - (catH - catFootY)) / (s / 2)
							g := Vec3{(a + b) / 2, (b - a) / 2, 0}
							o := toModel(g.Add(dw.Mul(4)))
							best, n := math.Inf(1), Vec3{}
							for _, k := range near {
								if t, nm, ok := bs[k].hit(o, d); ok && t < best {
									best, n = t, nm
								}
							}
							if math.IsInf(best, 1) {
								continue
							}
							// the face's normal in the world: light from above, and
							// from the viewer's right
							wx, wy := c*n.X-sn*n.Y, sn*n.X+c*n.Y
							side := 0.69 + 0.09*(wy-wx)/math.Max(math.Hypot(wx, wy), 1e-9)
							shade := side * (1 - math.Abs(n.Z))
							if n.Z > 0 {
								shade += 1.2 * n.Z // the sheen on its back
							} else {
								shade += 0.4 * -n.Z
							}
							acc = acc.Add(fur.Mul(shade))
							cov++
						}
					}
					if cov == 0 {
						continue
					}
					a := cov / (ss * ss)
					acc = acc.Mul(1 / cov)
					to8 := func(x float64) uint8 { return uint8(math.Round(linearToSRGB(x) * 255 * a)) }
					img.SetRGBA(f*catW+px, r*catH+py, color.RGBA{to8(acc.X), to8(acc.Y), to8(acc.Z), uint8(math.Round(a * 255))})
				}
			}
		}
	}
	return img
}
