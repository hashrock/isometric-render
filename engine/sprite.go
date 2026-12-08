package engine

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// SpriteDef declares a sprite asset of a scene.
//
// Layouts:
//   - "strip":    frames side by side (FrameW×FrameH each), played in a loop
//   - "grid":     frames in rows and columns, read row by row
//   - "rpgmaker": 3 columns × 4 rows (down, left, right, up), a walk cycle
//     1-0-1-2 when moving, column 1 when still — the RPG Maker character format
//   - "dir8":     8 rows, one per screen heading (row r faces r×45° on the
//     screen: 0 right, 90 down), of frames: standing, a walk cycle (Walk,
//     4 by default), then a jump (Jump: rising, at the top, coming down)
//   - "gif":      an animated GIF, its own frame delays
type SpriteDef struct {
	Name   string  `json:"name"`
	Src    string  `json:"src"`
	Layout string  `json:"layout"`
	FrameW int     `json:"frameW,omitempty"`
	FrameH int     `json:"frameH,omitempty"`
	FPS    float64 `json:"fps,omitempty"`
	PPU    float64 `json:"ppu,omitempty"` // art pixels per block height
	// FootY is how far above a frame's bottom the feet are, in art pixels:
	// for art whose ground footprint reaches nearer than the feet.
	FootY float64 `json:"footY,omitempty"`
	// Walk and Jump are how many frames a "dir8" sheet has for walking
	// (4 unless set) and jumping (rising, at the top, coming down; none
	// unless set), after its standing one.
	Walk int `json:"walk,omitempty"`
	Jump int `json:"jump,omitempty"`
	// BodyW is how wide the figure is, in art pixels, which sizes its
	// contact shadow: the frame's width unless set.
	BodyW float64 `json:"bodyW,omitempty"`
	// Voxel names a built-in voxel model ("cat") that the renderers draw
	// in the scene in place of the frames, which stay for icons.
	Voxel string `json:"voxel,omitempty"`
}

// ShadowR returns the radius of the contact shadow of a frame w art
// pixels wide, in cells, at the entity's scale.
func (d SpriteDef) ShadowR(w int, scale float64) float64 {
	bw := d.BodyW
	if bw <= 0 {
		bw = float64(w)
	}
	return 0.32 * scale * bw / d.PPU
}

// dir8 returns a "dir8" sheet's walking and jumping frame counts.
func (d SpriteDef) dir8() (walk, jump int) {
	walk = d.Walk
	if walk <= 0 {
		walk = 4
	}
	return walk, max(d.Jump, 0)
}

// Character reports whether the sprite is a character that walks: one
// with a frame for each heading.
func (d SpriteDef) Character() bool { return d.Layout == "rpgmaker" || d.Layout == "dir8" }

// Sprite is a loaded asset: its frames in linear premultiplied color.
type Sprite struct {
	Def    SpriteDef
	Frames []*SpriteFrame
	Delays []float64 // seconds per frame (gif)
	period float64
}

// SpriteFrame is one picture of a sprite.
type SpriteFrame struct {
	W, H int
	Pix  []Vec3    // linear, premultiplied
	A    []float64 // alpha
	Src  *image.RGBA
}

