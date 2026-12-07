package engine

import (
	"math"
	"runtime"
	"sync"
	"sync/atomic"
)

// Env is the global lighting: sun, sky and the look of the image.
type Env struct {
	SunAzimuth   float64 `json:"sunAzimuth"`   // degrees, 0 = from +X, 90 = from +Y
	SunElevation float64 `json:"sunElevation"` // degrees above the horizon
	SunColor     string  `json:"sunColor"`
	SunIntensity float64 `json:"sunIntensity"`
	SunSoftness  float64 `json:"sunSoftness"` // penumbra cone half-angle, degrees
	SkyColor     string  `json:"skyColor"`    // zenith
	HorizonColor string  `json:"horizonColor"`
	SkyIntensity float64 `json:"skyIntensity"`
	GroundColor  string  `json:"groundColor"` // light from below the horizon
	Bounce       float64 `json:"bounce"`      // strength of one-bounce color bleeding
	Exposure     float64 `json:"exposure"`
	Bloom        float64 `json:"bloom"`
	BgTop        string  `json:"bgTop"`
	BgBottom     string  `json:"bgBottom"`
	Fog          float64 `json:"fog"` // depth haze toward the background color
}

// EnvPreset returns a named lighting preset: day, sunset, night, overcast.
func EnvPreset(name string) Env {
	switch name {
	case "sunset":
		return Env{SunAzimuth: 200, SunElevation: 14, SunColor: "#ffb070", SunIntensity: 3.2, SunSoftness: 5,
			SkyColor: "#6d7fb8", HorizonColor: "#f3a58a", SkyIntensity: 0.75, GroundColor: "#3b2c2a",
			Bounce: 0.6, Exposure: 1.1, Bloom: 0.5, BgTop: "#3d4a7a", BgBottom: "#f0a07e", Fog: 0.15}
	case "night":
		return Env{SunAzimuth: 120, SunElevation: 50, SunColor: "#9db4ff", SunIntensity: 0.35, SunSoftness: 3,
			SkyColor: "#24305a", HorizonColor: "#33406e", SkyIntensity: 0.42, GroundColor: "#0b0d16",
			Bounce: 0.6, Exposure: 1.35, Bloom: 0.8, BgTop: "#0a0f22", BgBottom: "#1d2a4d", Fog: 0.1}
	case "overcast":
		return Env{SunAzimuth: 150, SunElevation: 60, SunColor: "#ffffff", SunIntensity: 0.5, SunSoftness: 25,
			SkyColor: "#d0d8e4", HorizonColor: "#e6e9ee", SkyIntensity: 1.5, GroundColor: "#55504a",
			Bounce: 0.5, Exposure: 1.0, Bloom: 0.2, BgTop: "#b9c3d1", BgBottom: "#e9ebef", Fog: 0.12}
	}
	return Env{SunAzimuth: 150, SunElevation: 42, SunColor: "#fff1dc", SunIntensity: 1.9, SunSoftness: 4,
		SkyColor: "#7fa6f0", HorizonColor: "#c9dcf7", SkyIntensity: 0.75, GroundColor: "#4a4038",
		Bounce: 0.55, Exposure: 0.9, Bloom: 0.35, BgTop: "#9cc3f0", BgBottom: "#eef4fb", Fog: 0.08}
}

// SunDir returns the unit vector toward the sun.
func (e *Env) SunDir() Vec3 {
	az, el := e.SunAzimuth*math.Pi/180, e.SunElevation*math.Pi/180
	return Vec3{math.Cos(az) * math.Cos(el), math.Sin(az) * math.Cos(el), math.Sin(el)}
}

// PointLight is a light placed in the world.
type PointLight struct {
	Pos       Vec3    `json:"pos"`
	Color     string  `json:"color"`
	Intensity float64 `json:"intensity"`
	Radius    float64 `json:"radius"`
	Size      float64 `json:"size"` // soft shadow source radius

	color Vec3
	skip  [3]int // a cell that never shadows it (its lamp block)
}

