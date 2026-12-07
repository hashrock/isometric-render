package engine

// The library: materials beyond the original blocks, and sample parts made
// of them. Every new scene starts with all of it in its palette.

// moreMaterials follow the original sixteen blocks.
func moreMaterials() []BlockType {
	return []BlockType{
		{Name: "glass", Color: "#9fd0e6", Pattern: "glass", Noise: 0.02, Gloss: 0.35},
		{Name: "metal", Color: "#59606e", Pattern: "plain", Noise: 0.03},
		{Name: "concrete", Color: "#c9c5bd", Pattern: "plain", Noise: 0.04},
		{Name: "asphalt", Color: "#55585f", Pattern: "plain", Noise: 0.06},
		{Name: "road-x", Color: "#55585f", Pattern: "linex", Noise: 0.06},
		{Name: "road-y", Color: "#55585f", Pattern: "liney", Noise: 0.06},
		{Name: "crosswalk", Color: "#55585f", Pattern: "zebra", Noise: 0.05},
		{Name: "red", Color: "#d9534f", Pattern: "plain", Noise: 0.03},
		{Name: "yellow", Color: "#f4c542", Pattern: "plain", Noise: 0.03},
		{Name: "teal", Color: "#3fb0a8", Pattern: "fabric", Noise: 0.06},
		{Name: "navy", Color: "#2e3f6e", Pattern: "plain", Noise: 0.03},
		{Name: "cream", Color: "#f4e7d0", Pattern: "plain", Noise: 0.02},
		{Name: "darkwood", Color: "#6e4b33", Pattern: "planks", Noise: 0.05},
		{Name: "fabric", Color: "#f5b0c2", Pattern: "fabric", Noise: 0.06},
		{Name: "lightwood", Color: "#e4c597", Pattern: "planks", Noise: 0.05},
		{Name: "black", Color: "#2b2c31", Pattern: "plain", Noise: 0.02},
		{Name: "terracotta", Color: "#c9714b", Pattern: "plain", Noise: 0.05},
		{Name: "plant", Color: "#5fae52", Pattern: "leaves", Noise: 0.2},
		{Name: "bulb", Color: "#fff0c8", Pattern: "plain", Emit: 4, Radius: 7},
		{Name: "lit-window", Color: "#ffd58a", Pattern: "glass", Emit: 1.4, Radius: -1},
		{Name: "neon-pink", Color: "#ff5fa2", Pattern: "plain", Emit: 3, Radius: 5},
		{Name: "neon-cyan", Color: "#4fe3ff", Pattern: "plain", Emit: 3, Radius: 5},
		{Name: "tile", Color: "#ebe5d9", Pattern: "tile", Noise: 0.02},
		{Name: "rug", Color: "#7f9ee0", Pattern: "fabric", Noise: 0.05},
		{Name: "dark-brick", Color: "#7d4b3d", Pattern: "brick", Noise: 0.06},
		{Name: "roof-red", Color: "#b9553e", Pattern: "shingle", Noise: 0.05},
		{Name: "mint", Color: "#b4e3d2", Pattern: "plain", Noise: 0.02},
		{Name: "lavender", Color: "#cdbbe9", Pattern: "plain", Noise: 0.02},
		{Name: "paper", Color: "#fbf7ee", Pattern: "plain", Noise: 0.01},
		{Name: "window", Color: "#8fb8d8", Pattern: "glass", Noise: 0.02, Gloss: 0.3},
		{Name: "flame", Color: "#ff8a2b", Pattern: "plain", Emit: 4, Radius: 7},
		{Name: "flame-tip", Color: "#ffd24a", Pattern: "plain", Emit: 5, Radius: -1},
		{Name: "screen-blue", Color: "#6fa8ff", Pattern: "plain", Emit: 1.4, Radius: -1},
		{Name: "screen-pink", Color: "#ff8fc8", Pattern: "plain", Emit: 1.4, Radius: -1},
	}
}

// pb builds the sub-voxels of a part.
type pb struct{ v []uint8 }

