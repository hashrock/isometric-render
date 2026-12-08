package engine

import (
	"image"
	"math"
	"runtime"
	"sync"
)

// RenderOpts sets the output of Render.
type RenderOpts struct {
	W, H    int     // output size in pixels
	SSAA    int     // supersampling factor per axis (1 = none)
	Outline float64 // strength of the dark lines at silhouettes, 0..1
	Grid    float64 // strength of a faint grid on top faces, 0..1
	Time    float64 // seconds, for animated parts and weather
	Weather Weather
	Lights  []LightSource // lamps that light rain and snow (Lighter.Sources)
}

// Frame is a rendered image with the buffers that picking and drawing
// the cat need, all at output resolution.
type Frame struct {
	W, H            int
	Img             *image.RGBA
	Depth           []float32 // larger is nearer; -Inf where empty
	Face            []int32   // index into LM.Faces, or -1
	View            View
	LM              *Lightmap
	Env             Env
	BgTop, BgBottom Vec3
	// DepthMin and DepthMax are the depths of the farthest and nearest
	// blocks, which the haze spans.
	DepthMin, DepthMax float32
}

const noDepth = float32(-1e30)

// Render draws the world lit by lm, seen through cam.
func Render(w *World, lm *Lightmap, env Env, cam Camera, o RenderOpts) *Frame {
	ss := max(o.SSAA, 1)
	iw, ih := o.W*ss, o.H*ss
	icam := cam
	icam.Zoom *= float64(ss)
	view := icam.Bind(iw, ih)

	depth := make([]float32, iw*ih)
	face := make([]int32, iw*ih)
	hdr := make([]Vec3, iw*ih)
	for i := range depth {
		depth[i] = noDepth
		face[i] = -1
	}
	g := newGlossEnv(&env, &view)
	// every pixel traces its ray into the voxels
	far := float64(w.W + w.D + w.H)
	parallelRows(ih, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			for x := range iw {
				p, d := view.Ray(float64(x)+0.5, float64(y)+0.5)
				orig := p.Add(d.Mul(2 * far))
				h := w.TraceAt(orig, d.Mul(-1), 4*far, [3]int{-1, -1, -1}, o.Time)
				if !h.Hit {
					continue
				}
				pt := orig.Sub(d.Mul(h.T))
				_, _, dep := view.Project(pt)
				i := y*iw + x
				depth[i] = float32(dep)
				hdr[i], face[i] = shadeHit(w, lm, &g, h, pt, o.Grid, o.Weather, o.Time, view.D)
			}
		}
	})

	bgTop, bgBot := Hex(env.BgTop), Hex(env.BgBottom)
	// depth range for haze
	dmin, dmax := float32(math.Inf(1)), float32(math.Inf(-1))
	for _, d := range depth {
		if d != noDepth {
			dmin, dmax = min(dmin, d), max(dmax, d)
		}
	}
	ws := o.Weather.Setup(&view, w)
	ws.Light(env, o.Lights)
	S := view.Cam.Zoom
	parallelRows(ih, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			bg := bgTop.Lerp(bgBot, float64(y)/float64(ih))
			for x := range iw {
				i := y*iw + x
				var c Vec3
				hit := face[i] >= 0 || depth[i] != noDepth
				if !hit {
					c = bg.Mul(1 / max(env.Exposure, 1e-3))
				} else {
					c = hdr[i]
					if o.Outline > 0 {
						c = c.Mul(1 - o.Outline*0.5*silhouette(depth, iw, ih, x, y, ss))
					}
					if env.Fog > 0 && dmax > dmin {
						far := 1 - float64((depth[i]-dmin)/(dmax-dmin))
						c = c.Lerp(bg.Mul(1/max(env.Exposure, 1e-3)), env.Fog*far*far)
					}
				}
				if ws.Code != 0 {
					hd := math.Inf(-1)
					if hit {
						hd = float64(depth[i])
					}
					pf, _ := view.Ray(float64(x)+0.5, float64(y)+0.5)
					c = ws.Apply(c, hd, S, o.Time, env.Exposure, pf)
				}
				hdr[i] = c
			}
		}
	})
	if env.Bloom > 0 {
		bloom(hdr, iw, ih, env.Bloom*float64(ss), ss)
	}
	fr := &Frame{W: o.W, H: o.H, Img: image.NewRGBA(image.Rect(0, 0, o.W, o.H)),
		Depth: make([]float32, o.W*o.H), Face: make([]int32, o.W*o.H), LM: lm, Env: env, BgTop: bgTop, BgBottom: bgBot, DepthMin: dmin, DepthMax: dmax}
	fr.View = cam.Bind(o.W, o.H)
	exp := env.Exposure
	inv := 1 / float64(ss*ss)
	parallelRows(o.H, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			for x := range o.W {
				var sum Vec3
				best, bf := noDepth, int32(-1)
				for sy := range ss {
					for sx := range ss {
						i := (y*ss+sy)*iw + x*ss + sx
						sum = sum.Add(tonemap(hdr[i].Mul(exp)))
						if depth[i] > best {
							best, bf = depth[i], face[i]
						}
					}
				}
				sum = sum.Mul(inv)
				j := y*o.W + x
				fr.Depth[j], fr.Face[j] = best, bf
				p := fr.Img.Pix[j*4:]
				// ordered dither against banding in soft gradients
				dth := (bayer4[(y&3)*4+(x&3)] - 0.5) / 255
				p[0], p[1], p[2], p[3] = toSRGB8(sum.X+dth), toSRGB8(sum.Y+dth), toSRGB8(sum.Z+dth), 255
			}
		}
	})
	return fr
}

