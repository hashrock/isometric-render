package engine

import (
	"image/color"
	"math"
)

// The black cat: a rig of voxel blocks (a voxel is an eighth of a cell),
// each turning at its joint, placed in the world each frame (RigOf).
//
// The trot moves its parts out of step: the diagonal legs swing in
// pairs, the hind ones a little behind the front; the hips rise after
// the shoulders, the head after the hips, and the tail's wave runs down
// it from the root.

const (
	catVox   = 1.0 / 8 // a voxel, in cells
	catPPU   = 24      // the size unit of SpriteDef.PPU: at this, a voxel is catVox
	catBodyW = 76      // how wide it stands, in 1/catPPU cells, for its shadow
	catWalk  = 8       // frames of the trot at catFPS: a stride
	catFPS   = 14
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
	t      xform
	lo, hi Vec3 // in the part's frame
}

// catPose is where the rig's joints are.
type catPose struct {
	chest, hips  float64       // heights of the shoulders and hips, voxels
	sway         float64       // the body's turn, degrees
	legs         [4][2]float64 // front left, front right, hind left, hind right: swing and bend, degrees
	nod, headBob float64
	tail         [4][2]float64 // each piece's pitch (from the last) and yaw, degrees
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
		bs = append(bs, catBox{t: t, lo: lo, hi: hi})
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

// catDef is the black cat's def, at the old scale (Upgrade halves PPU).
func catDef() SpriteDef {
	return SpriteDef{Name: "cat", Src: "builtin:cat", Voxel: "cat", PPU: catPPU * Scale}
}