// LoadSprite reads the asset of def; relative paths are from dir.
func LoadSprite(def SpriteDef, dir string) (*Sprite, error) {
	if def.PPU <= 0 {
		def.PPU = 16.0 / Scale
	}
	if def.FPS <= 0 {
		def.FPS = 6
	}
	if def.Src == "builtin:cat" { // the sheet is made here: its frames are ours
		cd := catDef()
		def.Walk, def.Jump, def.FootY, def.FPS, def.BodyW, def.Voxel = cd.Walk, cd.Jump, cd.FootY, cd.FPS, cd.BodyW, cd.Voxel
	}
	var data []byte
	if b, ok := strings.CutPrefix(def.Src, "builtin:"); ok {
		var err error
		data, err = BuiltinAsset(b)
		if err != nil {
			return nil, err
		}
	} else {
		p := def.Src
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		var err error
		if data, err = os.ReadFile(p); err != nil {
			return nil, err
		}
	}
	s := &Sprite{Def: def}
	if def.Layout == "gif" || bytes.HasPrefix(data, []byte("GIF8")) {
		s.Def.Layout = "gif"
		g, err := gif.DecodeAll(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		canvas := image.NewRGBA(image.Rect(0, 0, g.Config.Width, g.Config.Height))
		for i, fr := range g.Image {
			prev := image.NewRGBA(canvas.Bounds())
			copy(prev.Pix, canvas.Pix)
			draw.Draw(canvas, fr.Bounds(), fr, fr.Bounds().Min, draw.Over)
			snap := image.NewRGBA(canvas.Bounds())
			copy(snap.Pix, canvas.Pix)
			s.Frames = append(s.Frames, newFrame(snap))
			d := 0.1
			if i < len(g.Delay) && g.Delay[i] > 0 {
				d = float64(g.Delay[i]) / 100
			}
			s.Delays = append(s.Delays, d)
			s.period += d
			if i < len(g.Disposal) {
				switch g.Disposal[i] {
				case gif.DisposalBackground:
					draw.Draw(canvas, fr.Bounds(), image.Transparent, image.Point{}, draw.Src)
				case gif.DisposalPrevious:
					copy(canvas.Pix, prev.Pix)
				}
			}
		}
		s.Def.FrameW, s.Def.FrameH = g.Config.Width, g.Config.Height
		return s, nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	cols, rows := 1, 1
	switch def.Layout {
	case "rpgmaker":
		cols, rows = 3, 4
	case "dir8":
		w, j := s.Def.dir8()
		cols, rows = 1+w+j, 8
	case "strip", "":
		if def.FrameW <= 0 {
			def.FrameW = b.Dy()
		}
		cols = b.Dx() / def.FrameW
	case "grid":
		if def.FrameW <= 0 || def.FrameH <= 0 {
			return nil, fmt.Errorf("sprite %s: grid needs frameW and frameH", def.Name)
		}
		cols, rows = b.Dx()/def.FrameW, b.Dy()/def.FrameH
	default:
		return nil, fmt.Errorf("sprite %s: unknown layout %q", def.Name, def.Layout)
	}
	fw, fh := b.Dx()/cols, b.Dy()/rows
	s.Def.FrameW, s.Def.FrameH = fw, fh
	for r := range rows {
		for c := range cols {
			sub := image.NewRGBA(image.Rect(0, 0, fw, fh))
			draw.Draw(sub, sub.Bounds(), img, b.Min.Add(image.Pt(c*fw, r*fh)), draw.Src)
			s.Frames = append(s.Frames, newFrame(sub))
		}
	}
	return s, nil
}

func newFrame(img *image.RGBA) *SpriteFrame {
	b := img.Bounds()
	f := &SpriteFrame{W: b.Dx(), H: b.Dy(), Src: img}
	f.Pix = make([]Vec3, f.W*f.H)
	f.A = make([]float64, f.W*f.H)
	for y := range f.H {
		for x := range f.W {
			p := img.Pix[y*img.Stride+x*4:]
			a := float64(p[3]) / 255
			f.A[y*f.W+x] = a
			if a > 0 {
				// image.RGBA is premultiplied in sRGB; un-premultiply, linearize, re-premultiply
				un := func(c uint8) float64 { return srgbToLinear(min(float64(c)/255/a, 1)) * a }
				f.Pix[y*f.W+x] = Vec3{un(p[0]), un(p[1]), un(p[2])}
			}
		}
	}
	return f
}

// Entity is a sprite placed in the world.
type Entity struct {
	Name   string  `json:"name"`
	Sprite string  `json:"sprite"`
	Pos    Vec3    `json:"pos"`    // feet, world units
	Facing float64 `json:"facing"` // world heading, degrees (0 = +X)
	Moving bool    `json:"moving,omitempty"`
	// Air is the vertical speed while off the ground (cells per second,
	// up positive), 0 on it: a jumping character shows its jump.
	Air    float64 `json:"-"`
	Scale  float64 `json:"scale,omitempty"`
	Phase  float64 `json:"phase,omitempty"` // animation time offset, seconds
	Shadow *bool   `json:"shadow,omitempty"`
	Glow   float64 `json:"glow,omitempty"` // self-illumination, for fire and the like
	// Silhouette shows the sprite through the blocks in front of it.
	Silhouette bool `json:"silhouette,omitempty"`
}

// FrameAt picks the picture of e at time t, seen through v.
func (s *Sprite) FrameAt(e *Entity, v *View, t float64) *SpriteFrame {
	t += e.Phase
	n := len(s.Frames)
	if n == 0 {
		return nil
	}
	switch s.Def.Layout {
	case "gif":
		tt := math.Mod(t, s.period)
		for i, d := range s.Delays {
			if tt < d {
				return s.Frames[i]
			}
			tt -= d
		}
		return s.Frames[n-1]
	case "rpgmaker":
		a := e.Facing * math.Pi / 180
		dx, dy := v.ScreenDir(math.Cos(a), math.Sin(a))
		dy *= 2  // undo the 2:1 squash
		row := 0 // down
		if math.Abs(dx) > math.Abs(dy)*1.0001 {
			if dx < 0 {
				row = 1
			} else {
				row = 2
			}
		} else if dy < 0 {
			row = 3
		}
		col := 1
		if e.Moving {
			col = [4]int{1, 0, 1, 2}[int(t*s.Def.FPS)%4]
		}
		return s.Frames[min(row*3+col, n-1)]
	case "dir8":
		a := e.Facing * math.Pi / 180
		dx, dy := v.ScreenDir(math.Cos(a), math.Sin(a))
		row := int(math.Round(math.Atan2(dy*2, dx)/(math.Pi/4))) & 7
		w, j := s.Def.dir8()
		col := 0
		switch {
		case e.Air != 0 && j > 0:
			// rising fast, near the top, or coming down
			k := 1
			if e.Air > 2.5*Scale {
				k = 0
			} else if e.Air < -2.5*Scale {
				k = 2
			}
			col = 1 + w + min(k*j/3, j-1)
		case e.Moving:
			col = 1 + int(t*s.Def.FPS)%w
		}
		return s.Frames[min(row*(1+w+j)+col, n-1)]
	}
	return s.Frames[int(t*s.Def.FPS)%n]
}

// Composite draws entities into dst (a copy of f.Img), lit by L, with depth
// tests against the blocks and soft contact shadows.
func Composite(dst *image.RGBA, f *Frame, L *Lighter, ents []Entity, sprites map[string]*Sprite, t float64) {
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
	S := v.Cam.Zoom
	exp := f.Env.Exposure
	toward := Vec3{v.D.X, v.D.Y, 0}.Norm()
	for _, it := range items {
		e := it.e
		sp := sprites[e.Sprite]
		if sp == nil {
			continue
		}
		fr := sp.FrameAt(e, v, t)
		if fr == nil {
			continue
		}
		scale := e.Scale
		if scale <= 0 {
			scale = 1
		}
		if e.Shadow == nil || *e.Shadow {
			blobShadow(dst, f, e.Pos, sp.Def.ShadowR(fr.W, scale))
		}
		if r := RigOf(e, sp, L, t); r != nil {
			drawRig(dst, f, r, e.Silhouette)
			continue
		}
		light := Vec3{1, 1, 1}
		if L != nil {
			light = L.At(e.Pos.Add(Vec3{0, 0, 0.7}).Add(toward.Mul(0.3)), toward, true)
		}
		light = light.Add(Vec3{e.Glow, e.Glow, e.Glow})
		px := K * S / sp.Def.PPU * scale // screen pixels per art pixel
		fx, fy, fd := v.Project(e.Pos)
		w, h := float64(fr.W)*px, float64(fr.H)*px
		bot := fy + sp.Def.FootY*px // the frame's bottom
		x0, y0 := int(math.Floor(fx-w/2)), int(math.Floor(bot-h))
		x1, y1 := int(math.Ceil(fx+w/2)), int(math.Ceil(bot))
		for y := max(y0, 0); y < min(y1, f.H); y++ {
			ay := int((float64(y) + 0.5 - (bot - h)) / px)
			if ay < 0 || ay >= fr.H {
				continue
			}
			hgt := (fy - float64(y) - 0.5) / (K * S) // world height above the feet
			if hgt < 0 {
				// below the feet on the screen: on the ground nearer the
				// viewer, where depth grows three times as fast
				hgt *= -3
			}
			sd := float32(fd + hgt*v.D.Z + 0.35)
			for x := max(x0, 0); x < min(x1, f.W); x++ {
				ax := int((float64(x) + 0.5 - (fx - w/2)) / px)
				if ax < 0 || ax >= fr.W {
					continue
				}
				a := fr.A[ay*fr.W+ax]
				if a <= 0 {
					continue
				}
				j := y*f.W + x
				if f.Depth[j] > sd {
					// hidden behind blocks: a faint silhouette keeps it findable
					if e.Silhouette && f.Depth[j] > sd+0.6 && a > 0.5 {
						p := dst.Pix[j*4:]
						p[0] = uint8(float64(p[0])*0.55 + 0.45*170)
						p[1] = uint8(float64(p[1])*0.55 + 0.45*205)
						p[2] = uint8(float64(p[2])*0.55 + 0.45*255)
					}
					continue
				}
				c := tonemap(fr.Pix[ay*fr.W+ax].Mul(1 / a).Hadamard(light).Mul(exp))
				p := dst.Pix[j*4:]
				mix := func(old uint8, nv float64) uint8 {
					return toSRGB8(srgbLUT[old]*(1-a) + nv*a)
				}
				p[0], p[1], p[2] = mix(p[0], c.X), mix(p[1], c.Y), mix(p[2], c.Z)
			}
		}
	}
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