var bayer4 = [16]float64{0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5}

func init() {
	for i := range bayer4 {
		bayer4[i] = (bayer4[i] + 0.5) / 16
	}
}

// tonemap is a filmic curve (ACES fit) from HDR to display-linear [0,1].
func tonemap(c Vec3) Vec3 {
	f := func(x float64) float64 {
		const a, b, cc, d, e = 2.51, 0.03, 2.43, 0.59, 0.14
		return clamp01((x * (a*x + b)) / (x*(cc*x+d) + e))
	}
	return Vec3{f(c.X), f(c.Y), f(c.Z)}
}

// silhouette is how much pixel x, y lies at the near side of a depth edge.
func silhouette(depth []float32, w, h, x, y, ss int) float64 {
	d := depth[y*w+x]
	edge := 0.0
	r := ss
	for _, o := range [4][2]int{{r, 0}, {-r, 0}, {0, r}, {0, -r}} {
		nx, ny := x+o[0], y+o[1]
		if nx < 0 || ny < 0 || nx >= w || ny >= h {
			continue
		}
		nd := depth[ny*w+nx]
		if nd == noDepth || float64(d-nd) > 0.75 {
			edge = 1
		}
	}
	return edge
}

// borrowLight returns the light of the showing face, nearest to pt, of the
// cell beside cx, cy, cz across face f, dimmed: for a face lit by nothing
// of its own.
func borrowLight(w *World, lm *Lightmap, cx, cy, cz, f int, pt Vec3) (Vec3, int32) {
	st := FaceStep[f]
	nx, ny, nz := cx+st[0], cy+st[1], cz+st[2]
	if !w.In(nx, ny, nz) {
		return Vec3{}, -1
	}
	lp := pt.Sub(Vec3{float64(nx), float64(ny), float64(nz)})
	best, bd := -1, math.Inf(1)
	for g := range 6 {
		if lm.Index[w.idx(nx, ny, nz)*6+g] >= 0 {
			if d := planeDist(lp, g); d < bd {
				best, bd = g, d
			}
		}
	}
	if best < 0 {
		return Vec3{}, -1
	}
	fr := FaceRef{X: int16(nx), Y: int16(ny), Z: int16(nz), F: uint8(best)}
	u, v := fr.UVAt(pt)
	idx := lm.Index[w.idx(nx, ny, nz)*6+best]
	return lm.SampleFace(int(idx), u, v).Mul(0.6), idx
}