// Quality controls the bake's cost.
type Quality struct {
	Lattice  int // samples per face edge minus one
	SkyRays  int
	SunRays  int
	LampRays int
	SkyDist  float64
}

var (
	QualityDraft = Quality{Lattice: 2, SkyRays: 12, SunRays: 2, LampRays: 1, SkyDist: 12}
	QualityHigh  = Quality{Lattice: 4, SkyRays: 40, SunRays: 8, LampRays: 4, SkyDist: 24}
)

// Lightmap holds the baked irradiance at a lattice of points on every
// exposed face: (N+1)×(N+1) linear RGB values per face, interpolated
// bilinearly when shading, so lighting is smooth across faces.
type Lightmap struct {
	N     int
	Index []int32 // per cell*6+face: offset into Data / (N+1)², or -1
	Data  []Vec3
	Faces []FaceRef
}

// FaceRef names a face of a block.
type FaceRef struct {
	X, Y, Z int16
	F       uint8
}

// Sample interpolates the lightmap of a face at uv.
func (lm *Lightmap) Sample(w *World, x, y, z, f int, u, v float64) Vec3 {
	i := lm.Index[w.idx(x, y, z)*6+f]
	if i < 0 {
		return Vec3{}
	}
	n := lm.N
	s := n + 1
	d := lm.Data[int(i)*s*s:]
	fu, fv := clamp01(u)*float64(n), clamp01(v)*float64(n)
	iu, iv := min(int(fu), n-1), min(int(fv), n-1)
	tu, tv := fu-float64(iu), fv-float64(iv)
	a := d[iv*s+iu].Lerp(d[iv*s+iu+1], tu)
	b := d[(iv+1)*s+iu].Lerp(d[(iv+1)*s+iu+1], tu)
	return a.Lerp(b, tv)
}

// Lighter evaluates light at points of a world.
type Lighter struct {
	W      *World
	Env    Env
	Lights []PointLight // user lights plus one per emissive block
	Q      Quality

	sun, sunCol, sky, horizon, ground Vec3
	skyDirs                           []Vec3 // cosine-weighted, around +Z
	sunDirs                           []Vec3
	lampOffs                          []Vec3
	bounceLight                       Vec3
	albedo                            []Vec3
}

// NewLighter prepares the lighting of w. User lights are copied.
func NewLighter(w *World, env Env, lights []PointLight, q Quality) *Lighter {
	L := &Lighter{W: w, Env: env, Q: q}
	L.sun = env.SunDir()
	L.sunCol = Hex(env.SunColor).Mul(env.SunIntensity)
	L.sky = Hex(env.SkyColor).Mul(env.SkyIntensity)
	L.horizon = Hex(env.HorizonColor).Mul(env.SkyIntensity)
	L.ground = Hex(env.GroundColor).Mul(env.SkyIntensity)
	for _, pl := range lights {
		pl.color = Hex(pl.Color).Mul(pl.Intensity)
		pl.skip = [3]int{-1, -1, -1}
		if pl.Radius <= 0 {
			pl.Radius = 8
		}
		L.Lights = append(L.Lights, pl)
	}
	for z := range w.H {
		for y := range w.D {
			for x := range w.W {
				b := w.Block(w.Get(x, y, z))
				if b == nil || !b.Emissive() {
					continue
				}
				r := b.Radius
				if r <= 0 {
					r = 8
				}
				L.Lights = append(L.Lights, PointLight{
					Pos: Vec3{float64(x) + 0.5, float64(y) + 0.5, float64(z) + 0.5}, Radius: r, Size: 0.45,
					color: Hex(b.Color).Mul(b.Emit * 0.9), skip: [3]int{x, y, z},
				})
			}
		}
	}
	golden := math.Pi * (3 - math.Sqrt(5))
	for i := range q.SkyRays {
		u := (float64(i) + 0.5) / float64(q.SkyRays)
		r, phi := math.Sqrt(u), float64(i)*golden
		L.skyDirs = append(L.skyDirs, Vec3{r * math.Cos(phi), r * math.Sin(phi), math.Sqrt(1 - u)})
	}
	t, b := basis(L.sun)
	spread := math.Tan(env.SunSoftness * math.Pi / 180)
	for i := range q.SunRays {
		if q.SunRays == 1 {
			L.sunDirs = append(L.sunDirs, L.sun)
			break
		}
		r := math.Sqrt((float64(i)+0.5)/float64(q.SunRays)) * spread
		phi := float64(i) * golden
		L.sunDirs = append(L.sunDirs, L.sun.Add(t.Mul(r*math.Cos(phi))).Add(b.Mul(r*math.Sin(phi))).Norm())
	}
	for i := range q.LampRays {
		if q.LampRays == 1 {
			L.lampOffs = append(L.lampOffs, Vec3{})
			break
		}
		// points of a Fibonacci sphere
		zz := 1 - 2*(float64(i)+0.5)/float64(q.LampRays)
		r, phi := math.Sqrt(1-zz*zz), float64(i)*golden
		L.lampOffs = append(L.lampOffs, Vec3{r * math.Cos(phi), r * math.Sin(phi), zz})
	}
	// what lit surfaces roughly reflect: half the sun, plus the sky
	L.bounceLight = L.sunCol.Mul(max(L.sun.Z, 0) * 0.5).Add(L.sky.Mul(0.6)).Mul(env.Bounce)
	L.albedo = make([]Vec3, len(w.Palette))
	for i := range w.Palette {
		L.albedo[i] = w.Palette[i].AvgAlbedo()
	}
	return L
}