func newPB() *pb { return &pb{make([]uint8, legacySub*legacySub*legacySub)} }

// pbScale is how many sub-voxels one unit of box and set spans: the
// library is drawn on a 4×4×4 grid, refined with fbox and fset.
const pbScale = legacySub / 4

// box fills the cells x0..x1, y0..y1, z0..z1 (inclusive) of the 4×4×4
// grid.
func (b *pb) box(x0, y0, z0, x1, y1, z1 int, m uint8) *pb {
	k := pbScale
	return b.fbox(x0*k, y0*k, z0*k, x1*k+k-1, y1*k+k-1, z1*k+k-1, m)
}

// fset fills one sub-voxel.
func (b *pb) fset(x, y, z int, m uint8) *pb { return b.fbox(x, y, z, x, y, z, m) }

// fbox fills sub-voxels x0..x1, y0..y1, z0..z1 (inclusive).
func (b *pb) fbox(x0, y0, z0, x1, y1, z1 int, m uint8) *pb {
	for z := z0; z <= z1; z++ {
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				if x >= 0 && y >= 0 && z >= 0 && x < legacySub && y < legacySub && z < legacySub {
					b.v[legacyIndex(x, y, z)] = m
				}
			}
		}
	}
	return b
}

func (b *pb) set(x, y, z int, m uint8) *pb { return b.box(x, y, z, x, y, z, m) }

// partDef is a sample part: whether it gets turned variants, and its group.
type partDef struct {
	name, tags string
	turn       bool
	b          *pb
	frames     []*pb // more frames, for animated parts
	fps        float64
}

