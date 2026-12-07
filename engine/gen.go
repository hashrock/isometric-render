package engine

import "math"

// Block indices of the default palette.
const (
	BAir ID = iota
	BGrass
	BDirt
	BStone
	BSand
	BLog
	BPlanks
	BLeaves
	BBrick
	BWater
	BSnow
	BLamp
	BCrystal
	BRoof
	BWhite
	BPink
)

func noise2(x, y float64, seed int) float64 {
	// value noise, smooth
	xi, yi := math.Floor(x), math.Floor(y)
	tx, ty := x-xi, y-yi
	tx, ty = tx*tx*(3-2*tx), ty*ty*(3-2*ty)
	ix, iy := int(xi), int(yi)
	a, b := hashf(ix, iy, seed), hashf(ix+1, iy, seed)
	c, d := hashf(ix, iy+1, seed), hashf(ix+1, iy+1, seed)
	return (a*(1-tx)+b*tx)*(1-ty) + (c*(1-tx)+d*tx)*ty
}

// DemoScene builds a small diorama: an island with hills, a pond, trees,
// a cottage with a lamp, a crystal cave mouth, a hero, a slime and a fire.
func DemoScene(size int) *Scene {
	s := demoLegacy(size)
	s.Upgrade()
	w := s.World
	// halve the steps of the hills and of the roof
	var raised []int
	for range 4 { // taller cliffs take a few passes
		r := w.SmoothSteps([]ID{BGrass, BSnow, BDirt, BStone}, func(v ID) (ID, ID) {
			switch v {
			case BGrass, BSnow:
				return v, BDirt
			}
			return v, v
		})
		if len(r) == 0 {
			break
		}
		raised = append(raised, r...)
	}
	w.SmoothSteps([]ID{BRoof}, func(v ID) (ID, ID) { return BRoof, BRoof })
	// characters stand on the raised ground
	up := map[int]bool{}
	for _, c := range raised {
		up[c] = true
	}
	for i := range s.Entities {
		e := &s.Entities[i]
		x, y := int(e.Pos.X), int(e.Pos.Y)
		for up[x+y*w.W] && w.Solid(x, y, int(e.Pos.Z)) {
			e.Pos.Z++
		}
	}
	// the cat sits on flat ground, not in a dip the steps would hide it in
	for i := range s.Entities {
		if e := &s.Entities[i]; e.Sprite == "cat" {
			e.Pos = flatSpot(w, e.Pos, 2, 8)
		}
	}
	for i := range s.Lights {
		l := &s.Lights[i]
		if x, y := int(l.Pos.X), int(l.Pos.Y); up[x+y*w.W] {
			l.Pos.Z = max(l.Pos.Z, float64(w.Height(x, y))+0.6)
		}
	}
	return s
}

// flatSpot returns the nearest place to p, within reach cells, whose
// columns within r all stand as high and open to the sky: the middle of
// a cell on that ground. p if there is none.
func flatSpot(w *World, p Vec3, r, reach int) Vec3 {
	px, py := int(p.X), int(p.Y)
	best, bd := p, math.Inf(1)
	for y := py - reach; y <= py+reach; y++ {
		for x := px - reach; x <= px+reach; x++ {
			h := w.Height(x, y)
			if h <= 0 || w.Get(x, y, h-1) == BWater {
				continue
			}
			ok := true
			for j := y - r; j <= y+r && ok; j++ {
				for i := x - r; i <= x+r; i++ {
					if i < 0 || j < 0 || i >= w.W || j >= w.D || w.Height(i, j) != h {
						ok = false
						break
					}
				}
			}
			if d := math.Hypot(float64(x-px), float64(y-py)); ok && d < bd {
				best, bd = V(float64(x)+0.5, float64(y)+0.5, float64(h)), d
			}
		}
	}
	return best
}

