package engine

import (
	"fmt"
	"strings"
)

// Sample scenes built from the library's parts and prefabs.

// SampleNames lists the scenes Sample builds.
var SampleNames = []string{"room", "town", "city"}

// Sample returns a named sample scene, or nil.
func Sample(name string) *Scene {
	switch name {
	case "room":
		return RoomScene()
	case "town":
		return TownScene()
	case "city":
		return CityScene()
	case "demo":
		return DemoScene(32)
	}
	return nil
}

// id returns the palette index of a named entry ("chair@w" for a turned
// part); it panics on unknown names, which are bugs in the samples.
func (s *Scene) id(name string) ID {
	if name == "air" {
		return 0
	}
	if v := s.World.Named(name); v != 0 {
		return v
	}
	panic("samples: no palette entry " + name)
}

// put sets cell x, y, z of the scene's own blocks to a named entry.
func (s *Scene) put(x, y, z int, name string) { s.World.Set(x, y, z, s.id(name)) }

func (s *Scene) fill(x0, y0, z0, x1, y1, z1 int, name string) {
	s.World.Fill(x0, y0, z0, x1, y1, z1, s.id(name))
}

// place adds an instance of a prefab.
func (s *Scene) place(name string, x, y, z, rot int) {
	if s.Prefab(name) == nil {
		panic("samples: no prefab " + name)
	}
	s.Instances = append(s.Instances, Instance{Prefab: name, At: [3]int{x, y, z}, Rot: rot})
}

// pfb builds a prefab with names.
type pfb struct {
	s *Scene
	p *Prefab
}

func (s *Scene) newPrefab(name, tags string, w, d, h int) *pfb {
	p := NewPrefab(name, w, d, h)
	p.Tags = tags
	s.Prefabs = append(s.Prefabs, p)
	return &pfb{s, p}
}

func (b *pfb) put(x, y, z int, name string) *pfb { b.p.Set(x, y, z, b.s.id(name)); return b }
func (b *pfb) fill(x0, y0, z0, x1, y1, z1 int, name string) *pfb {
	b.p.Fill(x0, y0, z0, x1, y1, z1, b.s.id(name))
	return b
}
func (b *pfb) child(name string, x, y, z, rot int) *pfb {
	if b.s.Prefab(name) == nil {
		panic("samples: no prefab " + name)
	}
	b.p.Children = append(b.p.Children, Instance{Prefab: name, At: [3]int{x, y, z}, Rot: rot})
	return b
}

// facing names a part turned to face +y (0), +x (1), -y (2) or -x (3), for
// parts whose front is +y.
func facing(name string, dir int) string {
	return name + [4]string{"", "@e", "@n", "@w"}[dir]
}

// AddLibraryPrefabs adds the sample prefabs (trees, houses, tower
// floors, ...) and the pieces of the library's parts to a scene, matching
// palette entries by name; prefabs the scene already has are kept.
func (s *Scene) AddLibraryPrefabs() {
	l := newLegacyScene(1, 1, 1)
	l.addLegacyPrefabs()
	l.Upgrade()
	ids := map[string]ID{}
	for i, b := range s.World.Palette {
		ids[b.Name] = ID(i)
	}
	for _, p := range l.Prefabs {
		if s.Prefab(p.Name) != nil {
			continue
		}
		for i, v := range p.Vox {
			if v == 0 {
				continue
			}
			name := l.World.Palette[v].Name
			if _, ok := ids[name]; !ok && strings.HasPrefix(name, "leafy-") {
				// a crown's part: bring it and its turns over
				for r := range 4 {
					b := l.World.Palette[int(v)+r]
					b.Part = append([]uint8(nil), b.Part...)
					ids[b.Name] = ID(len(s.World.Palette))
					s.World.Palette = append(s.World.Palette, b)
					s.World.prepEntry(len(s.World.Palette) - 1)
				}
			}
			p.Vox[i] = ids[name]
		}
		s.Prefabs = append(s.Prefabs, p)
	}
}

