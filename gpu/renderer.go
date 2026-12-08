// Package gpu draws isometric voxel scenes with a MyGo shader, on Metal,
// Direct3D 11, OpenGL or WebGL 2 (and MyGo's CPU renderer where there is
// no GPU). The light stays baked on the CPU (engine.Lightmap): soft sky
// occlusion, soft shadows, lamps and bounce; the GPU walks the grid for
// every pixel each frame, so turning, zooming and moving cost nothing.
package gpu

import (
	_ "embed"
	"image"
	"math"
	"runtime"
	"sort"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
	"github.com/hashrock/isometric-render/engine"
)

//go:embed voxel.kage
var source string

var voxelShader = shader.MustCompile(source)

const (
	maxShadows = 32
	maxRigs    = 4
	maxRigBox  = 64
	maxGlows   = 24
	maxBlocks  = 1 << 16
	atlasW     = 4096
)

// Renderer holds the textures of one bake.
type Renderer struct {
	bake              any // the bake the textures show, to tell when to upload
	vox, index, lm    *ui.Bitmap
	atlas             *ui.Bitmap
	hmapY             int // the atlas row where the column heights start
	top               int // the height above the highest solid cell
	cols, lmCols, lmN int
	size              [3]int
	world             *engine.World
	sources           []engine.LightSource
	values            map[string]any
}

// Upload builds the textures of a bake: its world, lightmap and lighter.
// key names the bake: nothing is done for the same key twice.
func (r *Renderer) Upload(key any, w *engine.World, lm *engine.Lightmap, L *engine.Lighter) {
	if r.bake == key && key != nil {
		return
	}
	r.bake, r.world = key, w
	r.size = [3]int{w.W, w.D, w.H}
	r.cols = max(1, min(w.H, 4096/w.W))
	rows := (w.H + r.cols - 1) / r.cols
	vox := image.NewRGBA(image.Rect(0, 0, w.W*r.cols, w.D*rows))
	idx := image.NewRGBA(vox.Bounds())
	parallel(w.H, func(z0, z1 int) {
		for z := z0; z < z1; z++ {
			ox, oy := (z%r.cols)*w.W, (z/r.cols)*w.D
			for y := range w.D {
				for x := range w.W {
					b := w.Get(x, y, z)
					o := vox.PixOffset(ox+x, oy+y)
					vox.Pix[o+3], idx.Pix[o+3] = 255, 255
					if b == 0 {
						continue
					}
					mask, base := 0, int32(-1)
					if c := (z*w.D+y)*w.W + x; lm.Sub != nil && lm.Sub[c] >= 0 {
						base = lm.Sub[c]
					}
					for f := range 6 {
						if i := lm.Index[((z*w.D+y)*w.W+x)*6+f]; i >= 0 {
							mask |= 1 << f
							if base < 0 {
								base = i
							}
						}
					}
					vox.Pix[o], vox.Pix[o+1], vox.Pix[o+2] = uint8(b), uint8(mask), uint8(b>>8)
					if base >= 0 {
						idx.Pix[o], idx.Pix[o+1], idx.Pix[o+2] = uint8(base), uint8(base>>8), uint8(base>>16)
					}
				}
			}
		}
	})
	// the lightmap: one (N+1)² tile per face
	r.lmN = lm.N
	n := lm.N + 1
	r.lmCols = 4096 / n
	lrows := max(1, (len(lm.Faces)+r.lmCols-1)/r.lmCols)
	lmi := image.NewRGBA(image.Rect(0, 0, r.lmCols*n, lrows*n))
	parallel(len(lm.Faces), func(f0, f1 int) {
		for fi := f0; fi < f1; fi++ {
			tx, ty := (fi%r.lmCols)*n, (fi/r.lmCols)*n
			for j := range n {
				for i := range n {
					c := lm.Data[fi*n*n+j*n+i]
					o := lmi.PixOffset(tx+i, ty+j)
					lmi.Pix[o], lmi.Pix[o+1], lmi.Pix[o+2], lmi.Pix[o+3] = encLight(c.X), encLight(c.Y), encLight(c.Z), 255
				}
			}
		}
	})
	r.vox, r.index, r.lm = ui.NewBitmap(vox), ui.NewBitmap(idx), ui.NewBitmap(lmi)
	r.buildAtlas(w)
	r.sources = nil
	if L != nil {
		r.sources = L.Sources()
	}
}

