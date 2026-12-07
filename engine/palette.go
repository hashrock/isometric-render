package engine

import "math"

// TexSize is the side of a block face's procedural texture, in texels.
const TexSize = 8

// BlockType describes a kind of block. Index 0 of a palette is air.
type BlockType struct {
	Name    string  `json:"name"`
	Color   string  `json:"color"`             // base albedo, sRGB hex
	Top     string  `json:"top,omitempty"`     // albedo of the top face, if different
	Pattern string  `json:"pattern,omitempty"` // plain, grass, log, planks, brick, leaves, stone, sand, water, lamp
	Noise   float64 `json:"noise,omitempty"`   // per-texel brightness variation, 0..1
	Emit    float64 `json:"emit,omitempty"`    // emissive strength (HDR); >0 makes a light
	Radius  float64 `json:"radius,omitempty"`  // light radius of an emissive block, in blocks; < 0 glows without lighting
	Gloss   float64 `json:"gloss,omitempty"`   // sky reflection and sun glint on the top face, 0..1
	// Part, when set, makes the entry a part: Sub×Sub×Sub materials
	// (indices of plain entries, 0 empty), x fastest then y then z.
	Part []uint8 `json:"part,omitempty"`
	Tags string  `json:"tags,omitempty"` // a group for the palette UI
	// An animated part is several entries in a row, one per frame (each
	// frame Stride entries after the last, Stride being its count of
	// turned variants); every frame entry knows Frames, FPS and its Frame.
	Frames int     `json:"frames,omitempty"`
	FPS    float64 `json:"fps,omitempty"`
	Stride int     `json:"stride,omitempty"`
	Frame  int     `json:"frame,omitempty"`

	partMask   [Sub * Sub * Sub]uint8
	partPrefix [Sub * Sub * Sub]uint16
	partFaces  int

	tex [3][TexSize * TexSize]Vec3 // top, side, bottom; linear
	// relief (see voxel.go)
	id                int // its index in the palette
	relief            bool
	recess            [3][TexSize]uint8
	chip, bump, fluff float64
	round             float64 // radius, in voxels, the showing corners and edges round off
	emitColor         Vec3
}

// Face kinds of a texture.
const (
	texTop = iota
	texSide
	texBottom
)

// DefaultPalette is the built-in set of blocks, then the library's
// materials and sample parts.
func DefaultPalette() []BlockType {
	p := append(basePalette(), moreMaterials()...)
	return append(p, libraryParts(p)...)
}

func basePalette() []BlockType {
	return []BlockType{
		{Name: "air"},
		{Name: "grass", Color: "#8a5f3f", Top: "#79b851", Pattern: "grass", Noise: 0.12},
		{Name: "dirt", Color: "#8a5f3f", Pattern: "plain", Noise: 0.14},
		{Name: "stone", Color: "#8f929c", Pattern: "stone", Noise: 0.12},
		{Name: "sand", Color: "#e6d39f", Pattern: "plain", Noise: 0.07},
		{Name: "log", Color: "#6f4b2e", Top: "#b68b58", Pattern: "log", Noise: 0.08},
		{Name: "planks", Color: "#c39561", Pattern: "planks", Noise: 0.06},
		{Name: "leaves", Color: "#4e9c4a", Pattern: "leaves", Noise: 0.25},
		{Name: "brick", Color: "#b4573f", Pattern: "brick", Noise: 0.06},
		{Name: "water", Color: "#2f6fb8", Pattern: "water", Noise: 0.05, Gloss: 0.55},
		{Name: "snow", Color: "#f1f4f8", Pattern: "plain", Noise: 0.03},
		{Name: "lamp", Color: "#ffc874", Pattern: "lamp", Emit: 5, Radius: 9},
		{Name: "crystal", Color: "#74e4ff", Pattern: "lamp", Emit: 4, Radius: 7},
		{Name: "roof", Color: "#4a5672", Pattern: "planks", Noise: 0.05},
		{Name: "white", Color: "#e9e4da", Pattern: "plain", Noise: 0.02},
		{Name: "pink", Color: "#f2a7b8", Pattern: "leaves", Noise: 0.15},
	}
}

// PrepPalette builds the textures of every block type.
func PrepPalette(p []BlockType) {
	for i := range p {
		p[i].build(i)
		if len(p[i].Part) > 0 && len(p[i].Part) < Sub*Sub*Sub {
			p[i].Part = UpscalePart(p[i].Part)
		}
		if p[i].IsPart() {
			p[i].prepPart()
		}
	}
}

func (b *BlockType) build(seed int) {
	base := Hex(b.Color)
	top := base
	if b.Top != "" {
		top = Hex(b.Top)
	}
	b.emitColor = base.Mul(b.Emit)
	b.id = seed
	b.setRelief(seed)
	for kind := range 3 {
		for y := range TexSize {
			for x := range TexSize {
				b.tex[kind][y*TexSize+x] = b.texel(seed, kind, x, y, base, top)
			}
		}
	}
}