// addLegacyPrefabs adds the sample prefabs in the old scale.
func (s *Scene) addLegacyPrefabs() {
	// a round tree
	// leaves round off where they show, so a diamond of leaf blocks
	// reads as a soft crown over a slim trunk
	tree := func(name, leaf string) {
		b := s.newPrefab(name, "nature", 3, 3, 6)
		b.put(1, 1, 0, "trunk").put(1, 1, 1, "trunk-top")
		// the crown is grown in the finer grid (Upgrade)
		b.p.crowns = append(b.p.crowns, crown{c: Vec3{1.5, 1.5, 3.8}, r: Vec3{1.45, 1.45, 2.1}, leaf: s.id(leaf), seed: len(name)})
	}
	tree("tree", "leaves")
	tree("tree-pink", "pink")
	s.newPrefab("streetlamp", "town", 1, 1, 4).fill(0, 0, 0, 0, 0, 2, "lamp-pole").put(0, 0, 3, "lamp-head")

	// a cottage, front toward +y, with a porch row in front
	h := s.newPrefab("house", "town", 5, 6, 6)
	h.fill(0, 0, 0, 4, 4, 2, "white").fill(1, 1, 0, 3, 3, 2, "air").fill(0, 0, 0, 4, 4, 0, "planks").
		fill(0, 4, 0, 0, 4, 2, "log").fill(4, 4, 0, 4, 4, 2, "log").fill(0, 0, 0, 0, 0, 2, "log").fill(4, 0, 0, 4, 0, 2, "log").
		put(2, 4, 0, facing("door", 0)).
		put(1, 4, 1, facing("window-cream", 0)).put(3, 4, 1, facing("window-cream", 0)).
		put(4, 2, 1, facing("window-cream", 1)).put(0, 2, 1, facing("window-cream", 3)).
		put(1, 5, 0, facing("flower-box", 2)).put(3, 5, 0, facing("flower-box", 2)).put(4, 5, 0, facing("mailbox", 0))
	// gable roof along x
	h.fill(0, 0, 3, 4, 0, 3, facing("roof-stairs", 2)).fill(0, 4, 3, 4, 4, 3, facing("roof-stairs", 0)).
		fill(0, 1, 3, 4, 3, 3, "roof-red").fill(0, 1, 4, 4, 1, 4, facing("roof-stairs", 2)).
		fill(0, 3, 4, 4, 3, 4, facing("roof-stairs", 0)).fill(0, 2, 4, 4, 2, 4, "roof-red").fill(0, 2, 5, 4, 2, 5, "roof-slab").
		put(3, 1, 4, "brick").put(3, 1, 5, "brick")

	// a shop with an awning and a sign
	sh := s.newPrefab("shop", "town", 5, 6, 5)
	sh.fill(0, 0, 0, 4, 4, 2, "cream").fill(1, 1, 0, 3, 3, 2, "air").
		put(1, 4, 0, "window").put(3, 4, 0, "window").put(1, 4, 1, "window").put(3, 4, 1, "window").
		put(2, 4, 0, facing("door", 0)).fill(0, 0, 3, 4, 4, 3, "slab-concrete").
		fill(0, 5, 1, 4, 5, 1, facing("awning", 0)).put(2, 4, 3, facing("sign", 0)).
		put(0, 5, 0, "barrel").put(4, 5, 0, "crate")

	// a park corner: bench, lamp, bush, flowers
	s.newPrefab("park-corner", "town", 3, 3, 4).put(0, 0, 0, "bush").put(1, 0, 0, "flowers").put(0, 1, 0, "flowers").
		put(2, 1, 0, facing("bench", 0)).child("streetlamp", 2, 0, 0, 0)

	// a town block of two houses and a garden, nested prefabs
	tb := s.newPrefab("town-block", "town", 12, 9, 6)
	tb.child("house", 0, 2, 0, 0).child("shop", 6, 2, 0, 0).child("tree", 9, 0, 0, 0)
	for x := 0; x < 12; x++ {
		if x != 2 && x != 8 {
			tb.put(x, 8, 0, facing("fence", 0))
		}
	}
	tb.child("park-corner", 9, 5, 0, 0)

	// tower floors: one cell tall, windows facing out on every side
	floor := func(name, wall, lit string, seed int) {
		b := s.newPrefab(name, "city", 5, 5, 1)
		for i := range 5 {
			for side, c := range [][2]int{{i, 4}, {4, 4 - i}, {4 - i, 0}, {0, i}} {
				x, y := c[0], c[1]
				if (x == 0 || x == 4) && (y == 0 || y == 4) {
					b.put(x, y, 0, "concrete")
					continue
				}
				m := wall
				if hash(seed, i, side)%3 == 0 {
					m = lit
				}
				b.put(x, y, 0, m)
			}
		}
		b.fill(1, 1, 0, 3, 3, 0, "concrete")
	}
	for i := range 4 {
		floor(fmt.Sprintf("floor-glass-%d", i), "window", "lit-window", i+1)
		floor(fmt.Sprintf("floor-brick-%d", i), "dark-brick", "lit-window", i+11)
	}
	s.newPrefab("roof-kit", "city", 5, 5, 2).fill(0, 0, 0, 4, 4, 0, "concrete").
		put(1, 1, 1, "water-tank").put(3, 1, 1, "antenna").put(3, 3, 1, facing("ac-unit", 0)).put(1, 3, 1, facing("ac-unit", 1)).
		fill(0, 0, 1, 4, 0, 1, facing("railing", 2)).fill(0, 4, 1, 4, 4, 1, facing("railing", 0))
	lobby := s.newPrefab("lobby", "city", 5, 5, 1)
	lobby.fill(0, 0, 0, 4, 4, 0, "concrete").fill(1, 4, 0, 3, 4, 0, "glass").put(2, 4, 0, facing("door", 0)).
		fill(4, 1, 0, 4, 3, 0, "glass")
	for i, n := range []int{6, 9, 13, 17} {
		b := s.newPrefab(fmt.Sprintf("tower-%d", n), "city", 5, 5, n+3)
		b.child("lobby", 0, 0, 0, 0)
		for z := 1; z <= n; z++ {
			kind := "glass"
			if i == 0 {
				kind = "brick"
			}
			f := fmt.Sprintf("floor-%s-%d", kind, hash(n, z, 7)%4)
			b.child(f, 0, 0, z, 0)
		}
		b.child("roof-kit", 0, 0, n+1, 0)
	}
}