// encLUT is (y)^(1/2.2) at y = i/4095, for encLight.
var encLUT = func() (t [4096]uint8) {
	for i := range t {
		t[i] = uint8(min(math.Round(math.Pow(float64(i)/4095, 1/2.2)*255), 254))
	}
	return
}()

// encLight stores light x in a byte as the shader reads it back:
// (x/(1+x))^(1/2.2), from a table (a picture has millions of them).
func encLight(x float64) uint8 {
	y := x / (1 + x)
	if !(y > 0) {
		return 0
	}
	return encLUT[min(int(y*4095+0.5), 4095)]
}

// parallel runs fn over bands of 0..n on every CPU.
func parallel(n int, fn func(i0, i1 int)) {
	k := runtime.NumCPU() * 2
	band := max((n+k-1)/k, 1)
	var wg sync.WaitGroup
	for i := 0; i < n; i += band {
		wg.Add(1)
		go func(i0 int) {
			defer wg.Done()
			fn(i0, min(i0+band, n))
		}(i)
	}
	wg.Wait()
}

// buildAtlas packs block textures (rows of 24×8) and, below them, the
// height of each column (x fastest), for weather: what rain and snow hit.
func (r *Renderer) buildAtlas(w *engine.World) {
	nb := min(len(w.Palette), maxBlocks)
	r.hmapY = entryRows(nb)*8 + 1
	tops := engine.ColumnTops(w)
	r.top = 0
	for _, t := range tops {
		r.top = max(r.top, int(t))
	}
	h := r.hmapY + (len(tops)+atlasW-1)/atlasW
	img := image.NewRGBA(image.Rect(0, 0, atlasW, h))
	for i, t := range tops {
		o := img.PixOffset(i%atlasW, r.hmapY+i/atlasW)
		img.Pix[o], img.Pix[o+1], img.Pix[o+3] = uint8(t), uint8(t>>8), 255
	}
	for b := 1; b < nb; b++ {
		bt := &w.Palette[b]
		for kind := range 3 {
			for ty := range engine.TexSize {
				for tx := range engine.TexSize {
					cr, cg, cb := engine.SRGB8(bt.Texel(kind, tx, ty))
					o := entryOff(img, b, kind*8+tx, ty)
					img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = cr, cg, cb, 255
				}
			}
		}
	}
	// entry info and part sub-voxels beside the textures
	for b := 1; b < nb; b++ {
		bt := &w.Palette[b]
		o := entryOff(img, b, 24, 0)
		img.Pix[o] = uint8(min(math.Round(bt.Emit/8*255), 255))
		img.Pix[o+1] = uint8(math.Round(bt.Gloss * 255))
		img.Pix[o+3] = 255
		if !bt.IsPart() {
			// relief: how often voxels chip, drop on top, drop anywhere;
			// whether there is any; the sunken texels, a byte per row
			chip, bump, fluff, round, recess := bt.ReliefParams()
			o3 := entryOff(img, b, 27, 0)
			img.Pix[o3], img.Pix[o3+1], img.Pix[o3+2], img.Pix[o3+3] = unit8(chip), unit8(bump), unit8(fluff), 255
			if bt.Relief() {
				img.Pix[o3+4] = 255
			}
			img.Pix[o3+5] = unit8(round / 8)
			if bt.TopRel() {
				img.Pix[o3+6] = 255
			}
			img.Pix[o3+7] = 255
			for k := range 3 {
				for y := range engine.TexSize {
					i := k*engine.TexSize + y
					img.Pix[entryOff(img, b, 32+i/3, 0)+i%3] = recess[k][y]
				}
			}
			for i := range 8 {
				img.Pix[entryOff(img, b, 32+i, 0)+3] = 255
			}
			continue
		}
		// animation: frames, fps×8, stride; this frame's face offset
		o2 := entryOff(img, b, 25, 0)
		if bt.Frames > 1 {
			img.Pix[o2], img.Pix[o2+1], img.Pix[o2+2] = uint8(bt.Frames), uint8(min(math.Round(bt.FPS*8), 255)), uint8(bt.Stride)
			off := w.FrameFaceOffset(engine.ID(b))
			img.Pix[o2+4], img.Pix[o2+5] = uint8(off), uint8(off>>8)
		}
		img.Pix[o2+3], img.Pix[o2+7] = 255, 255
		img.Pix[o+2] = 255
		for s := range bt.Part {
			mask, prefix := bt.PartMask(s)
			o := entryOff(img, b, 32+s%128*2, s/128)
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = bt.Part[s], mask, uint8(prefix), 255
			img.Pix[o+4], img.Pix[o+7] = uint8(prefix>>8), 255
		}
	}
	r.atlas = ui.NewBitmap(img)
}