var noSkip = [3]int{-1, -1, -1}

// At returns the irradiance (linear RGB) at p for a surface of normal n.
// sprite softens the normal response for flat billboards.
func (L *Lighter) At(p, n Vec3, sprite bool) Vec3 {
	w := L.W
	var acc Vec3
	// sky and bounce, cosine-weighted
	if len(L.skyDirs) > 0 {
		t, b := basis(n)
		var sky Vec3
		for _, sd := range L.skyDirs {
			d := t.Mul(sd.X).Add(b.Mul(sd.Y)).Add(n.Mul(sd.Z))
			hit, _, cell, face := w.Raycast(p, d, L.Q.SkyDist, noSkip)
			if hit {
				v := w.Get(cell[0], cell[1], cell[2])
				k := 0.55
				if face == FacePZ {
					k = 1
				}
				sky = sky.Add(L.albedo[v].Hadamard(L.bounceLight).Mul(k))
				continue
			}
			if d.Z >= 0 {
				sky = sky.Add(L.horizon.Lerp(L.sky, math.Sqrt(d.Z)))
			} else {
				sky = sky.Add(L.ground)
			}
		}
		acc = acc.Add(sky.Mul(1 / float64(len(L.skyDirs))))
	}
	// sun with a soft penumbra
	ndl := n.Dot(L.sun)
	if sprite {
		ndl = 0.6 + 0.4*max(ndl, 0)
	}
	if ndl > 0 && L.Env.SunIntensity > 0 {
		vis := 0
		for _, sd := range L.sunDirs {
			if hit, _, _, _ := w.Raycast(p, sd, 1e9, noSkip); !hit {
				vis++
			}
		}
		acc = acc.Add(L.sunCol.Mul(ndl * float64(vis) / float64(len(L.sunDirs))))
	}
	// point lights
	for i := range L.Lights {
		pl := &L.Lights[i]
		toL := pl.Pos.Sub(p)
		d := toL.Len()
		if d >= pl.Radius || d < 1e-6 {
			continue
		}
		l := toL.Mul(1 / d)
		nl := n.Dot(l)
		if sprite {
			nl = 0.7 + 0.3*nl
		}
		nl = (nl + 0.15) / 1.15
		if nl <= 0 {
			continue
		}
		win := 1 - (d/pl.Radius)*(d/pl.Radius)
		att := win * win / (1 + 0.35*d*d)
		vis := 0
		for _, o := range L.lampOffs {
			tgt := pl.Pos.Add(o.Mul(pl.Size))
			dd := tgt.Sub(p)
			dl := dd.Len()
			if hit, _, _, _ := w.Raycast(p, dd.Mul(1/dl), dl-0.05, pl.skip); !hit {
				vis++
			}
		}
		if vis == 0 {
			continue
		}
		acc = acc.Add(pl.color.Mul(nl * att * float64(vis) / float64(len(L.lampOffs))))
	}
	return acc
}