// RoomScene is a cutaway room full of furniture parts.
func RoomScene() *Scene { s := roomLegacy(); s.Upgrade(); return s }

func roomLegacy() *Scene {
	s := newLegacyScene(14, 12, 8)
	s.addLegacyPrefabs()
	s.fill(0, 0, 0, 13, 11, 0, "lightwood")
	s.fill(9, 1, 0, 13, 4, 0, "tile")
	// back walls: y=0 and x=0, open toward the viewer
	s.fill(0, 0, 1, 13, 0, 5, "cream")
	s.fill(0, 0, 1, 0, 11, 5, "mint")
	s.fill(0, 0, 1, 13, 0, 1, "lightwood")
	s.fill(0, 0, 1, 0, 11, 1, "lightwood")
	for _, x := range []int{2, 3, 10, 11} {
		s.put(x, 0, 3, "window-cream")
	}
	for _, y := range []int{6, 7} {
		s.put(0, y, 3, facing("window-cream", 1))
	}
	// bed
	s.put(2, 1, 1, "bed-head")
	s.put(3, 1, 1, "bed-head")
	s.put(2, 2, 1, "bed-foot")
	s.put(3, 2, 1, "bed-foot")
	s.put(1, 1, 1, "potted-plant")
	s.put(4, 1, 1, "desk-lamp")
	// shelves and pictures
	s.put(5, 1, 1, "bookshelf")
	s.put(6, 1, 1, "bookshelf")
	s.put(5, 1, 2, "bookshelf")
	s.put(6, 1, 2, "potted-plant")
	s.put(5, 1, 3, "picture")
	s.put(1, 4, 3, facing("picture", 1))
	s.put(1, 9, 3, facing("shelf-plants", 1))
	// desk
	s.put(8, 1, 1, "table")
	s.put(8, 1, 2, "desk-lamp")
	s.put(8, 2, 1, facing("chair", 2))
	// sofa corner and rug
	for y := 6; y <= 8; y++ {
		s.put(1, y, 1, facing("sofa", 1))
	}
	s.put(1, 5, 1, "floor-lamp")
	s.put(1, 10, 1, "potted-plant")
	for y := 6; y <= 8; y++ {
		for x := 3; x <= 5; x++ {
			s.put(x, y, 1, "carpet")
		}
	}
	s.put(4, 7, 1, "table")
	s.put(4, 7, 2, "cushion")
	s.put(7, 7, 1, facing("tv-on", 3))
	// kitchen
	s.put(10, 1, 1, "counter")
	s.put(11, 1, 1, "counter")
	s.put(9, 1, 1, "counter")
	s.put(12, 1, 1, "fridge")
	s.put(12, 1, 2, "fridge")
	s.put(10, 2, 1, "stool")
	s.put(11, 2, 1, "stool")
	s.put(9, 1, 2, "potted-plant")
	s.put(11, 3, 1, "table")
	s.put(11, 4, 1, facing("chair", 2))
	s.put(12, 3, 1, facing("chair", 3))
	s.put(13, 8, 1, "potted-plant")
	s.Lights = []PointLight{
		{Pos: V(7, 6, 5.5), Color: "#ffd9a8", Intensity: 3, Radius: 10, Size: 0.4},
	}
	s.Env = EnvPreset("day")
	s.Env.SunAzimuth, s.Env.SunElevation = 60, 48
	s.Camera = Camera{Focus: V(7, 6, 2), Zoom: 26}
	s.Defs = defaultDefs()
	s.Entities = []Entity{
		{Name: "hero", Sprite: "hero", Pos: V(6.5, 4.5, 1), Facing: 90, Silhouette: true},
		{Name: "slime", Sprite: "slime", Pos: V(9.5, 6.5, 1)},
	}
	return s
}

