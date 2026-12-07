package engine

import (
	"image"
	"math"
)

// Thumbnail draws a world on a transparent square of px pixels, fitted to
// its blocks, lit with the day preset: icons for parts and prefabs.
func Thumbnail(w *World, px int) *image.RGBA {
	// the box of the blocks
	lo, hi := [3]int{w.W, w.D, w.H}, [3]int{-1, -1, -1}
	for z := range w.H {
		for y := range w.D {
			for x := range w.W {
				if w.Solid(x, y, z) {
					lo = [3]int{min(lo[0], x), min(lo[1], y), min(lo[2], z)}
					hi = [3]int{max(hi[0], x), max(hi[1], y), max(hi[2], z)}
				}
			}
		}
	}
	if hi[0] < 0 {
		return image.NewRGBA(image.Rect(0, 0, px, px))
	}
	cam := Camera{Focus: V(float64(lo[0]+hi[0]+1)/2, float64(lo[1]+hi[1]+1)/2, float64(lo[2]+hi[2]+1)/2), Zoom: 1}
	v := cam.Bind(px, px)
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i := range 8 {
		c := V(float64(lo[0]+(i&1)*(hi[0]+1-lo[0])), float64(lo[1]+(i>>1&1)*(hi[1]+1-lo[1])), float64(lo[2]+(i>>2&1)*(hi[2]+1-lo[2])))
		x, y, _ := v.Project(c)
		minX, minY, maxX, maxY = math.Min(minX, x), math.Min(minY, y), math.Max(maxX, x), math.Max(maxY, y)
	}
	ext := math.Max(maxX-minX, maxY-minY)
	cam.Zoom = float64(px) * 0.9 / ext
	// center the projected box
	v = cam.Bind(px, px)
	minX, minY, maxX, maxY = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i := range 8 {
		c := V(float64(lo[0]+(i&1)*(hi[0]+1-lo[0])), float64(lo[1]+(i>>1&1)*(hi[1]+1-lo[1])), float64(lo[2]+(i>>2&1)*(hi[2]+1-lo[2])))
		x, y, _ := v.Project(c)
		minX, minY, maxX, maxY = math.Min(minX, x), math.Min(minY, y), math.Max(maxX, x), math.Max(maxY, y)
	}
	cam.Focus = v.OnPlane((minX+maxX)/2, (minY+maxY)/2, cam.Focus.Z)
	env := EnvPreset("day")
	env.Bloom, env.Fog = 0, 0
	L := NewLighter(w, env, nil, Quality{Lattice: 2, SkyRays: 16, SunRays: 2, LampRays: 1, SkyDist: 8})
	lm := L.Bake()
	fr := Render(w, lm, env, cam, RenderOpts{W: px, H: px, SSAA: 2, Outline: 0.3})
	img := fr.Img
	for i := range fr.Face {
		if fr.Face[i] < 0 {
			img.Pix[i*4], img.Pix[i*4+1], img.Pix[i*4+2], img.Pix[i*4+3] = 0, 0, 0, 0
		}
	}
	return img
}

// PartWorld returns a one-cell world holding entry id of pal.
func PartWorld(pal []BlockType, id uint8) *World {
	w := &World{W: 1, D: 1, H: 1, Vox: []uint8{id}, Palette: pal}
	return w
}

// PrefabWorld returns a world holding one instance of the scene's prefab.
func (s *Scene) PrefabWorld(name string) *World {
	p := s.Prefab(name)
	if p == nil {
		return PartWorld(s.World.Palette, 0)
	}
	t := &Scene{World: &World{W: p.Size[0], D: p.Size[1], H: p.Size[2], Vox: make([]uint8, p.Size[0]*p.Size[1]*p.Size[2]), Palette: s.World.Palette},
		Prefabs: s.Prefabs, Instances: []Instance{{Prefab: name}}}
	w, _ := t.Build()
	return w
}