// Bake computes the lightmap of every exposed face, in parallel.
func (L *Lighter) Bake() *Lightmap {
	lm := L.Bake0()
	L.bakeFaces(lm, nil)
	return lm
}

// Rebake recomputes only the faces for which keep returns false,
// reusing the rest from old (a lightmap of the same lattice).
func (L *Lighter) Rebake(old *Lightmap, dirty func(FaceRef) bool) *Lightmap {
	lm := L.Bake0()
	s := lm.N + 1
	var todo []int
	for i, fr := range lm.Faces {
		oi := int32(-1)
		if old != nil && old.N == lm.N && len(old.Index) == len(lm.Index) {
			oi = old.Index[L.W.idx(int(fr.X), int(fr.Y), int(fr.Z))*6+int(fr.F)]
		}
		if oi < 0 || dirty(fr) {
			todo = append(todo, i)
			continue
		}
		copy(lm.Data[i*s*s:(i+1)*s*s], old.Data[int(oi)*s*s:(int(oi)+1)*s*s])
	}
	L.bakeFaces(lm, todo)
	return lm
}

// Bake0 lays out a lightmap without computing it.
func (L *Lighter) Bake0() *Lightmap {
	w := L.W
	lm := &Lightmap{N: L.Q.Lattice, Index: make([]int32, w.W*w.D*w.H*6)}
	for i := range lm.Index {
		lm.Index[i] = -1
	}
	for z := range w.H {
		for y := range w.D {
			for x := range w.W {
				if !w.Solid(x, y, z) {
					continue
				}
				for f := range 6 {
					if w.Exposed(x, y, z, f) {
						lm.Index[w.idx(x, y, z)*6+f] = int32(len(lm.Faces))
						lm.Faces = append(lm.Faces, FaceRef{int16(x), int16(y), int16(z), uint8(f)})
					}
				}
			}
		}
	}
	s := lm.N + 1
	lm.Data = make([]Vec3, len(lm.Faces)*s*s)
	return lm
}

// bakeFaces lights the listed faces (all when list is nil).
func (L *Lighter) bakeFaces(lm *Lightmap, list []int) {
	n := len(lm.Faces)
	if list != nil {
		n = len(list)
	}
	s := lm.N + 1
	var next atomic.Int64
	var wg sync.WaitGroup
	const chunk = 64
	for range runtime.NumCPU() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				start := int(next.Add(chunk)) - chunk
				if start >= n {
					return
				}
				for k := start; k < min(start+chunk, n); k++ {
					fi := k
					if list != nil {
						fi = list[k]
					}
					fr := lm.Faces[fi]
					nrm := FaceNormal[fr.F]
					out := lm.Data[fi*s*s:]
					for j := range s {
						for i := range s {
							u := 0.03 + 0.94*float64(i)/float64(lm.N)
							v := 0.03 + 0.94*float64(j)/float64(lm.N)
							p := FacePoint(int(fr.X), int(fr.Y), int(fr.Z), int(fr.F), u, v).Add(nrm.Mul(0.015))
							out[j*s+i] = L.At(p, nrm, false)
						}
					}
				}
			}
		}()
	}
	wg.Wait()
}

// LightSource is a light as the renderers' glow sees it.
type LightSource struct {
	Pos    Vec3
	Color  Vec3 // linear, times intensity
	Radius float64
	Skip   [3]int // its own block, or -1s
}

// Sources lists the lights: placed ones and one per glowing block.
func (L *Lighter) Sources() []LightSource {
	out := make([]LightSource, len(L.Lights))
	for i, pl := range L.Lights {
		out[i] = LightSource{pl.Pos, pl.color, pl.Radius, pl.skip}
	}
	return out
}
