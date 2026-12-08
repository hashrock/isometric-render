package engine

import (
	"bytes"
	"math"
)

// After an edit only some faces can be lit differently: those whose rays
// to the sky or the sun pass through what changed, those a lamp reaches
// through it, and those that a lamp which came, went or changed reaches.
// Affected finds them, for Rebake.

// box is an axis-aligned box of world space.
type box struct{ lo, hi Vec3 }

func (b box) grow(d float64) box {
	e := Vec3{d, d, d}
	return box{b.lo.Sub(e), b.hi.Add(e)}
}

// dist is how far p is from the box, 0 inside.
func (b box) dist(p Vec3) float64 {
	dx := max(b.lo.X-p.X, 0, p.X-b.hi.X)
	dy := max(b.lo.Y-p.Y, 0, p.Y-b.hi.Y)
	dz := max(b.lo.Z-p.Z, 0, p.Z-b.hi.Z)
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

// hits reports whether p + t·d, t in [0, tmax], passes through the box.
func (b box) hits(p, d Vec3, tmax float64) bool {
	t0, t1 := 0.0, tmax
	for _, a := range [3][4]float64{{p.X, d.X, b.lo.X, b.hi.X}, {p.Y, d.Y, b.lo.Y, b.hi.Y}, {p.Z, d.Z, b.lo.Z, b.hi.Z}} {
		o, v, lo, hi := a[0], a[1], a[2], a[3]
		if math.Abs(v) < 1e-12 {
			if o < lo || o > hi {
				return false
			}
			continue
		}
		ta, tb := (lo-o)/v, (hi-o)/v
		if ta > tb {
			ta, tb = tb, ta
		}
		t0, t1 = max(t0, ta), min(t1, tb)
		if t0 > t1 {
			return false
		}
	}
	return true
}

// changedCells returns the box of the cells in which a and b differ: a
// different block, or the same block lit differently in b's palette (a
// part carved, a color changed). any is false when none do, and all is
// true when they cannot be compared cell by cell (their sizes differ, or
// entries went away).
func changedCells(a, b *World) (bx box, any, all bool) {
	if a.W != b.W || a.D != b.D || a.H != b.H || len(a.Palette) > len(b.Palette) {
		return box{}, true, true
	}
	dirty := changedEntries(a.Palette, b)
	lo := [3]int{a.W, a.D, a.H}
	hi := [3]int{-1, -1, -1}
	i := 0
	for z := range a.H {
		for y := range a.D {
			for x := range a.W {
				if v := b.Vox[i]; a.Vox[i] != v || dirty[v] || dirty[a.Vox[i]] {
					lo = [3]int{min(lo[0], x), min(lo[1], y), min(lo[2], z)}
					hi = [3]int{max(hi[0], x), max(hi[1], y), max(hi[2], z)}
				}
				i++
			}
		}
	}
	if hi[0] < 0 {
		return box{}, false, false
	}
	return box{Vec3{float64(lo[0]), float64(lo[1]), float64(lo[2])}, Vec3{float64(hi[0] + 1), float64(hi[1] + 1), float64(hi[2] + 1)}}, true, false
}

// changedEntries marks the entries of b's palette that give other light
// than in old: new ones, and those whose color, glow or sub-voxels
// changed, or one of whose frames did.
func changedEntries(old []BlockType, b *World) []bool {
	raw := make([]bool, len(b.Palette))
	for i := range b.Palette {
		raw[i] = i >= len(old) || !sameLight(&old[i], &b.Palette[i])
	}
	dirty := append([]bool(nil), raw...)
	for i := range b.Palette {
		if f := b.Palette[i].Frames; f > 1 && !dirty[i] {
			for k := range f {
				if j := b.FrameOf(ID(i), k); int(j) < len(raw) && raw[j] {
					dirty[i] = true
					break
				}
			}
		}
	}
	return dirty
}

// sameLight reports whether two entries give the same light: the same
// colors, glow and parts.
func sameLight(p, q *BlockType) bool {
	return p.Color == q.Color && p.Top == q.Top && p.Pattern == q.Pattern && p.Emit == q.Emit && p.Radius == q.Radius &&
		p.Frames == q.Frames && p.Stride == q.Stride && p.Frame == q.Frame && bytes.Equal(p.Part, q.Part)
}

// Affected returns whether a face of L's world may be lit differently
// than the same face of old's, nil when any may (the sun, the sky or the
// quality changed). Faces that are new have no old light and are lit
// again whatever it returns.
func (L *Lighter) Affected(old *Lighter) func(FaceRef) bool {
	if old == nil || old.Env != L.Env || old.Q != L.Q || L.Q.Bounces >= 2 {
		return nil
	}
	ch, any, all := changedCells(old.W, L.W)
	if all {
		return nil
	}
	// lamps that came, went or changed light all they reach; the others
	// light differently only through the change
	count := map[PointLight]int{}
	for _, pl := range old.Lights {
		count[pl]++
	}
	var moved []PointLight
	var kept []PointLight
	for _, pl := range L.Lights {
		if count[pl] > 0 {
			count[pl]--
			if any && ch.dist(pl.Pos) < pl.Radius {
				kept = append(kept, pl)
			}
			continue
		}
		moved = append(moved, pl)
	}
	for _, pl := range old.Lights {
		if count[pl] > 0 {
			count[pl]--
			moved = append(moved, pl)
		}
	}
	if !any && len(moved) == 0 {
		return func(FaceRef) bool { return false }
	}
	// the rays of each face leave from its lattice, within 0.75 of its
	// middle: a ray from there passes through the change only if the same
	// ray from the middle passes through the change grown by that much
	g := ch.grow(0.75)
	var sky [6][]Vec3
	for f := range 6 {
		n := FaceNormal[f]
		t, b := basis(n)
		for _, sd := range L.skyDirs {
			sky[f] = append(sky[f], t.Mul(sd.X).Add(b.Mul(sd.Y)).Add(n.Mul(sd.Z)))
		}
	}
	sunOn := L.Env.SunIntensity > 0
	far := Vec3{float64(L.W.W), float64(L.W.D), float64(L.W.H)}.Len() + 2
	return func(fr FaceRef) bool {
		p := fr.Point(0.5, 0.5)
		for i := range moved {
			if p.Sub(moved[i].Pos).Len() < moved[i].Radius+1 {
				return true
			}
		}
		if !any {
			return false
		}
		d := ch.dist(p)
		if d <= 1.5 {
			return true
		}
		if d <= L.Q.SkyDist+1 {
			for _, sd := range sky[fr.F] {
				if g.hits(p, sd, L.Q.SkyDist+1) {
					return true
				}
			}
		}
		if sunOn && FaceNormal[fr.F].Dot(L.sun) > -0.2 {
			for _, sd := range L.sunDirs {
				if g.hits(p, sd, far) {
					return true
				}
			}
		}
		for i := range kept {
			pl := &kept[i]
			to := pl.Pos.Sub(p)
			n := to.Len()
			if n >= pl.Radius+1 || n < 1e-9 {
				continue
			}
			if ch.grow(pl.Size+1.5).hits(p, to.Mul(1/n), n) {
				return true
			}
		}
		return false
	}
}