// Frame is what Draw needs besides the textures.
type Frame struct {
	Cam      engine.Camera // Zoom in device pixels per half tile
	Env      engine.Env
	Entities []engine.Entity
	Sprites  map[string]*engine.SpriteDef
	Lighter  *engine.Lighter // lights the characters; nil for white
	Time     float64
	Weather  engine.Weather
	Outline  float64
}

// Draw paints the scene into r of p.
func (r *Renderer) Draw(p *ui.Painter, box ui.Rect, f Frame) {
	if r.vox == nil {
		return
	}
	scale := float64(p.Scale())
	pw, ph := int(float64(box.W)*scale), int(float64(box.H)*scale)
	v := f.Cam.Bind(pw, ph)
	k := 1 / scale
	ex := [2]float64{v.Ex[0] * k, v.Ex[1] * k}
	ey := [2]float64{v.Ey[0] * k, v.Ey[1] * k}
	det := ex[0]*ey[1] - ey[0]*ex[1]
	inv := []float32{float32(ey[1] / det), float32(-ey[0] / det), float32(-ex[1] / det), float32(ex[0] / det)}
	S := f.Cam.Zoom * k // DIPs per half tile
	env := f.Env
	w := r.world

	// depth range of the world box, for haze
	dmin, dmax := math.Inf(1), math.Inf(-1)
	for i := range 8 {
		c := engine.V(float64(i&1*w.W), float64(i>>1&1*w.D), float64(i>>2&1*w.H))
		_, _, d := v.Project(c)
		dmin, dmax = math.Min(dmin, d), math.Max(dmax, d)
	}
	sun := env.SunDir()
	lin := func(hex string) []float32 {
		c := engine.Hex(hex)
		return []float32{float32(c.X), float32(c.Y), float32(c.Z)}
	}
	glossSky := engine.Hex(env.HorizonColor).Lerp(engine.Hex(env.SkyColor), 0.6).Mul(env.SkyIntensity * 1.1)
	glossSun := engine.Hex(env.SunColor).Mul(env.SunIntensity)
	glint := sun.Add(v.D).Norm()
	u := map[string]any{
		"Ex": []float32{float32(ex[0]), float32(ex[1])}, "Ey": []float32{float32(ey[0]), float32(ey[1])},
		"EzY": float32(v.Ez[1] * k), "Center": []float32{box.W / 2, box.H / 2}, "Inv": inv,
		"Focus": vec(f.Cam.Focus), "Dir": vec(v.D),
		"Size": []float32{float32(w.W), float32(w.D), float32(w.H)},
		"Cols": float32(r.cols), "LmN": float32(r.lmN), "LmCols": float32(r.lmCols),
		"BgTop": lin(env.BgTop), "BgBot": lin(env.BgBottom), "Exposure": float32(env.Exposure),
		"Fog": float32(env.Fog), "DepthMin": float32(dmin), "DepthMax": float32(dmax), "Outline": float32(f.Outline),
		"GlossSky": vec(glossSky), "GlossSun": vec(glossSun), "GlintDir": vec(glint),
		"ReflectDist": float32(engine.ReflectDist), "ReflectDim": float32(engine.ReflectDim), "ReflectFade": float32(engine.ReflectFade), "ReflectMax": float32(engine.ReflectMax),
		"SunLum": float32(math.Max(env.SunIntensity*math.Max(sun.Z, 0), 1e-3)), "Time": float32(f.Time),
		"EntryW": float32(entryW), "PerRow": float32(perRow),
	}
	ws := f.Weather.Setup(&v, w)
	u["Weather"] = []float32{float32(ws.Code), float32(ws.Amount), float32(ws.Top), float32(ws.Span)}
	u["WScale"] = float32(S)
	u["WFocus"] = float32(ws.FocusDepth)
	u["HMapY"] = float32(r.hmapY)
	u["TopZ"] = float32(r.top)
	ws.Light(env, r.sources)
	lp := make([]float32, engine.MaxDropLights*4)
	lc := make([]float32, engine.MaxDropLights*4)
	for i, l := range ws.Lamps {
		lp[i*4], lp[i*4+1], lp[i*4+2], lp[i*4+3] = float32(l.Pos.X), float32(l.Pos.Y), float32(l.Pos.Z), float32(l.Radius)
		lc[i*4], lc[i*4+1], lc[i*4+2] = float32(l.Color.X), float32(l.Color.Y), float32(l.Color.Z)
	}
	u["WAmbient"], u["NWLamp"], u["WLampPos"], u["WLampCol"] = vec(ws.Ambient), len(ws.Lamps), lp, lc
	r.characters(u, &v, f, k)
	r.glows(u, &v, k, S)
	voxelShader.Draw(p, box, shader.Options{Uniforms: u, Images: [4]*ui.Bitmap{r.vox, r.lm, r.index, r.atlas}})
}

