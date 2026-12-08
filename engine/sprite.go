package engine

import (
	"image"
	"math"
	"sort"
)

// SpriteDef declares a character of a scene: a built-in voxel model
// (only "cat" for now), drawn as blocks in the scene.
type SpriteDef struct {
	Name string `json:"name"`
	// Src is "builtin:cat" for the cat: older files name it only so.
	Src   string  `json:"src,omitempty"`
	Voxel string  `json:"voxel,omitempty"`
	PPU   float64 `json:"ppu,omitempty"` // size: catPPU is the cat's own
}

// ppu returns the def's size unit, the cat's own unless set.
func (d *SpriteDef) ppu() float64 {
	if d.PPU > 0 {
		return d.PPU
	}
	return catPPU
}

// ShadowR returns the radius of the contact shadow, in cells, at the
// entity's scale.
func (d *SpriteDef) ShadowR(scale float64) float64 {
	return 0.32 * scale * catBodyW / d.ppu()
}

// keepCats returns the voxel models of defs and the entities that use
// them: older files also had image sprites, which are dropped.
func keepCats(defs []SpriteDef, ents []Entity) ([]SpriteDef, []Entity) {
	var kd []SpriteDef
	have := map[string]bool{}
	for _, d := range defs {
		if d.Src == "builtin:cat" || d.Voxel == "cat" {
			kd = append(kd, SpriteDef{Name: d.Name, Src: "builtin:cat", Voxel: "cat", PPU: d.PPU})
			have[d.Name] = true
		}
	}
	var ke []Entity
	for _, e := range ents {
		if have[e.Sprite] {
			ke = append(ke, e)
		}
	}
	return kd, ke
}

// Entity is a character placed in the world.
type Entity struct {
	Name   string  `json:"name"`
	Sprite string  `json:"sprite"` // the SpriteDef it is
	Pos    Vec3    `json:"pos"`    // feet, world units
	Facing float64 `json:"facing"` // world heading, degrees (0 = +X)
	Moving bool    `json:"moving,omitempty"`
	// Air is the vertical speed while off the ground (cells per second,
	// up positive), 0 on it: a jumping character shows its jump.
	Air    float64 `json:"-"`
	Scale  float64 `json:"scale,omitempty"`
	Phase  float64 `json:"phase,omitempty"` // animation time offset, seconds
	Shadow *bool   `json:"shadow,omitempty"`
	// Silhouette shows the character through the blocks in front of it.
	Silhouette bool `json:"silhouette,omitempty"`
}

// Composite draws entities into dst (a copy of f.Img), lit by L, with depth
// tests against the blocks and soft contact shadows.
func Composite(dst *image.RGBA, f *Frame, L *Lighter, ents []Entity, defs map[string]*SpriteDef, t float64) {
	v := &f.View
	type item struct {
		e     *Entity
		depth float64
	}
	items := make([]item, 0, len(ents))
	for i := range ents {
		_, _, d := v.Project(ents[i].Pos)
		items = append(items, item{&ents[i], d})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].depth < items[j].depth })
	for _, it := range items {
		e := it.e
		d := defs[e.Sprite]
		r := RigOf(e, d, L, t)
		if r == nil {
			continue
		}
		if e.Shadow == nil || *e.Shadow {
			blobShadow(dst, f, e.Pos, d.ShadowR(e.scale()))
		}
		drawRig(dst, f, r, e.Silhouette)
	}
}

// scale returns the entity's scale, 1 unless set.
func (e *Entity) scale() float64 {
	if e.Scale <= 0 {
		return 1
	}
	return e.Scale
}

// blobShadow darkens the visible ground around feet.
func blobShadow(dst *image.RGBA, f *Frame, feet Vec3, r float64) {
	v := &f.View
	r = max(r, 0.2)
	var minX, minY, maxX, maxY = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, o := range [4][2]float64{{-r, -r}, {r, -r}, {-r, r}, {r, r}} {
		x, y, _ := v.Project(feet.Add(Vec3{o[0], o[1], 0}))
		minX, minY, maxX, maxY = math.Min(minX, x), math.Min(minY, y), math.Max(maxX, x), math.Max(maxY, y)
	}
	for y := max(int(minY), 0); y < min(int(maxY)+1, f.H); y++ {
		for x := max(int(minX), 0); x < min(int(maxX)+1, f.W); x++ {
			j := y*f.W + x
			if f.Face[j] < 0 {
				continue
			}
			p := v.OnPlane(float64(x)+0.5, float64(y)+0.5, feet.Z)
			dx, dy := p.X-feet.X, p.Y-feet.Y
			d2 := (dx*dx + dy*dy) / (r * r)
			if d2 >= 1 {
				continue
			}
			_, _, pd := v.Project(p)
			if math.Abs(float64(f.Depth[j])-pd) > 0.06 {
				continue
			}
			k := 1 - 0.5*math.Pow(1-d2, 1.5)
			px := dst.Pix[j*4:]
			px[0], px[1], px[2] = uint8(float64(px[0])*k), uint8(float64(px[1])*k), uint8(float64(px[2])*k)
		}
	}
}