func defaultDefs() []SpriteDef {
	return []SpriteDef{
		{Name: "hero", Src: "builtin:hero", Layout: "rpgmaker", PPU: 12, FPS: 6},
		{Name: "slime", Src: "builtin:slime", Layout: "strip", FrameW: 16, FrameH: 16, PPU: 14, FPS: 5},
		{Name: "flame", Src: "builtin:flame", Layout: "gif", PPU: 14},
	}
}

// TownScene is a little town: roads, houses, shops, a park.
func TownScene() *Scene { s := townLegacy(); s.Upgrade(); return s }

func townLegacy() *Scene {
	const n = 40
	s := newLegacyScene(n, n, 14)
	s.addLegacyPrefabs()
	s.fill(0, 0, 0, n-1, n-1, 0, "grass")
	// a cross of roads with sidewalks
	road := func(c int) {
		s.fill(0, c-2, 0, n-1, c+2, 0, "concrete")
		s.fill(0, c-1, 0, n-1, c+1, 0, "asphalt")
		s.fill(0, c, 0, n-1, c, 0, "road-x")
		s.fill(c-2, 0, 0, c+2, n-1, 0, "concrete")
		s.fill(c-1, 0, 0, c+1, n-1, 0, "asphalt")
		s.fill(c, 0, 0, c, n-1, 0, "road-y")
		s.fill(c-1, c-1, 0, c+1, c+1, 0, "asphalt")
		s.fill(c-1, c-3, 0, c+1, c-3, 0, "crosswalk")
		s.fill(c-1, c+3, 0, c+1, c+3, 0, "crosswalk")
		s.fill(c-3, c-1, 0, c-3, c+1, 0, "crosswalk")
		s.fill(c+3, c-1, 0, c+3, c+1, 0, "crosswalk")
	}
	road(20)
	// blocks facing the roads
	s.place("town-block", 3, 8, 1, 0)
	s.place("town-block", 25, 8, 1, 0)
	s.place("town-block", 3, 23, 1, 2)
	// a park with a pond
	s.fill(26, 26, 0, 34, 33, 0, "grass")
	s.fill(28, 28, 0, 32, 31, 0, "water")
	s.fill(28, 28, 0, 28, 28, 0, "grass")
	for _, p := range [][3]int{{24, 24, 0}, {35, 26, 0}, {24, 33, 1}, {34, 34, 0}} {
		s.place("tree", p[0], p[1], 1, 0)
	}
	s.place("tree-pink", 31, 24, 1, 0)
	s.place("park-corner", 25, 29, 1, 1)
	for x := 26; x <= 34; x += 2 {
		s.put(x, 35, 1, "flowers")
	}
	s.put(33, 29, 1, facing("bench", 3))
	s.put(30, 33, 1, "campfire")
	s.put(34, 31, 1, "torch")
	s.put(34, 27, 1, "torch")
	s.put(26, 26, 1, facing("flag", 1))
	// lamps along the sidewalks
	for i := 4; i < n; i += 7 {
		if i > 14 && i < 26 {
			continue
		}
		s.place("streetlamp", i, 17, 1, 0)
		s.place("streetlamp", 17, i, 1, 0)
	}
	s.put(16, 16, 1, "hydrant")
	s.put(24, 17, 1, facing("vending", 0))
	s.put(23, 23, 1, "cone")
	s.Env = EnvPreset("day")
	s.Camera = Camera{Focus: V(20, 20, 2), Zoom: 11}
	s.Defs = defaultDefs()
	s.Entities = []Entity{
		{Name: "hero", Sprite: "hero", Pos: V(18.5, 24.5, 1), Facing: 90, Silhouette: true},
		{Name: "slime", Sprite: "slime", Pos: V(30.5, 27.0, 1)},
	}
	return s
}