func vec(c engine.Vec3) []float32 { return []float32{float32(c.X), float32(c.Y), float32(c.Z)} }

// characters places the voxel models of the entities, and their contact
// shadows.
func (r *Renderer) characters(u map[string]any, v *engine.View, f Frame, k float64) {
	type item struct {
		e *engine.Entity
		d float64
	}
	var items []item
	for i := range f.Entities {
		_, _, d := v.Project(f.Entities[i].Pos)
		items = append(items, item{&f.Entities[i], d})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].d < items[j].d })
	if len(items) > maxShadows {
		items = items[len(items)-maxShadows:] // keep the nearest
	}
	shadow := make([]float32, maxShadows*4)
	ns := 0
	var b0, b1, b2, b3 [maxRigBox * 4]float32
	var rrect, ralb [maxRigs * 4]float32
	var rlight [maxRigs * 6 * 4]float32
	nr, nb := 0, 0
	for _, it := range items {
		e := it.e
		d := f.Sprites[e.Sprite]
		rg := engine.RigOf(e, d, f.Lighter, f.Time)
		if rg == nil {
			continue
		}
		if e.Shadow == nil || *e.Shadow {
			scale := e.Scale
			if scale <= 0 {
				scale = 1
			}
			i := ns * 4
			shadow[i], shadow[i+1], shadow[i+2] = float32(e.Pos.X), float32(e.Pos.Y), float32(e.Pos.Z)
			shadow[i+3] = float32(math.Max(d.ShadowR(scale), 0.2))
			ns++
		}
		if nr >= maxRigs || nb+len(rg.Boxes) > maxRigBox {
			continue
		}
		x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		for _, bx := range rg.Boxes {
			j := nb * 4
			b0[j], b0[j+1], b0[j+2], b0[j+3] = float32(bx.C.X), float32(bx.C.Y), float32(bx.C.Z), float32(nr)
			for a, dst := range [3]*[maxRigBox * 4]float32{&b1, &b2, &b3} {
				h := [3]float64{bx.H.X, bx.H.Y, bx.H.Z}[a]
				dst[j], dst[j+1], dst[j+2], dst[j+3] = float32(bx.Ax[a].X), float32(bx.Ax[a].Y), float32(bx.Ax[a].Z), float32(h)
			}
			for _, c := range bx.Corners() {
				x, y, _ := v.Project(c)
				x0, y0, x1, y1 = math.Min(x0, x*k), math.Min(y0, y*k), math.Max(x1, x*k), math.Max(y1, y*k)
			}
			nb++
		}
		j := nr * 4
		rrect[j], rrect[j+1], rrect[j+2], rrect[j+3] = float32(x0-1), float32(y0-1), float32(x1+1), float32(y1+1)
		sil := float32(0)
		if e.Silhouette {
			sil = 1
		}
		ralb[j], ralb[j+1], ralb[j+2], ralb[j+3] = float32(rg.Alb.X), float32(rg.Alb.Y), float32(rg.Alb.Z), sil
		for q, l := range rg.Light {
			o := (nr*6 + q) * 4
			rlight[o], rlight[o+1], rlight[o+2] = float32(l.X), float32(l.Y), float32(l.Z)
		}
		nr++
	}
	u["NShadow"], u["Shadow"] = ns, shadow
	u["NRigBox"] = nb
	u["RigB0"], u["RigB1"], u["RigB2"], u["RigB3"] = b0[:], b1[:], b2[:], b3[:]
	u["RigRect"], u["RigAlb"], u["RigLight"] = rrect[:], ralb[:], rlight[:]
}