// shadeHit returns the color (linear, before exposure) of what a ray hit
// at pt, and the lightmap face it took its light from (-1 for none). With
// g nil (a hit seen in a reflection) glossy faces mirror nothing.
func shadeHit(w *World, lm *Lightmap, g *glossEnv, h Hit, pt Vec3, grid float64, wt Weather, t float64, vd Vec3) (Vec3, int32) {
	cx, cy, cz := h.Cell[0], h.Cell[1], h.Cell[2]
	m := &w.Palette[h.ID]
	var fx, fy, fz int
	if h.Sub >= 0 {
		sx, sy, sz := SubCoords(h.Sub)
		fx, fy, fz = cx*Sub+sx, cy*Sub+sy, cz*Sub+sz
	} else {
		q := pt.Sub(FaceNormal[h.VFace].Mul(1e-4)).Mul(Sub)
		fx, fy, fz = int(math.Floor(q.X)), int(math.Floor(q.Y)), int(math.Floor(q.Z))
	}
	cell := w.idx(cx, cy, cz)
	open := uint8(0x3f)
	if h.Sub < 0 || h.Relief {
		open = 0
		for f := range 6 {
			if lm.Index[cell*6+f] >= 0 {
				open |= 1 << f
			}
		}
	}
	alb := m.VoxelColor(fx, fy, fz, open)
	relief := h.Relief
	var light Vec3
	fi := int32(-1)
	var u, v float64
	if h.Sub >= 0 && !relief {
		fr := FaceRef{X: int16(cx), Y: int16(cy), Z: int16(cz), F: uint8(h.VFace), S: uint16(h.Sub + 1), K: uint8(h.K)}
		if idx := lm.FaceIndex(w, fr); idx >= 0 {
			u, v = fr.UVAt(pt)
			light, fi = lm.SampleFace(idx, u, v), int32(idx)
		}
	} else {
		f := h.Face
		fr := FaceRef{X: int16(cx), Y: int16(cy), Z: int16(cz), F: uint8(f)}
		u, v = fr.UVAt(pt)
		if idx := lm.Index[cell*6+f]; idx >= 0 {
			light, fi = lm.SampleFace(int(idx), u, v), idx
		} else {
			// a face with no light of its own, seen through a neighbor's
			// carved voxels: the neighbor's light, dimmer
			light, fi = borrowLight(w, lm, cx, cy, cz, h.VFace, pt)
		}
		if relief && fi >= 0 && lm.Index[cell*6+f] >= 0 {
			if h.VFace == f {
				// the floor of a groove: as deep as it sinks, darker
				d := planeDist(pt.Sub(Vec3{float64(cx), float64(cy), float64(cz)}), f)
				light = light.Mul(min(max(1-1.6*d, 0.55), 1))
			} else {
				light = light.Mul(0.7) // a groove's wall
			}
		}
	}
	if m.Emissive() {
		return alb.Mul(m.Emit), fi
	}
	if wt.Code() != 0 {
		alb = wt.Surface(alb, h.VFace == FacePZ, w.Height(cx, cy) == cz+1, pt, t, vd)
	}
	c := alb.Hadamard(light)
	if h.VFace == FacePZ {
		if m.Gloss > 0 && g != nil {
			c = c.Mul(1 - 0.4*m.Gloss).Add(gloss(w, lm, g, light, pt, t, vd).Mul(m.Gloss * 0.6))
		}
		if grid > 0 && (h.Sub < 0 || relief) && min(u, v, 1-u, 1-v) < 0.04 {
			c = c.Mul(1 - grid*0.25)
		}
	}
	return c, fi
}

// parallelRows runs fn over bands of rows on every CPU.
func parallelRows(h int, fn func(y0, y1 int)) {
	n := runtime.NumCPU() * 2
	band := (h + n - 1) / n
	var wg sync.WaitGroup
	for y := 0; y < h; y += band {
		wg.Add(1)
		go func(y0 int) {
			defer wg.Done()
			fn(y0, min(y0+band, h))
		}(y)
	}
	wg.Wait()
}

// bloom adds a soft glow around the parts brighter than white.
func bloom(hdr []Vec3, w, h int, strength float64, ss int) {
	// downsample the bright part by 4
	const k = 4
	bw, bh := (w+k-1)/k, (h+k-1)/k
	b := make([]Vec3, bw*bh)
	for y := range h {
		for x := range w {
			c := hdr[y*w+x]
			l := max(c.MaxComp()-1.6, 0)
			if l > 0 {
				i := (y/k)*bw + x/k
				b[i] = b[i].Add(c.Mul(l / c.MaxComp() / (k * k)))
			}
		}
	}
	tmp := make([]Vec3, len(b))
	radius := 6 * ss
	for range 2 {
		boxBlur(b, tmp, bw, bh, radius)
	}
	parallelRows(h, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			fy := (float64(y)+0.5)/k - 0.5
			for x := range w {
				fx := (float64(x)+0.5)/k - 0.5
				hdr[y*w+x] = hdr[y*w+x].Add(sampleBilinear(b, bw, bh, fx, fy).Mul(strength))
			}
		}
	})
}

func sampleBilinear(b []Vec3, w, h int, fx, fy float64) Vec3 {
	x0, y0 := int(math.Floor(fx)), int(math.Floor(fy))
	tx, ty := fx-float64(x0), fy-float64(y0)
	at := func(x, y int) Vec3 {
		x, y = min(max(x, 0), w-1), min(max(y, 0), h-1)
		return b[y*w+x]
	}
	return at(x0, y0).Lerp(at(x0+1, y0), tx).Lerp(at(x0, y0+1).Lerp(at(x0+1, y0+1), tx), ty)
}

