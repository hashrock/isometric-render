package engine

import "math"

// VillageScene is a small lakeside village at dusk, built at the current
// scale: cottages along a stone path by a pond, one of them open like a
// dollhouse to show its furnished rooms, a market corner, a garden, a
// campfire and a dock. It shows the one-cell furniture and prop parts and
// the animated parts beside the library's prefabs.
func VillageScene() *Scene {
	const W, D, H = 56, 54, 26
	const G = 3 // ground: cells 0..G-1 are earth, things stand at z = G
	const T = G + 1
	s := NewScene(W, D, H)
	s.AddLibraryPrefabs()

	// --- terrain: a height and a top material per column
	hgt := make([]int, W*D)
	top := make([]string, W*D)
	at := func(x, y int) int { return x + y*W }
	for y := range D {
		for x := range W {
			h, t := G, "grass"
			if y < 21 {
				h = T // the back row stands on a terrace
			}
			// a hill in the far corner, another behind house B, a ridge
			// along the back
			fx, fy := float64(x), float64(y)
			n := noise2(fx*0.25, fy*0.25, 7)
			if d := math.Hypot(fx/22, fy/15); d < 1 {
				h += int(math.Max(0, (1-d)*7+n-0.6))
			}
			if d := math.Hypot((fx-W)/13, fy/9); d < 1 {
				h += int(math.Max(0, (1-d)*4+n-0.6))
			}
			if y < 5 {
				h = max(h, T+int(float64(5-y)/2+n*0.8))
			}
			hgt[at(x, y)], top[at(x, y)] = h, t
		}
	}
	// the pond: water one cell below the grass, a sandy beach around it
	pond := func(x, y int) float64 {
		fx, fy := float64(x), float64(y)
		e := math.Hypot((fx-44)/9.5, (fy-40.5)/8.6)
		return e / (1 + 0.35*(noise2(fx*0.18, fy*0.18, 3)-0.5))
	}
	for y := range D {
		for x := range W {
			switch e := pond(x, y); {
			case e < 1 && x < W-1 && y < D-1:
				hgt[at(x, y)], top[at(x, y)] = 2, "water"
			case e < 1.14 && x < W-1 && y < D-1:
				hgt[at(x, y)], top[at(x, y)] = 2, "sand"
			case e < 1.32 && x < W-1 && y < D-1:
				hgt[at(x, y)], top[at(x, y)] = G, "sand"
			}
		}
	}
	flat := func(x0, y0, x1, y1, h int, t string) {
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				if x >= 0 && y >= 0 && x < W && y < D {
					hgt[at(x, y)] = h
					if t != "" {
						top[at(x, y)] = t
					}
				}
			}
		}
	}
	// the stone path: a winding line from the west edge to the dock, and
	// branches to the doors
	path := func(pts [][2]float64, r float64, main bool) {
		for i := 0; i+1 < len(pts); i++ {
			a, b := pts[i], pts[i+1]
			for y := range D {
				for x := range W {
					px, py := float64(x)+0.5, float64(y)+0.5
					dx, dy := b[0]-a[0], b[1]-a[1]
					k := math.Max(0, math.Min(1, ((px-a[0])*dx+(py-a[1])*dy)/(dx*dx+dy*dy)))
					dd := math.Hypot(px-a[0]-k*dx, py-a[1]-k*dy)
					if dd > r+0.6 {
						continue
					}
					if dd > r && hash(x, y, 11)%3 != 0 {
						continue
					}
					if top[at(x, y)] == "water" {
						continue
					}
					if main {
						hgt[at(x, y)] = G
					}
					if hash(x, y, 5)%9 == 0 {
						top[at(x, y)] = "dirt"
					} else {
						top[at(x, y)] = "stone"
					}
				}
			}
		}
	}
	// building plots
	flat(10, 7, 22, 20, T, "")  // house A
	flat(24, 7, 37, 20, T, "")  // shop
	flat(39, 5, 51, 19, T, "")  // house B
	flat(2, 29, 19, 42, G, "")  // the open cottage
	flat(2, 43, 21, 53, G, "")  // garden
	flat(21, 28, 31, 53, G, "") // market and campfire
	path([][2]float64{{0, 25}, {9, 25.5}, {20, 24}, {27, 24.5}, {33, 27}, {35, 33}, {35.5, 38.5}}, 1.4, true)
	path([][2]float64{{17, 24}, {17, 20}}, 0.9, false)                       // to house A
	path([][2]float64{{31, 24.5}, {31, 20}}, 0.9, false)                     // to the shop
	path([][2]float64{{31, 25}, {44, 22}, {44.5, 18}}, 0.9, false)           // to house B
	path([][2]float64{{20, 26}, {20, 36}, {18, 36.5}}, 0.9, false)           // to the cottage
	path([][2]float64{{10, 26}, {10, 31}}, 0.7, false)                       // the cottage's back door
	path([][2]float64{{22, 26}, {24, 31}, {26, 40}, {26.5, 43}}, 1.0, false) // through the market to the fire
	for y := range D {
		for x := range W {
			h, t := hgt[at(x, y)], top[at(x, y)]
			for z := range h - 1 {
				m := "dirt"
				if z < h-3 || (t == "stone" && z < h-2) {
					m = "stone"
				}
				if t == "sand" || t == "water" {
					m = "sand"
				}
				s.put(x, y, z, m)
			}
			s.put(x, y, h-1, t)
		}
	}
	ground := func(x, y int) int { return hgt[at(x, y)] }
	on := func(x, y int, name string) { s.put(x, y, ground(x, y), name) }
	place := func(name string, x, y, rot int) { s.place(name, x, y, ground(x, y), rot) }

	// --- houses along the back of the path, fronts toward +y
	place("house", 12, 9, 0)
	place("shop", 26, 9, 0)
	place("house", 40, 6, 0)
	// smoke from the chimneys (the house's brick chimney tops out at 6, 2, 11)
	s.put(12+6, 9+2, T+12, "chimney-smoke")
	s.put(40+6, 6+2, T+12, "chimney-smoke")
	// a postbox by house A, a birdhouse on house B's porch
	on(11, 20, facing("postbox", 0))
	on(40+0, 6+10, "houseplant")
	on(40+1, 6+11, facing("birdhouse", 0))
	// the shop front: a phone booth, bins, a vase
	on(24, 19, facing("phone-booth", 1))
	on(25, 20, "trash-bin")
	on(36, 20, "flower-vase")
	on(37, 21, facing("signpost", 0))

	// trees on the hill and at the edges, bushes between the houses
	for _, p := range [][3]int{{0, 0, 0}, {6, 3, 1}, {22, 0, 0}, {34, 0, 1}, {50, 0, 0}, {0, 10, 0}, {50, 12, 1}, {0, 44, 0}} {
		tr := "tree"
		if p[2] == 1 {
			tr = "tree-pink"
		}
		place(tr, p[0], p[1], 0)
	}
	for _, p := range [][2]int{{23, 14}, {8, 17}, {37, 10}, {52, 21}, {2, 21}, {12, 27}} {
		place("bush", p[0], p[1], 0)
	}
	for _, p := range [][2]int{{22, 20}, {38, 17}, {5, 22}, {48, 20}} {
		place("flowers", p[0], p[1], 0)
	}
	// the hill: rocks, toadstools, a stump, a pup tent
	for _, p := range [][2]int{{3, 8}, {16, 3}, {29, 4}, {44, 2}} {
		on(p[0], p[1], "mossy-rock")
	}
	for _, p := range [][2]int{{9, 9}, {10, 2}, {5, 15}, {27, 2}} {
		on(p[0], p[1], "toadstool")
	}
	on(13, 5, "stump")
	on(17, 6, facing("pup-tent", 0))
	on(18, 6, "lantern-flicker")

	// the path: streetlamps, a signpost and arrow at the west entrance
	for _, p := range [][2]int{{6, 23}, {19, 22}, {29, 27}, {36, 26}, {37, 36}} {
		place("streetlamp", p[0], p[1], 0)
	}
	on(2, 23, facing("signpost", 1))
	on(3, 23, facing("arrow-sign", 1))
	on(1, 27, "traffic-light@e")
	on(2, 27, "bollard")
	on(3, 27, facing("stop-sign", 1))
	place("fountain", 22, 20, 0)
	on(24, 22, "trash-bin")

	// --- the open cottage: back walls on the north and west, low walls
	// in front, no roof: a dollhouse to look into
	const cx0, cy0, cx1, cy1 = 3, 30, 18, 41
	fz := G + 1 // the floor's top: furniture stands here
	s.fill(cx0, cy0, G-1, cx1, cy1, G-1, "stone")
	s.fill(cx0, cy0, G, cx1, cy1, G, "planks")
	s.fill(cx0+1, cy0+6, G, cx0+7, cy1-1, G, "lightwood") // the living room
	s.fill(cx0+9, cy0+6, G, cx1-1, cy1-1, G, "tile")      // the bathroom
	s.fill(cx0+9, cy0+1, G, cx1-1, cy0+4, G, "tile")      // the kitchen
	// back walls
	s.fill(cx0, cy0, fz, cx1, cy0, fz+5, "cream")
	s.fill(cx0, cy0, fz, cx0, cy1, fz+5, "cream")
	s.fill(cx0, cy0, fz, cx1, cy0, fz, "darkwood")
	s.fill(cx0, cy0, fz, cx0, cy1, fz, "darkwood")
	s.fill(cx0, cy0, fz+5, cx1, cy0, fz+5, "log")
	s.fill(cx0, cy0, fz+5, cx0, cy1, fz+5, "log")
	s.fill(cx0, cy0, fz, cx0, cy0, fz+5, "log")
	s.fill(cx1, cy0, fz, cx1, cy0, fz+5, "log")
	s.fill(cx0, cy1, fz, cx0, cy1, fz+5, "log")
	// windows that glow from inside
	for _, x := range []int{5, 6, 12, 13} {
		s.fill(x, cy0, fz+2, x, cy0, fz+3, "lit-window")
	}
	for _, y := range []int{34, 35} {
		s.fill(cx0, y, fz+2, cx0, y, fz+3, "lit-window")
	}
	s.put(10, cy0, fz, "air") // the back door
	s.put(10, cy0, fz+1, "air")
	s.put(10, cy0, fz+2, "air")
	// low front walls with a doorway
	s.fill(cx0, cy1, fz, cx1, cy1, fz, "darkwood")
	s.fill(cx1, cy0, fz, cx1, cy1, fz, "darkwood")
	s.fill(cx1, 35, fz, cx1, 37, fz, "air")
	s.put(cx1, cy1, fz, "log")
	// partitions, low enough to see over
	s.fill(cx0+1, cy0+5, fz, cx0+4, cy0+5, fz, "lightwood")
	s.fill(cx0+8, cy0+1, fz, cx0+8, cy0+3, fz, "lightwood")
	s.fill(cx0+10, cy0+5, fz, cx1-1, cy0+5, fz, "lightwood")
	s.fill(cx0+8, cy0+7, fz, cx0+8, cy1-1, fz, "lightwood")
	// a beam across the top, a fan hanging from it
	s.fill(cx0+1, 35, fz+5, cx1, 35, fz+5, "log")
	s.put(7, 35, fz+4, "ceiling-fan")
	s.put(14, 35, fz+4, "ceiling-fan")

	// the bedroom (back left)
	s.put(4, 31, fz, "table-lamp")
	s.put(5, 31, fz, "single-bed")
	s.put(6, 31, fz, "single-bed")
	s.put(7, 31, fz, "side-table")
	s.put(7, 31, fz+1, facing("laptop", 0))
	s.put(9, 32, fz, facing("filing-cabinet", 1))
	s.put(8, 31, fz, facing("wardrobe", 0))
	s.put(10, 34, fz, "round-stool")
	s.put(4, 32, fz, facing("drawer-chest", 1))
	s.put(4, 33, fz, facing("bookcase", 1))
	s.put(4, 34, fz, "laundry-basket")
	s.put(6, 33, fz, "round-rug")
	s.put(7, 33, fz, "round-rug")
	s.put(8, 34, fz, "beanbag")
	s.put(5, cy0+1, fz+3, "wall-shelf")
	s.put(7, cy0+1, fz+2, "mirror")
	// the kitchen (back right)
	s.put(12, 31, fz, facing("mini-fridge", 0))
	s.put(12, 31, fz+1, facing("microwave", 0))
	s.put(13, 31, fz, facing("stove", 0))
	s.put(14, 31, fz, facing("kitchen-sink", 0))
	s.put(15, 31, fz, "lightwood")
	s.put(15, 31, fz+1, "clock")
	s.put(13, 31, fz+1, facing("kettle", 0))
	s.put(16, 31, fz, "lightwood")
	s.put(16, 31, fz+1, facing("bread-board", 0))
	s.put(17, 31, fz, facing("drawer-chest", 3))
	s.put(14, cy0+1, fz+3, "wall-shelf")
	s.put(15, 33, fz, "round-table")
	s.put(14, 33, fz, facing("small-chair", 1))
	s.put(16, 33, fz, facing("small-chair", 3))
	s.put(15, 34, fz, facing("small-chair", 2))
	s.put(15, 33, fz+1, "cake")
	s.put(13, 34, fz, "candle")
	s.put(17, 34, fz, "mug")
	// the living room (front left)
	s.put(4, 36, fz, facing("armchair", 1))
	s.put(4, 37, fz, facing("aquarium", 1))
	s.put(4, 38, fz, facing("armchair", 1))
	s.put(4, 39, fz, "standing-lamp")
	s.put(4, 40, fz, "houseplant")
	s.put(6, 37, fz, "round-rug")
	s.put(6, 38, fz, "round-rug")
	s.put(6, 37, fz, "round-table")
	s.put(6, 38, fz, "fishbowl")
	s.put(8, 36, fz, facing("bookcase", 2))
	s.put(5, 36, fz, "globe")
	s.put(8, 40, fz, facing("easel", 3))
	s.put(7, 40, fz, "gift-box")
	s.put(8, 36, fz+1, "clock")
	s.put(6, 36, fz, "book-stack")
	s.put(7, 36, fz, facing("writing-desk", 0))
	s.put(7, 37, fz, facing("office-chair", 2))
	s.put(7, 36, fz+1, facing("monitor", 0))
	// the bathroom (front right)
	s.put(13, 36, fz, facing("bathtub", 0))
	s.put(14, 36, fz, facing("bathtub", 0))
	s.put(16, 36, fz, facing("toilet", 0))
	s.put(12, 36, fz, facing("washbasin", 0))
	s.put(12, 38, fz, facing("washing-machine", 1))
	s.put(12, 39, fz, "laundry-basket")
	s.put(15, 36, fz, facing("towel-rack", 0))
	s.put(17, 40, fz, "cactus")
	s.put(14, 39, fz, "round-rug")
	s.put(16, 38, fz, "candle")
	// the porch and doorstep
	s.put(19, 36, G, "round-rug")
	s.put(19, 35, G, "lantern-flicker")
	s.put(cx1, 34, fz+1, "lantern-flicker")
	s.put(cx1, 38, fz+1, "lantern-flicker")
	s.put(cx0, cy1, fz+6, "lantern-flicker")
	s.put(cx1, cy1, fz+1, "candle")

	// --- the garden in front of the cottage
	for x := 4; x <= 17; x += 2 {
		if x == 10 {
			continue
		}
		s.put(x, 42, G, facing("tulip-planter", 0))
	}
	for y := 44; y <= 48; y++ {
		for x := 4; x <= 8; x++ {
			if y%2 == 0 {
				s.put(x, y, G-1, "dirt")
				s.put(x, y, G, "sprouts")
			}
		}
	}
	for _, p := range [][2]int{{11, 45}, {12, 46}, {13, 45}, {11, 47}, {13, 47}} {
		s.put(p[0], p[1], G-1, "dirt")
		s.put(p[0], p[1], G, "pumpkin")
	}
	s.put(12, 48, G, facing("garden-gnome", 0))
	s.put(10, 50, G, "pinwheel")
	s.put(15, 44, G, facing("birdhouse", 0))
	s.put(16, 48, G, "firefly-bush")
	s.put(4, 51, G, "firefly-bush")
	s.put(19, 44, G, "firefly-bush")
	s.put(7, 51, G, "toadstool")
	s.put(14, 51, G, "mossy-rock")
	s.put(18, 51, G, "stump")
	s.put(18, 50, G, "fruit-bowl")
	place("flowers", 15, 46, 0)
	place("bush", 2, 47, 0)
	// a low dry-stone wall along the front, with a gap for the gate
	for x := 2; x <= 20; x++ {
		if x == 10 || x == 11 {
			continue
		}
		if hash(x, 53, 3)%4 == 0 {
			s.put(x, 53, G, "mossy-rock")
		} else {
			s.put(x, 53, G, "stone")
		}
	}

	// --- the market corner: stalls under a parasol, sacks and crates
	for x := 23; x <= 26; x++ {
		s.put(x, 31, G, "lightwood")
		s.put(x, 32, G, "darkwood")
	}
	s.put(23, 31, G+1, facing("bread-board", 0))
	s.put(24, 31, G+1, "pizza")
	s.put(25, 31, G+1, "fruit-bowl")
	s.put(26, 31, G+1, "cake")
	s.put(23, 32, G+1, facing("onigiri", 0))
	s.put(24, 32, G+1, "ice-cream")
	s.put(25, 32, G+1, "mug")
	s.put(26, 32, G+1, "flower-vase")
	s.put(22, 30, G, "beach-parasol")
	s.put(27, 33, G, "beach-parasol")
	s.put(22, 33, G, "candle")
	s.place("crate", 28, 29, G, 0)
	s.put(29, 30, G+2, "cardboard-box")
	s.place("barrel", 30, 32, G, 0)
	for _, p := range [][2]int{{23, 35}, {24, 35}, {23, 36}, {29, 35}} {
		s.put(p[0], p[1], G, "sack")
	}
	s.put(25, 36, G, "cardboard-box")
	s.put(25, 36, G+1, "cardboard-box")
	s.put(26, 36, G, "cardboard-box")
	s.put(28, 36, G, "round-table")
	s.put(28, 36, G+1, "candle")
	s.put(27, 36, G, facing("small-chair", 1))
	s.put(29, 37, G, facing("small-chair", 2))
	s.put(30, 35, G, "lantern-flicker")
	s.put(21, 37, G, "pumpkin")
	s.put(22, 37, G, "pumpkin")

	// --- the campfire by the shore
	s.place("campfire", 24, 45, G, 0)
	s.put(27, 45, G, "cauldron")
	for _, p := range [][3]int{{23, 47, 0}, {26, 48, 0}, {22, 44, 1}, {27, 43, 3}} {
		s.put(p[0], p[1], G, "stump")
	}
	s.put(29, 49, G, facing("pup-tent", 3))
	s.put(30, 49, G, facing("pup-tent", 3))
	s.put(28, 51, G, "lantern-flicker")
	s.put(22, 50, G, "firefly-bush")
	s.put(31, 45, G, "firefly-bush")
	s.fill(22, 52, G, 25, 52, G, "log") // a pile of logs
	s.fill(23, 52, G+1, 24, 52, G+1, "log")
	s.place("torch", 30, 42, G, 0)
	s.put(25, 49, G, "mug")

	// --- the dock: planks over the water on log posts
	dz := 2 // the deck's cell: its top is level with the grass
	s.fill(34, 38, dz, 45, 39, dz, "planks")
	for _, x := range []int{37, 41, 45} {
		for _, y := range []int{38, 39} {
			s.fill(x, y, 0, x, y, dz-1, "log")
			s.put(x, y, dz+1, "log")
		}
	}
	s.put(44, 38, dz+2, "lantern-flicker")
	s.put(41, 39, dz+2, "candle")
	s.place("flag", 44, 40, 1, 0)
	s.put(39, 38, dz+1, "sack")
	s.put(38, 38, dz+1, "cardboard-box")
	wet := func(x, y int, name string) {
		if top[at(x, y)] == "water" {
			s.put(x, y, 1, name)
		}
	}
	wet(46, 38, "water-drip")
	wet(46, 39, "water-drip")
	wet(42, 40, "water-drip")
	wet(48, 47, "warning-beacon") // a buoy
	// a rowboat with a lantern
	s.fill(47, 42, 2, 48, 45, 2, "darkwood")
	s.fill(47, 43, 2, 48, 44, 2, "lightwood")
	s.put(47, 43, 3, "lantern-flicker")
	s.put(48, 44, 3, "sack")
	wet(49, 45, "water-drip")
	// the east shore: a painter's easel, a bench and a parasol
	place("bush", 53, 35, 0)
	s.place("bench", 50, 31, G, 2)
	on(48, 28, facing("easel", 2))
	on(48, 27, facing("small-chair", 2))
	on(51, 27, "beach-parasol")
	on(52, 27, facing("armchair", 3))
	on(47, 25, "firefly-bush")
	on(53, 37, "firefly-bush")
	place("streetlamp", 45, 27, 0)
	s.put(33, 37, G, "bollard")
	s.put(33, 40, G, "bollard")
	s.put(34, 36, G, facing("arrow-sign", 1))
	// the front of the pond and the east shore: flowers, mushrooms,
	// fireflies
	grassy := func(x, y int) bool { return top[at(x, y)] == "grass" && ground(x, y) == G }
	for _, p := range [][2]int{{32, 51}, {41, 52}, {52, 47}, {53, 41}} {
		if grassy(p[0], p[1]) && grassy(p[0]+1, p[1]) && grassy(p[0], p[1]+1) && grassy(p[0]+1, p[1]+1) {
			place("flowers", p[0], p[1], 0)
		}
	}
	for _, p := range []struct {
		x, y int
		n    string
	}{{36, 52, "toadstool"}, {37, 52, "toadstool"}, {46, 52, "stump"}, {47, 52, "mug"}, {50, 50, "firefly-bush"},
		{53, 44, facing("birdhouse", 3)}, {54, 30, "pumpkin"}, {29, 52, "sprouts"}, {44, 53, "mossy-rock"}} {
		if grassy(p.x, p.y) {
			on(p.x, p.y, p.n)
		}
	}
	// reeds and rocks on the shore
	for _, p := range [][2]int{{36, 47}, {39, 51}, {52, 33}, {34, 44}} {
		if ground(p[0], p[1]) >= 2 && top[at(p[0], p[1])] != "water" {
			on(p[0], p[1], "mossy-rock")
		}
	}

	s.Env = EnvPreset("sunset")
	s.Env.SunAzimuth, s.Env.SunElevation = 215, 9
	s.Env.SunIntensity = 1.1
	s.Env.SkyIntensity = 0.42
	s.Env.Exposure = 1.15
	s.Env.Bloom = 0.7
	s.Camera = Camera{Focus: V(27, 26, 6), Zoom: 10.5}
	cat := s.AddCat()
	s.Entities = []Entity{{Name: "cat", Sprite: cat, Pos: V(25.5, 47.6, float64(G)), Facing: 200, Silhouette: true}}
	return s
}