// libraryParts returns the sample parts, built from the materials of pal.
// Parts that face a way (front toward +Y) come with turned variants.
func libraryParts(pal []BlockType) []BlockType {
	m := func(name string) uint8 {
		for i, b := range pal {
			if b.Name == name {
				return uint8(i)
			}
		}
		panic("library: no material " + name)
	}
	var (
		planks, stone, wood, lwood = m("planks"), m("stone"), m("darkwood"), m("lightwood")
		white, fabric, teal, navy  = m("white"), m("fabric"), m("teal"), m("navy")
		red, yellow, black, metal  = m("red"), m("yellow"), m("black"), m("metal")
		terra, plant, bulb, paper  = m("terracotta"), m("plant"), m("bulb"), m("paper")
		rug, concrete, glass, pink = m("rug"), m("concrete"), m("window"), m("pink")
		cream, brick, roof, leaves = m("cream"), m("brick"), m("roof-red"), m("leaves")
		npink, ncyan, lit, mint    = m("neon-pink"), m("neon-cyan"), m("lit-window"), m("mint")
		lav, logb, grass           = m("lavender"), m("log"), m("grass")
	)
	_ = grass
	var defs []partDef
	add := func(name, tags string, turn bool, b *pb) {
		defs = append(defs, partDef{name: name, tags: tags, turn: turn, b: b})
	}
	anim := func(name, tags string, turn bool, fps float64, frames ...*pb) {
		defs = append(defs, partDef{name: name, tags: tags, turn: turn, b: frames[0], frames: frames[1:], fps: fps})
	}

	// ---- basics: slabs, stairs, posts
	add("slab-planks", "basic", false, newPB().box(0, 0, 0, 3, 3, 1, planks))
	add("slab-stone", "basic", false, newPB().box(0, 0, 0, 3, 3, 1, stone))
	add("slab-concrete", "basic", false, newPB().box(0, 0, 0, 3, 3, 1, concrete))
	add("top-slab-planks", "basic", false, newPB().box(0, 0, 2, 3, 3, 3, planks))
	add("stairs-planks", "basic", true, newPB().box(0, 0, 0, 3, 3, 1, planks).box(0, 0, 2, 3, 1, 3, planks))
	add("stairs-stone", "basic", true, newPB().box(0, 0, 0, 3, 3, 1, stone).box(0, 0, 2, 3, 1, 3, stone))
	add("roof-stairs", "basic", true, newPB().box(0, 0, 0, 3, 3, 1, roof).box(0, 0, 2, 3, 1, 3, roof))
	add("roof-slab", "basic", false, newPB().box(0, 0, 0, 3, 3, 1, roof))
	add("pillar", "basic", false, newPB().box(1, 1, 0, 2, 2, 3, white))
	add("log-post", "basic", false, newPB().box(1, 1, 0, 2, 2, 3, logb))

	// ---- room
	add("table", "room", false, newPB().box(0, 0, 3, 3, 3, 3, lwood).
		set(0, 0, 0, lwood).set(0, 0, 1, lwood).set(0, 0, 2, lwood).
		set(3, 0, 0, lwood).set(3, 0, 1, lwood).set(3, 0, 2, lwood).
		set(0, 3, 0, lwood).set(0, 3, 1, lwood).set(0, 3, 2, lwood).
		set(3, 3, 0, lwood).set(3, 3, 1, lwood).set(3, 3, 2, lwood))
	add("chair", "room", true, newPB().
		set(0, 0, 0, wood).set(3, 0, 0, wood).set(0, 3, 0, wood).set(3, 3, 0, wood).
		box(0, 0, 1, 3, 3, 1, fabric).box(0, 0, 2, 3, 0, 3, wood))
	add("stool", "room", false, newPB().set(1, 1, 0, wood).set(2, 2, 0, wood).set(1, 2, 0, wood).set(2, 1, 0, wood).box(0, 0, 1, 3, 3, 1, red))
	add("bed-head", "room", true, newPB().box(0, 0, 0, 3, 3, 0, wood).box(0, 1, 1, 3, 3, 1, paper).
		box(0, 0, 0, 3, 0, 3, wood).box(0, 1, 2, 3, 1, 2, white).box(0, 2, 2, 3, 3, 2, fabric))
	add("bed-foot", "room", true, newPB().box(0, 0, 0, 3, 3, 0, wood).box(0, 0, 1, 3, 2, 1, paper).
		box(0, 0, 2, 3, 2, 2, fabric).box(0, 3, 0, 3, 3, 2, wood))
	bs := newPB().box(0, 0, 0, 0, 3, 3, wood).box(3, 0, 0, 3, 3, 3, wood).box(0, 0, 0, 3, 0, 3, wood).
		box(0, 0, 0, 3, 3, 0, wood).box(0, 0, 2, 3, 3, 2, wood)
	for i, c := range []uint8{red, teal, yellow, navy} {
		if i < 2 {
			bs.box(1+i, 1, 1, 1+i, 2, 1, c)
		}
		bs.box(1+i%2, 1, 3, 1+i%2, 1+i/2, 3, c)
	}
	add("bookshelf", "room", true, bs)
	add("sofa", "room", true, newPB().box(0, 0, 0, 3, 3, 0, teal).box(0, 1, 1, 3, 3, 1, teal).
		box(0, 0, 1, 3, 0, 2, teal).set(0, 1, 2, teal).set(3, 1, 2, teal).box(1, 1, 2, 2, 1, 2, fabric))
	add("potted-plant", "room", false, newPB().box(1, 1, 0, 2, 2, 1, terra).box(1, 1, 2, 2, 2, 3, plant).
		box(0, 1, 2, 3, 2, 2, plant).box(1, 0, 2, 2, 3, 2, plant))
	add("floor-lamp", "room", false, newPB().box(1, 1, 0, 2, 2, 0, metal).set(1, 1, 1, metal).set(1, 1, 2, metal).
		box(1, 1, 3, 2, 2, 3, bulb))
	add("tv", "room", true, newPB().box(1, 1, 0, 2, 2, 0, black).box(0, 1, 1, 3, 1, 3, black).box(0, 2, 1, 3, 2, 3, navy))
	add("carpet", "room", false, newPB().box(0, 0, 0, 3, 3, 0, rug))
	add("carpet-pink", "room", false, newPB().box(0, 0, 0, 3, 3, 0, pink))
	add("counter", "room", true, newPB().box(0, 0, 0, 3, 3, 2, lwood).box(0, 0, 3, 3, 3, 3, white).set(1, 3, 1, metal).set(2, 3, 1, metal))
	add("fridge", "room", true, newPB().box(0, 0, 0, 3, 3, 3, white).set(3, 3, 2, metal).set(3, 3, 1, metal))
	add("picture", "room", true, newPB().box(0, 0, 1, 3, 0, 3, wood).box(1, 0, 2, 2, 0, 2, mint).set(1, 0, 2, lav))
	add("window-cream", "room", true, newPB().box(0, 0, 0, 3, 3, 3, cream).box(0, 0, 1, 3, 3, 2, 0).box(0, 1, 1, 3, 1, 2, glass).
		box(0, 2, 0, 3, 3, 0, white).set(0, 1, 1, white).set(0, 1, 2, white))
	add("door", "room", true, newPB().box(0, 1, 0, 3, 2, 3, wood).set(3, 3, 1, yellow))
	add("shelf-plants", "room", true, newPB().box(0, 0, 2, 3, 1, 2, lwood).set(0, 0, 3, plant).set(2, 0, 3, terra).set(3, 1, 3, plant))
	add("cushion", "room", false, newPB().box(1, 1, 0, 2, 2, 0, fabric))
	add("desk-lamp", "room", false, newPB().box(1, 1, 0, 2, 2, 0, metal).set(1, 1, 1, metal).box(1, 1, 2, 2, 2, 2, bulb))

	// ---- town
	add("fence", "town", true, newPB().box(0, 1, 0, 0, 2, 3, wood).box(1, 1, 1, 3, 1, 1, wood).box(1, 1, 3, 3, 1, 3, wood))
	add("fence-post", "town", false, newPB().box(1, 1, 0, 2, 2, 3, wood))
	add("railing", "town", true, newPB().box(0, 1, 0, 0, 1, 2, metal).box(0, 1, 3, 3, 1, 3, metal).set(2, 1, 1, metal).set(2, 1, 2, metal))
	add("lamp-pole", "town", false, newPB().box(1, 1, 0, 1, 1, 3, metal).box(1, 1, 0, 2, 2, 0, metal))
	add("lamp-head", "town", false, newPB().box(1, 1, 0, 1, 1, 1, metal).box(0, 0, 3, 3, 3, 3, black).box(1, 1, 2, 2, 2, 2, bulb))
	add("bench", "town", true, newPB().set(0, 1, 0, black).set(3, 1, 0, black).set(0, 2, 0, black).set(3, 2, 0, black).
		box(0, 1, 1, 3, 3, 1, lwood).box(0, 0, 2, 3, 0, 3, lwood))
	add("mailbox", "town", true, newPB().box(1, 1, 0, 2, 2, 1, red).box(0, 1, 2, 3, 2, 3, red).box(1, 3, 3, 2, 3, 3, black))
	add("barrel", "town", false, newPB().box(1, 0, 0, 2, 3, 3, wood).box(0, 1, 0, 3, 2, 3, wood).box(0, 1, 1, 3, 2, 1, metal).box(1, 0, 1, 2, 3, 1, metal))
	add("crate", "town", false, newPB().box(0, 0, 0, 3, 3, 3, lwood).box(1, 3, 1, 2, 3, 2, wood).box(3, 1, 1, 3, 2, 2, wood))
	add("flower-box", "town", true, newPB().box(0, 2, 0, 3, 3, 0, terra).set(0, 3, 1, pink).set(1, 2, 1, plant).set(2, 3, 1, yellow).set(3, 2, 1, red))
	add("awning", "town", true, newPB().box(0, 0, 3, 0, 1, 3, red).box(1, 0, 3, 1, 1, 3, white).box(2, 0, 3, 2, 1, 3, red).box(3, 0, 3, 3, 1, 3, white).
		box(0, 2, 2, 0, 3, 2, red).box(1, 2, 2, 1, 3, 2, white).box(2, 2, 2, 2, 3, 2, red).box(3, 2, 2, 3, 3, 2, white))
	add("bush", "town", false, newPB().box(0, 0, 0, 3, 3, 1, leaves).box(1, 0, 2, 2, 3, 2, leaves).box(0, 1, 2, 3, 2, 2, leaves))
	add("flowers", "town", false, newPB().set(0, 0, 0, pink).set(2, 1, 0, yellow).set(1, 3, 0, red).set(3, 2, 0, pink).set(1, 1, 0, m("plant")))
	add("sign", "town", true, newPB().box(1, 1, 0, 1, 1, 1, metal).box(0, 1, 2, 3, 1, 3, yellow).box(1, 2, 2, 2, 2, 3, black))

	// ---- city
	add("ac-unit", "city", true, newPB().box(0, 1, 0, 3, 3, 2, concrete).box(1, 3, 1, 2, 3, 1, black))
	add("water-tank", "city", false, newPB().set(0, 0, 0, metal).set(3, 0, 0, metal).set(0, 3, 0, metal).set(3, 3, 0, metal).
		box(1, 0, 1, 2, 3, 3, wood).box(0, 1, 1, 3, 2, 3, wood).box(0, 1, 2, 3, 2, 2, metal).box(1, 0, 2, 2, 3, 2, metal))
	add("antenna", "city", false, newPB().box(1, 1, 0, 1, 1, 3, metal).box(0, 1, 2, 2, 1, 2, metal).set(1, 1, 3, red))
	add("neon-sign", "city", true, newPB().box(0, 3, 1, 3, 3, 1, npink).box(0, 3, 3, 3, 3, 3, npink).box(0, 3, 2, 0, 3, 2, npink).box(3, 3, 2, 3, 3, 2, npink))
	add("neon-box", "city", true, newPB().box(0, 3, 0, 3, 3, 3, black).box(1, 3, 1, 2, 3, 2, ncyan))
	add("vending", "city", true, newPB().box(0, 0, 0, 3, 3, 3, red).box(0, 3, 2, 2, 3, 3, lit).set(3, 3, 1, black))
	add("balcony", "city", true, newPB().box(0, 0, 0, 3, 3, 0, concrete).box(0, 3, 1, 3, 3, 1, metal).box(0, 3, 2, 3, 3, 2, metal).
		set(0, 0, 1, plant).set(0, 1, 1, terra))
	add("glass-wall", "city", true, newPB().box(0, 0, 0, 3, 1, 3, glass).box(0, 0, 0, 3, 1, 0, concrete).box(0, 0, 0, 0, 1, 3, concrete))
	add("lit-wall", "city", true, newPB().box(0, 0, 0, 3, 1, 3, lit).box(0, 0, 0, 3, 1, 0, concrete).box(0, 0, 0, 0, 1, 3, concrete))
	add("brick-window", "city", true, newPB().box(0, 0, 0, 3, 3, 3, brick).box(1, 2, 1, 2, 3, 2, glass).box(0, 3, 0, 3, 3, 0, white))
	add("cone", "city", false, newPB().box(0, 0, 0, 3, 3, 0, black).box(1, 1, 1, 2, 2, 2, m("red")).set(1, 1, 3, white))
	add("hydrant", "city", false, newPB().box(1, 1, 0, 2, 2, 2, red).box(0, 1, 1, 3, 2, 1, red).set(1, 1, 3, red))
	add("tree-pot", "city", false, newPB().box(0, 0, 0, 3, 3, 1, concrete).box(1, 1, 1, 2, 2, 1, m("dirt")).box(1, 1, 2, 2, 2, 3, plant))

	// ---- trees: a slim trunk flaring at its roots
	bark := m("log")
	add("trunk", "nature", false, newPB().fbox(3, 3, 0, 4, 4, 7, bark).fbox(2, 3, 0, 5, 4, 1, bark).fbox(3, 2, 0, 4, 5, 1, bark).
		fbox(2, 2, 0, 5, 5, 0, bark))
	add("trunk-top", "nature", false, newPB().fbox(3, 3, 0, 4, 4, 7, bark).fbox(5, 3, 4, 6, 4, 5, bark).fset(7, 3, 6, bark).
		fbox(1, 4, 5, 2, 4, 6, bark).fset(0, 4, 7, bark))

	// ---- animated
	flame, tip, sb, sp, water := m("flame"), m("flame-tip"), m("screen-blue"), m("screen-pink"), m("water")
	logs := func() *pb {
		return newPB().box(0, 1, 0, 3, 1, 0, wood).box(1, 0, 0, 1, 3, 0, wood).box(2, 3, 0, 3, 3, 0, m("stone")).box(0, 0, 0, 0, 0, 0, m("stone"))
	}
	anim("campfire", "animated", false, 8,
		logs().box(1, 1, 1, 2, 2, 1, flame).set(1, 2, 2, flame).set(2, 1, 2, tip).set(1, 1, 3, tip),
		logs().box(1, 1, 1, 2, 2, 1, flame).set(2, 2, 2, flame).set(1, 1, 2, tip).set(2, 2, 3, tip),
		logs().box(1, 1, 1, 2, 2, 1, flame).set(1, 1, 2, flame).set(2, 2, 2, flame).set(2, 1, 3, tip))
	pole := func() *pb { return newPB().box(1, 1, 0, 1, 1, 2, wood) }
	anim("torch", "animated", false, 6,
		pole().set(1, 1, 3, flame).set(2, 1, 3, tip),
		pole().set(1, 1, 3, flame).set(1, 2, 3, tip),
		pole().set(1, 1, 3, tip))
	anim("neon-blink", "animated", true, 2,
		newPB().box(0, 3, 0, 3, 3, 3, black).box(1, 3, 1, 2, 3, 2, npink).set(0, 3, 3, npink).set(3, 3, 0, npink),
		newPB().box(0, 3, 0, 3, 3, 3, black).box(1, 3, 1, 2, 3, 2, ncyan))
	flagPole := func() *pb { return newPB().box(0, 1, 0, 0, 1, 3, metal) }
	anim("flag", "animated", true, 4,
		flagPole().box(1, 1, 2, 3, 1, 3, red).set(3, 2, 3, red),
		flagPole().box(1, 1, 2, 2, 1, 3, red).box(3, 2, 2, 3, 2, 3, red),
		flagPole().box(1, 1, 2, 1, 1, 3, red).box(2, 2, 2, 3, 2, 3, red))
	tvOn := func(c uint8) *pb {
		return newPB().box(1, 1, 0, 2, 2, 0, black).box(0, 1, 1, 3, 1, 3, black).box(0, 2, 1, 3, 2, 3, c)
	}
	anim("tv-on", "animated", true, 3, tvOn(sb), tvOn(sp), tvOn(m("screen-blue")).box(1, 2, 2, 2, 2, 2, sp))
	basin := func() *pb {
		return newPB().box(0, 0, 0, 3, 3, 0, stone).box(0, 0, 1, 3, 0, 1, stone).box(0, 3, 1, 3, 3, 1, stone).
			box(0, 0, 1, 0, 3, 1, stone).box(3, 0, 1, 3, 3, 1, stone).box(1, 1, 1, 2, 2, 1, water)
	}
	anim("fountain", "animated", false, 6,
		basin().set(1, 1, 2, water).set(2, 2, 2, water).set(1, 2, 3, water),
		basin().set(2, 1, 2, water).set(1, 2, 2, water).set(2, 2, 3, water),
		basin().set(1, 1, 2, water).set(2, 1, 3, water).set(1, 2, 2, water))

	var out []BlockType
	for _, d := range defs {
		pd := PartDef{Name: d.name, Tags: d.tags, Turn: d.turn, Sub: d.b.v, FPS: d.fps}
		for _, f := range d.frames {
			pd.More = append(pd.More, f.v)
		}
		out = append(out, pd.entries(pal)...)
	}
	return out
}