// CityScene is a night city of towers on a grid of streets.
func CityScene() *Scene { s := cityLegacy(); s.Upgrade(); return s }

func cityLegacy() *Scene {
	const n = 48
	s := newLegacyScene(n, n, 24)
	s.addLegacyPrefabs()
	s.fill(0, 0, 0, n-1, n-1, 0, "asphalt")
	for _, c := range []int{1, 17, 33} {
		s.fill(0, c, 0, n-1, c, 0, "road-x")
		s.fill(c, 0, 0, c, n-1, 0, "road-y")
	}
	for _, c := range []int{1, 17, 33} {
		for _, d := range []int{1, 17, 33} {
			s.fill(c-1, d-1, 0, c+1, d+1, 0, "asphalt")
			s.fill(c+3, d-1, 0, c+3, d+1, 0, "crosswalk")
			s.fill(c-1, d+3, 0, c+1, d+3, 0, "crosswalk")
		}
	}
	towers := []string{"tower-6", "tower-9", "tower-13", "tower-17"}
	k := 0
	for by := range 3 {
		for bx := range 3 {
			x0, y0 := 3+bx*16, 3+by*16
			if x0+13 > n {
				continue
			}
			// sidewalk
			s.fill(x0, y0, 0, x0+12, y0+12, 0, "concrete")
			if bx == 1 && by == 2 {
				// a small park
				s.fill(x0+1, y0+1, 0, x0+11, y0+11, 0, "grass")
				s.place("tree", x0+2, y0+2, 1, 0)
				s.place("tree-pink", x0+7, y0+3, 1, 0)
				s.place("tree", x0+3, y0+7, 1, 0)
				s.put(x0+8, y0+9, 1, "bench")
				s.put(x0+6, y0+9, 1, "bench")
				s.put(x0+6, y0+6, 1, "fountain")
				s.place("streetlamp", x0+10, y0+10, 1, 0)
				continue
			}
			for q := range 4 {
				qx, qy := x0+1+(q%2)*6, y0+1+(q/2)*6
				if (q+bx+by)%4 == 3 {
					s.place("shop", qx, qy, 1, 0)
					continue
				}
				s.place(towers[(k*7+q*3)%4], qx, qy, 1, 0)
				k++
			}
			// street furniture on the sidewalk
			s.place("streetlamp", x0, y0+12, 1, 0)
			s.place("streetlamp", x0+12, y0, 1, 0)
			s.put(x0+6, y0+12, 1, facing("vending", 0))
			s.put(x0+12, y0+6, 1, "tree-pot")
			s.put(x0+5, y0+12, 1, "hydrant")
			s.put(x0+3, y0+12, 1, facing("neon-blink", 0))
		}
	}
	s.put(14, 15, 1, "cone")
	s.put(15, 15, 1, "cone")
	s.Env = EnvPreset("night")
	s.Camera = Camera{Focus: V(24, 24, 4), Zoom: 9}
	s.Defs = defaultDefs()
	s.Entities = []Entity{{Name: "hero", Sprite: "hero", Pos: V(17.5, 26.5, 1), Facing: 90, Silhouette: true}}
	return s
}