func boxBlur(b, tmp []Vec3, w, h, r int) {
	n := float64(2*r + 1)
	for y := range h {
		var acc Vec3
		for x := -r; x <= r; x++ {
			acc = acc.Add(b[y*w+min(max(x, 0), w-1)])
		}
		for x := range w {
			tmp[y*w+x] = acc.Mul(1 / n)
			acc = acc.Add(b[y*w+min(x+r+1, w-1)]).Sub(b[y*w+max(x-r, 0)])
		}
	}
	for x := range w {
		var acc Vec3
		for y := -r; y <= r; y++ {
			acc = acc.Add(tmp[min(max(y, 0), h-1)*w+x])
		}
		for y := range h {
			b[y*w+x] = acc.Mul(1 / n)
			acc = acc.Add(tmp[min(y+r+1, h-1)*w+x]).Sub(tmp[max(y-r, 0)*w+x])
		}
	}
}

// Pick returns the face under output pixel x, y.
func (f *Frame) Pick(x, y int) (FaceRef, bool) {
	if x < 0 || y < 0 || x >= f.W || y >= f.H {
		return FaceRef{}, false
	}
	i := f.Face[y*f.W+x]
	if i < 0 {
		return FaceRef{}, false
	}
	return f.LM.Faces[i], true
}

// glossEnv is what a glossy top face reflects: the sky above the viewer's
// line of sight and a glint of the sun.
type glossEnv struct {
	sky, sun Vec3
	glintDir Vec3
	sunLum   float64
}

func newGlossEnv(env *Env, v *View) glossEnv {
	sunDir := env.SunDir()
	g := glossEnv{
		sky: Hex(env.HorizonColor).Lerp(Hex(env.SkyColor), 0.6).Mul(env.SkyIntensity * 1.1),
		sun: Hex(env.SunColor).Mul(env.SunIntensity),
	}
	// half vector between the sun and the viewer, for a Blinn glint
	g.glintDir = sunDir.Add(v.D).Norm()
	g.sunLum = max(env.SunIntensity*max(sunDir.Z, 0), 1e-3)
	return g
}

// ReflectDist is how far a glossy face's reflection reaches, in cells,
// and ReflectDim how much of what it mirrors comes back: water swallows
// some, so it reads as water rather than a mirror.
const (
	ReflectDist = 56
	ReflectDim  = 0.8
	// ReflectFade is how far, in cells, what is mirrored has faded about
	// two thirds into the sky: near the water it is clear, further up soft
	ReflectFade = 12.0
	// ReflectMax is about the brightest a mirrored thing gets
	ReflectMax = 1.2
)

// ripple returns the normal of a glossy top face at p: tilted by crossing
// waves, smooth from point to point, swaying with time.
func ripple(p Vec3, t float64) Vec3 {
	nx := 0.02*math.Sin(p.Y*4.1+p.X*1.3+t*1.7) + 0.008*math.Sin(p.X*7.3-p.Y*2.9+t*2.3)
	ny := 0.02*math.Sin(p.X*3.7-p.Y*1.1+t*1.3) + 0.008*math.Sin(p.Y*6.7+p.X*3.1-t*2.1)
	return Vec3{nx, ny, 1}.Norm()
}

// gloss returns the reflected light at a glossy top face at pt: what the
// mirrored line of sight meets, darkened as water swallows some of it, or
// where it escapes, the sky plus a sun glint where the face is sunlit
// (judged from its baked light).
func gloss(w *World, lm *Lightmap, g *glossEnv, light, pt Vec3, t float64, vd Vec3) Vec3 {
	n := ripple(pt, t)
	d := vd.Mul(-1)
	r := d.Sub(n.Mul(2 * d.Dot(n)))
	o := Vec3{pt.X, pt.Y, pt.Z + 1e-3}
	lit := clamp01((light.X + light.Y + light.Z) / 3 / g.sunLum)
	spec := math.Pow(max(n.Dot(g.glintDir), 0), 400) * 2.5 * lit
	sky := g.sky.Mul(0.4 + 0.6*lit).Add(g.sun.Mul(spec))
	if h := w.TraceAt(o, r, ReflectDist, [3]int{-1, -1, -1}, t); h.Hit && h.VFace >= 0 {
		c, _ := shadeHit(w, lm, nil, h, o.Add(r.Mul(h.T)), 0, Weather{}, t, vd)
		// what is mirrored fades into the sky with its distance, and a
		// bright bulb mirrors as a soft glow rather than a hard spark
		c = Vec3{c.X / (1 + c.X/ReflectMax), c.Y / (1 + c.Y/ReflectMax), c.Z / (1 + c.Z/ReflectMax)}
		return sky.Lerp(c.Mul(ReflectDim), math.Exp(-h.T/ReflectFade))
	}
	return sky
}