func demoLegacy(size int) *Scene {
	if size <= 0 {
		size = 32
	}
	const hgt = 16
	s := newLegacyScene(size, size, hgt)
	w := s.World
	c := float64(size) / 2
	for y := range size {
		for x := range size {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			// island falloff
			d := math.Hypot(fx-c, fy-c) / c
			n := noise2(fx/7, fy/7, 1)*0.7 + noise2(fx/3, fy/3, 2)*0.3
			h := int(2 + n*5 - smoothstep(0.65, 1.0, d)*6)
			// a hill in the back corner
			hill := math.Max(0, 1-math.Hypot(fx-c*0.45, fy-c*0.45)/(c*0.45))
			h += int(hill * 5)
			if d > 1.0 {
				continue
			}
			h = max(h, 1)
			for z := range h {
				b := BDirt
				switch {
				case z < h-3:
					b = BStone
				case z == h-1:
					b = BGrass
				}
				w.Set(x, y, z, b)
			}
			if h >= 8 {
				w.Set(x, y, h-1, BSnow)
			}
		}
	}
	// pond
	px, py := int(c*1.35), int(c*0.8)
	for y := py - 3; y <= py+3; y++ {
		for x := px - 4; x <= px+4; x++ {
			if math.Hypot(float64(x-px)/4.2, float64(y-py)/3.2) > 1 {
				continue
			}
			top := w.Height(x, y)
			for z := 2; z < top; z++ {
				w.Set(x, y, z, BAir)
			}
			w.Set(x, y, 1, BSand)
			w.Set(x, y, 2, BWater)
		}
	}
	// cottage
	hx, hy := int(c*0.9), int(c*1.15)
	base := 0
	for y := hy; y < hy+6; y++ {
		for x := hx; x < hx+7; x++ {
			base = max(base, w.Height(x, y))
		}
	}
	for y := hy; y < hy+6; y++ {
		for x := hx; x < hx+7; x++ {
			for z := w.Height(x, y); z < base; z++ {
				w.Set(x, y, z, BStone)
			}
			w.Set(x, y, base-1, BPlanks)
		}
	}
	for z := base; z < base+4; z++ {
		for y := hy; y < hy+6; y++ {
			for x := hx; x < hx+7; x++ {
				if x == hx || x == hx+6 || y == hy || y == hy+5 {
					b := BWhite
					if (x == hx || x == hx+6) && (y == hy || y == hy+5) {
						b = BLog
					}
					w.Set(x, y, z, b)
				}
			}
		}
	}
	// door and window
	w.Set(hx+3, hy+5, base, BAir)
	w.Set(hx+3, hy+5, base+1, BAir)
	w.Set(hx+6, hy+2, base+1, BAir)
	w.Set(hx+6, hy+3, base+1, BAir)
	// roof: a gable along x
	for i := range 4 {
		z := base + 4 + i
		for x := hx - 1; x <= hx+7; x++ {
			for y := hy - 1 + i; y <= hy+6-i; y++ {
				if y == hy-1+i || y == hy+6-i || i == 3 {
					w.Set(x, y, z, BRoof)
				}
			}
		}
		if i < 3 {
			for y := hy + i; y <= hy+5-i; y++ {
				w.Set(hx, y, z, BWhite)
				w.Set(hx+6, y, z, BWhite)
			}
		}
	}
	// lamp post by the door
	lx, ly := hx+5, hy+7
	lz := w.Height(lx, ly)
	w.Set(lx, ly, lz, BLog)
	w.Set(lx, ly, lz+1, BLog)
	w.Set(lx, ly, lz+2, BLamp)
	// trees
	for i, t := range [][2]float64{{0.35, 1.3}, {0.55, 1.55}, {1.45, 1.35}, {1.2, 0.35}, {0.75, 0.55}, {1.6, 1.0}} {
		tx, ty := int(c*t[0]), int(c*t[1])
		if w.Get(tx, ty, w.Height(tx, ty)-1) != BGrass {
			continue
		}
		tz := w.Height(tx, ty)
		th := 2 + i%2
		trunk, trunkTop := w.Named("trunk"), w.Named("trunk-top")
		for z := tz; z < tz+th; z++ {
			w.Set(tx, ty, z, trunk)
		}
		w.Set(tx, ty, tz+th-1, trunkTop)
		leaf := BLeaves
		if i%3 == 2 {
			leaf = BPink
		}
		// a round crown, grown in the finer grid (Upgrade)
		s.crowns = append(s.crowns, crown{c: Vec3{float64(tx) + 0.5, float64(ty) + 0.5, float64(tz+th) + 1.3},
			r: Vec3{2.6, 2.6, 2.1}, leaf: leaf, seed: i + 1})
	}
	// crystals in the hill
	for _, p := range [][2]int{{int(c * 0.35), int(c * 0.6)}, {int(c * 0.6), int(c * 0.3)}} {
		z := w.Height(p[0], p[1])
		w.Set(p[0], p[1], z, BCrystal)
	}
	s.Camera = Camera{Focus: Vec3{c, c, 3}, Zoom: 20}
	s.Defs = []SpriteDef{
		catDef(),
		{Name: "hero", Src: "builtin:hero", Layout: "rpgmaker", FPS: 6, PPU: 12},
		{Name: "slime", Src: "builtin:slime", Layout: "strip", FrameW: 16, FPS: 5, PPU: 12},
		{Name: "flame", Src: "builtin:flame", Layout: "gif", PPU: 12},
	}
	put := func(name, sp string, x, y int, facing float64, extra func(*Entity)) {
		e := Entity{Name: name, Sprite: sp, Pos: Vec3{float64(x) + 0.5, float64(y) + 0.5, float64(w.Height(x, y))}, Facing: facing}
		if extra != nil {
			extra(&e)
		}
		s.Entities = append(s.Entities, e)
	}
	put("cat", "cat", hx+3, hy+8, 90, func(e *Entity) { e.Silhouette = true })
	put("slime", "slime", hx+8, hy+9, 180, nil)
	fx, fy := hx-3, hy+8
	put("campfire", "flame", fx, fy, 0, func(e *Entity) { e.Glow = 3; f := false; e.Shadow = &f })
	s.Lights = append(s.Lights, PointLight{Pos: Vec3{float64(fx) + 0.5, float64(fy) + 0.5, float64(w.Height(fx, fy)) + 0.6},
		Color: "#ff9a48", Intensity: 6, Radius: 9, Size: 0.3})
	s.addLegacyPrefabs()
	return s
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
