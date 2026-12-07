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
}

// Frame is a rendered image with the buffers that picking and sprite
// compositing need, all at output resolution.
type Frame struct {
	W, H            int
	Img             *image.RGBA
	Depth           []float32 // larger is nearer; -Inf where empty
	Face            []int32   // index into LM.Faces, or -1
	View            View
	LM              *Lightmap
	Env             Env
	BgTop, BgBottom Vec3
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
	uv := make([]float32, iw*ih*2)
	for i := range depth {
		depth[i] = noDepth
		face[i] = -1
	}
	rasterize(w, lm, &view, iw, ih, depth, face, uv, o.Time)

	hdr := make([]Vec3, iw*ih)
	bgTop, bgBot := Hex(env.BgTop), Hex(env.BgBottom)
	// depth range for haze
	dmin, dmax := float32(math.Inf(1)), float32(math.Inf(-1))
	for _, d := range depth {
		if d != noDepth {
			dmin, dmax = min(dmin, d), max(dmax, d)
		}
	}
	g := newGlossEnv(&env, &view)
	ws := o.Weather.Setup(&view, w)
	S := view.Cam.Zoom
	parallelRows(ih, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			bg := bgTop.Lerp(bgBot, float64(y)/float64(ih))
			for x := range iw {
				i := y*iw + x
				fi := face[i]
				if fi < 0 {
					hdr[i] = bg.Mul(1 / max(env.Exposure, 1e-3))
					if ws.Code != 0 {
						hdr[i] = ws.Apply(hdr[i], (float64(x)+0.5-float64(iw)/2)/S, (float64(y)+0.5-float64(ih)/2)/S, math.Inf(-1), S, o.Time, env.Exposure)
					}
					continue
				}
				fr := lm.Faces[fi]
				u, v := float64(uv[2*i]), float64(uv[2*i+1])
				bx, by, f := int(fr.X), int(fr.Y), int(fr.F)
				bt := &w.Palette[w.Material(fr)]
				tu, tv := fr.TexUV(u, v)
				alb := bt.Albedo(faceTexKind(f), tu, tv)
				var c Vec3
				if bt.Emissive() {
					c = alb.Mul(bt.Emit)
				} else {
					light := lm.SampleFace(int(fi), u, v)
					c = alb.Hadamard(light)
					if bt.Gloss > 0 && f == FacePZ {
						c = c.Mul(1 - 0.4*bt.Gloss).Add(gloss(&g, light, tu, tv, bx, by).Mul(bt.Gloss * 0.6))
					}
				}
				if o.Grid > 0 && f == FacePZ && fr.S == 0 {
					e := min(u, v, 1-u, 1-v)
					if e < 0.04 {
						c = c.Mul(1 - o.Grid*0.25)
					}
				}
				if o.Outline > 0 {
					c = c.Mul(1 - o.Outline*0.5*silhouette(depth, iw, ih, x, y, ss))
				}
				if env.Fog > 0 && dmax > dmin {
					far := 1 - float64((depth[i]-dmin)/(dmax-dmin))
					c = c.Lerp(bg.Mul(1/max(env.Exposure, 1e-3)), env.Fog*far*far)
				}
				if ws.Code != 0 {
					c = ws.Apply(c, (float64(x)+0.5-float64(iw)/2)/S, (float64(y)+0.5-float64(ih)/2)/S, float64(depth[i]), S, o.Time, env.Exposure)
				}
				hdr[i] = c
			}
		}
	})
	if env.Bloom > 0 {
		bloom(hdr, iw, ih, env.Bloom*float64(ss), ss)
	}
	fr := &Frame{W: o.W, H: o.H, Img: image.NewRGBA(image.Rect(0, 0, o.W, o.H)),
		Depth: make([]float32, o.W*o.H), Face: make([]int32, o.W*o.H), LM: lm, Env: env, BgTop: bgTop, BgBottom: bgBot}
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