// texel computes one texel; y=0 is the top row of a side face.
func (b *BlockType) texel(seed, kind, x, y int, base, top Vec3) Vec3 {
	n := hashf(seed*7+kind, x, y)*2 - 1
	c := base
	if kind == texTop {
		c = top
	}
	shade := 1.0
	switch b.Pattern {
	case "grass":
		switch kind {
		case texTop:
		case texSide:
			// a green lip that hangs over the dirt, ragged
			lip := 2
			if hash(seed, x, 99)%3 == 0 {
				lip = 3
			}
			if y < lip {
				c = top.Mul(0.92)
			}
		}
	case "log":
		if kind == texSide {
			if x%3 == 0 {
				shade = 0.82
			}
		} else {
			dx, dy := float64(x)-3.5, float64(y)-3.5
			r := math.Sqrt(dx*dx + dy*dy)
			if r > 3.3 {
				c = base
			} else if int(r)%2 == 1 {
				shade = 0.85
			}
		}
	case "planks":
		if y%4 == 3 {
			shade = 0.78
		}
		if (x+(y/4)*4)%8 == 7 {
			shade = 0.85
		}
	case "brick":
		row := y / 2
		off := (row % 2) * 2
		if y%2 == 1 || (x+off)%4 == 3 {
			c = Hex("#d9cfc0")
			shade = 0.85
		}
	case "stone":
		if hash(seed, x/2, y/2)%5 == 0 {
			shade = 0.86
		}
	case "leaves":
		if hash(seed+kind, x, y)%4 == 0 {
			shade = 0.88
		}
	case "water":
		w := math.Sin(float64(x)*1.3+float64(y)*0.6) * 0.06
		shade = 1 + w
	case "glass":
		if x == 0 || y == 0 || x == TexSize-1 || y == TexSize-1 {
			shade = 0.8
		} else if x+y == 6 || x+y == 7 {
			shade = 1.18
		}
	case "tile":
		if x%4 == 3 || y%4 == 3 {
			shade = 0.86
		}
	case "fabric":
		if (x+y)%2 == 0 {
			shade = 0.95
		}
	case "shingle":
		if y%2 == 1 {
			shade = 0.8
		} else if (x+(y/2)*2)%4 == 3 {
			shade = 0.88
		}
	case "linex", "liney":
		if kind == texTop {
			a, l := x, y
			if b.Pattern == "liney" {
				a, l = y, x
			}
			if (l == 3 || l == 4) && a%8 >= 1 && a%8 <= 5 {
				c = Hex("#f3f1e8")
			}
		}
	case "zebra":
		if kind == texTop && (x/2)%2 == 0 && y > 0 && y < TexSize-1 {
			c = Hex("#f3f1e8")
		}
	case "lamp":
		dx, dy := float64(x)-3.5, float64(y)-3.5
		r := math.Max(math.Abs(dx), math.Abs(dy))
		if r > 3 {
			c = Hex("#5a4a3a")
		} else {
			shade = 1.1 - r*0.05
		}
	}
	// voxels show texels one by one, so the grain is half a texture's
	shade *= 1 + n*b.Noise*0.5
	return c.Mul(shade)
}

// Albedo samples a face texture of block type t at face uv in [0,1).
func (b *BlockType) Albedo(kind int, u, v float64) Vec3 {
	x := min(max(int(u*TexSize), 0), TexSize-1)
	y := min(max(int(v*TexSize), 0), TexSize-1)
	return b.tex[kind][y*TexSize+x]
}

// Emissive reports whether the block glows.
func (b *BlockType) Emissive() bool { return b.Emit > 0 }

// AvgAlbedo is the block's mean color, for bounce light.
func (b *BlockType) AvgAlbedo() Vec3 {
	var s Vec3
	for _, c := range b.tex[texSide] {
		s = s.Add(c)
	}
	return s.Mul(1.0 / float64(TexSize*TexSize))
}

// Swatch returns the mean top and side colors (linear), for UI previews.
func (b *BlockType) Swatch() (top, side Vec3) {
	for i := range TexSize * TexSize {
		top = top.Add(b.tex[texTop][i])
		side = side.Add(b.tex[texSide][i])
	}
	k := 1.0 / float64(TexSize*TexSize)
	return top.Mul(k), side.Mul(k)
}

// SRGB8 converts a linear color to 8-bit sRGB.
func SRGB8(c Vec3) (r, g, b uint8) { return toSRGB8(c.X), toSRGB8(c.Y), toSRGB8(c.Z) }

// Texel returns texel x, y of a face texture (0 top, 1 side, 2 bottom), linear.
func (b *BlockType) Texel(kind, x, y int) Vec3 { return b.tex[kind][y*TexSize+x] }