// glows adds a soft halo around the visible lights: the bloom of the CPU
// renderer, done as sprites of light.
func (r *Renderer) glows(u map[string]any, v *engine.View, k, S float64) {
	type g struct {
		x, y, rad float64
		c         engine.Vec3
		score     float64
	}
	var gs []g
	for _, s := range r.sources {
		// hidden from the viewer: no halo
		if hit, _, _, _ := r.world.Raycast(s.Pos, v.D, 1e9, s.Skip); hit {
			continue
		}
		x, y, _ := v.Project(s.Pos)
		x, y = x*k, y*k
		c := s.Color.Mul(0.06)
		gs = append(gs, g{x, y, 1.6 * engine.K * S, c, c.MaxComp()})
	}
	sort.Slice(gs, func(i, j int) bool { return gs[i].score > gs[j].score })
	pos := make([]float32, maxGlows*4)
	col := make([]float32, maxGlows*4)
	n := min(len(gs), maxGlows)
	for i := range n {
		pos[i*4], pos[i*4+1], pos[i*4+2] = float32(gs[i].x), float32(gs[i].y), float32(gs[i].rad)
		col[i*4], col[i*4+1], col[i*4+2] = float32(gs[i].c.X), float32(gs[i].c.Y), float32(gs[i].c.Z)
	}
	u["NGlow"], u["GlowPos"], u["GlowCol"] = n, pos, col
}

func unit8(v float64) uint8 { return uint8(min(max(math.Round(v*255), 0), 255)) }

// Palette entries sit in the atlas side by side, entryW texels wide and 8
// tall, perRow to a row: textures, info, then a part's voxels.
var (
	entryW = 32 + min(engine.Sub*engine.Sub*engine.Sub, 128)*2
	perRow = atlasW / entryW
)

func entryRows(n int) int { return (n + perRow - 1) / perRow }

// entryOff is the offset in img of texel x, y of palette entry b.
func entryOff(img *image.RGBA, b, x, y int) int {
	return img.PixOffset(b%perRow*entryW+x, b/perRow*8+y)
}