// rasterize fills the depth, face and uv buffers with every visible face.
func rasterize(w *World, lm *Lightmap, v *View, iw, ih int, depth []float32, face []int32, uv []float32, t float64) {
	type quad struct {
		ox, oy, ax, ay, bx, by float64
		d0, da, db             float64
		i00, i01, i10, i11     float64 // inverse of [A B]
		minX, minY, maxX, maxY int
		fi                     int32
	}
	quads := make([]quad, 0, len(lm.Faces)/2)
	for fi, fr := range lm.Faces {
		f := int(fr.F)
		if FaceNormal[f].Dot(v.D) <= 1e-6 || (fr.S > 0 && w.subHidden(fr)) {
			continue
		}
		if fr.S > 0 && int(fr.K) != w.FrameAt(w.Get(int(fr.X), int(fr.Y), int(fr.Z)), t) {
			continue // another frame of an animated part
		}
		ox, oy, d0 := v.Project(fr.Point(0, 0))
		ux, uy, du := v.Project(fr.Point(1, 0))
		vx, vy, dv := v.Project(fr.Point(0, 1))
		q := quad{ox: ox, oy: oy, ax: ux - ox, ay: uy - oy, bx: vx - ox, by: vy - oy, d0: d0, da: du - d0, db: dv - d0, fi: int32(fi)}
		det := q.ax*q.by - q.bx*q.ay
		if math.Abs(det) < 1e-9 {
			continue
		}
		q.i00, q.i01, q.i10, q.i11 = q.by/det, -q.bx/det, -q.ay/det, q.ax/det
		xs := []float64{ox, ux, vx, ux + vx - ox}
		ys := []float64{oy, uy, vy, uy + vy - oy}
		q.minX, q.maxX = int(math.Floor(min(xs[0], xs[1], xs[2], xs[3]))), int(math.Ceil(max(xs[0], xs[1], xs[2], xs[3])))
		q.minY, q.maxY = int(math.Floor(min(ys[0], ys[1], ys[2], ys[3]))), int(math.Ceil(max(ys[0], ys[1], ys[2], ys[3])))
		if q.maxX < 0 || q.maxY < 0 || q.minX >= iw || q.minY >= ih {
			continue
		}
		quads = append(quads, q)
	}
	const eps = 1e-3
	parallelRows(ih, func(y0, y1 int) {
		for qi := range quads {
			q := &quads[qi]
			if q.maxY < y0 || q.minY >= y1 {
				continue
			}
			ya, yb := max(q.minY, y0), min(q.maxY, y1-1)
			xa, xb := max(q.minX, 0), min(q.maxX, iw-1)
			for y := ya; y <= yb; y++ {
				py := float64(y) + 0.5 - q.oy
				row := y * iw
				for x := xa; x <= xb; x++ {
					px := float64(x) + 0.5 - q.ox
					u := q.i00*px + q.i01*py
					if u < -eps || u > 1+eps {
						continue
					}
					vv := q.i10*px + q.i11*py
					if vv < -eps || vv > 1+eps {
						continue
					}
					d := float32(q.d0 + u*q.da + vv*q.db)
					i := row + x
					if d > depth[i] {
						depth[i], face[i] = d, q.fi
						uv[2*i], uv[2*i+1] = float32(u), float32(vv)
					}
				}
			}
		}
	})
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

// gloss returns the reflected light at a glossy top face: sky, plus a sun
// glint where the face is sunlit (judged from its baked light), rippled.
func gloss(g *glossEnv, light Vec3, u, v float64, bx, by int) Vec3 {
	// a gentle ripple tilts the normal per texel
	tx, ty := int(u*TexSize), int(v*TexSize)
	nx := (hashf(bx*TexSize+tx, by*TexSize+ty, 7) - 0.5) * 0.12
	ny := (hashf(bx*TexSize+tx, by*TexSize+ty, 9) - 0.5) * 0.12
	n := Vec3{nx, ny, 1}.Norm()
	lit := clamp01((light.X + light.Y + light.Z) / 3 / g.sunLum)
	spec := math.Pow(max(n.Dot(g.glintDir), 0), 400) * 2.5 * lit
	return g.sky.Mul(0.4 + 0.6*lit).Add(g.sun.Mul(spec))
}
