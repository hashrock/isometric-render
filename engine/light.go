package engine

import (
	"math"
	"math/bits"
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
	skip  [3]int // a cell whose aligned 2×2×2 box never shadows it (its lamp)
}

// Quality controls the bake's cost.
type Quality struct {
	Lattice  int // samples per face edge minus one
	SkyRays  int
	SunRays  int
	LampRays int
	SkyDist  float64
	// Bounces is how often light bounces: below 2 the bounce is an
	// estimate (sun and sky on the albedo of what a sky ray hits); from 2
	// the bake runs again, reading the light of the first one.
	Bounces int
}

var (
	QualityDraft = Quality{Lattice: 1, SkyRays: 12, SunRays: 2, LampRays: 1, SkyDist: 24}
	QualityHigh  = Quality{Lattice: 2, SkyRays: 40, SunRays: 8, LampRays: 4, SkyDist: 48}
	// QualityUltra is for pictures to keep: a finer lattice, more rays and
	// two real bounces. It takes seconds, not milliseconds.
	QualityUltra = Quality{Lattice: 3, SkyRays: 64, SunRays: 12, LampRays: 6, SkyDist: 64, Bounces: 2}
)

// QualityNamed returns the quality called draft, high or ultra (high for
// anything else).
func QualityNamed(name string) Quality {
	switch name {
	case "draft":
		return QualityDraft
	case "ultra":
		return QualityUltra
	}
	return QualityHigh
}

// Lightmap holds the baked irradiance at a lattice of points on every
// exposed face: (N+1)×(N+1) linear RGB values per face, interpolated
// bilinearly when shading, so lighting is smooth across faces.
type Lightmap struct {
	N     int
	Index []int32 // per cell*6+face of a whole block: offset into Data / (N+1)², or -1
	Sub   []int32 // per cell of a part: its first face; the faces of its sub-voxels follow in order
	Data  []Vec3
	Faces []FaceRef
	// Mid is the light at the middle of each sub-voxel face (X < 0 when
	// hidden), from which its corners are made (see bakeFaces)
	Mid []Vec3
}

// FaceRef names a face of a block, or of sub-voxel S-1 of a part (S > 0).
type FaceRef struct {
	X, Y, Z int16
	F       uint8
	S       uint16 // sub-voxel + 1, 0 for a whole block face
	K       uint8  // frame of an animated part
}

// FaceIndex returns the lightmap face of fr, or -1.
func (lm *Lightmap) FaceIndex(w *World, fr FaceRef) int {
	c := w.idx(int(fr.X), int(fr.Y), int(fr.Z))
	if fr.S == 0 {
		return int(lm.Index[c*6+int(fr.F)])
	}
	base := lm.Sub[c]
	bt := w.Block(w.Vox[c])
	if base < 0 || bt == nil || !bt.IsPart() {
		return -1
	}
	off := 0
	for k := range int(fr.K) {
		off += w.Palette[w.FrameOf(w.Vox[c], k)].partFaces
	}
	bt = &w.Palette[w.FrameOf(w.Vox[c], int(fr.K))]
	mask, prefix := bt.PartMask(int(fr.S) - 1)
	if mask&(1<<fr.F) == 0 {
		return -1
	}
	return int(base) + off + int(prefix) + bits.OnesCount8(mask&(1<<fr.F-1))
}

// SampleFace interpolates face fi of the lightmap at uv.
func (lm *Lightmap) SampleFace(fi int, u, v float64) Vec3 {
	if fi < 0 {
		return Vec3{}
	}
	n := lm.N
	s := n + 1
	d := lm.Data[fi*s*s:]
	fu, fv := clamp01(u)*float64(n), clamp01(v)*float64(n)
	iu, iv := min(int(fu), n-1), min(int(fv), n-1)
	tu, tv := fu-float64(iu), fv-float64(iv)
	a := d[iv*s+iu].Lerp(d[iv*s+iu+1], tu)
	b := d[(iv+1)*s+iu].Lerp(d[(iv+1)*s+iu+1], tu)
	return a.Lerp(b, tv)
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
	prev                              *Lightmap // the first bounce, while baking the second
	bounceK                           float64
	done, total                       atomic.Int64
}

// Progress returns how much of the bake is done, 0 to 1.
func (L *Lighter) Progress() float64 {
	t := L.total.Load()
	if t == 0 {
		return 0
	}
	return min(float64(L.done.Load())/float64(t), 1)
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
			pl.Radius = 8 * Scale
		}
		L.Lights = append(L.Lights, pl)
	}
	// glowing blocks and the glowing voxels of parts give lights, one for
	// each aligned 2×2×2 box of cells (what was one block): a lamp of
	// eight small lamp blocks shines as one
	type glow struct {
		sum, col Vec3
		n        int // glowing voxels
		cells    int
		emit, r  float64
		part     bool
		skip     [3]int
	}
	glows := map[[4]int]*glow{}
	var order [][4]int
	add := func(x, y, z int, part bool) *glow {
		k := [4]int{x / Scale, y / Scale, z / Scale, 0}
		if part {
			k[3] = 1
		}
		g := glows[k]
		if g == nil {
			g = &glow{part: part, skip: [3]int{x, y, z}}
			glows[k] = g
			order = append(order, k)
		}
		return g
	}
	for z := range w.H {
		for y := range w.D {
			for x := range w.W {
				b := w.Block(w.Get(x, y, z))
				if b != nil && b.IsPart() {
					var g *glow
					for i, m := range b.Part {
						mb := w.Block(ID(m))
						if mb == nil || !mb.Emissive() || mb.Radius < 0 {
							continue
						}
						if g == nil {
							g = add(x, y, z, true)
						}
						sx, sy, sz := SubCoords(i)
						g.sum = g.sum.Add(Vec3{float64(x) + (float64(sx)+0.5)/Sub, float64(y) + (float64(sy)+0.5)/Sub, float64(z) + (float64(sz)+0.5)/Sub})
						g.col = g.col.Add(Hex(mb.Color).Mul(mb.Emit))
						g.emit, g.r = max(g.emit, mb.Emit), max(g.r, mb.Radius)
						g.n++
					}
					continue
				}
				if b == nil || !b.Emissive() || b.Radius < 0 {
					continue
				}
				g := add(x, y, z, false)
				g.sum = g.sum.Add(Vec3{float64(x) + 0.5, float64(y) + 0.5, float64(z) + 0.5})
				g.col = g.col.Add(Hex(b.Color).Mul(b.Emit * 0.9))
				g.r = max(g.r, b.Radius)
				g.cells++
			}
		}
	}
	for _, k := range order {
		g := glows[k]
		r := g.r
		if r <= 0 {
			r = 8 * Scale
		}
		if g.part {
			// as bright as its glowing voxels: a few make a faint glow
			kk := min(1, math.Sqrt(float64(g.n)/8)) * 0.9 / float64(g.n)
			L.Lights = append(L.Lights, PointLight{
				Pos: g.sum.Mul(1 / float64(g.n)), Radius: r * min(1, 0.55+float64(g.n)/16),
				Size: 0.2 * Scale, color: g.col.Mul(kk), skip: g.skip,
			})
			continue
		}
		L.Lights = append(L.Lights, PointLight{
			Pos: g.sum.Mul(1 / float64(g.cells)), Radius: r, Size: 0.45 * math.Cbrt(float64(g.cells)),
			// eight cells (a whole old block) shine as one did; one, half
			color: g.col.Mul(math.Cbrt(float64(g.cells)/(Scale*Scale*Scale)) / float64(g.cells)), skip: g.skip,
		})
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
	L.bounceK = min(max(env.Bounce/0.55, 0), 1.2)
	L.albedo = make([]Vec3, len(w.Palette))
	for i := range w.Palette {
		L.albedo[i] = w.Palette[i].AvgAlbedo()
	}
	return L
}

var noSkip = [3]int{-1, -1, -1}

// At returns the irradiance (linear RGB) at p for a surface of normal n.
func (L *Lighter) At(p, n Vec3) Vec3 {
	w := L.W
	var acc Vec3
	// sky and bounce, cosine-weighted
	if len(L.skyDirs) > 0 {
		t, b := basis(n)
		var sky Vec3
		for _, sd := range L.skyDirs {
			d := t.Mul(sd.X).Add(b.Mul(sd.Y)).Add(n.Mul(sd.Z))
			h := w.Trace(p, d, L.Q.SkyDist, noSkip)
			if h.Hit && L.prev != nil {
				// light the hit face really has, from the bake before
				if b := &w.Palette[h.ID]; !b.Emissive() {
					fr := h.Ref()
					if fi := L.prev.FaceIndex(w, fr); fi >= 0 {
						u, v := fr.UVAt(p.Add(d.Mul(h.T)))
						sky = sky.Add(L.albedo[h.ID].Hadamard(L.prev.SampleFace(fi, u, v)).Mul(L.bounceK))
					}
				}
				continue
			}
			if h.Hit {
				v := h.ID
				k := 0.55
				if h.Face == FacePZ {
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
		nl = (nl + 0.15) / 1.15
		if nl <= 0 {
			continue
		}
		win := 1 - (d/pl.Radius)*(d/pl.Radius)
		att := win * win / (1 + 0.35*d*d/(Scale*Scale))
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
	passes := max(L.Q.Bounces, 1)
	L.done.Store(0)
	L.total.Store(int64(len(lm.Faces) * passes))
	L.bakeFaces(lm, nil)
	for range passes - 1 {
		L.prev = lm
		next := L.Bake0()
		L.bakeFaces(next, nil)
		lm = next
	}
	return lm
}

// Rebake recomputes only the faces for which dirty returns true (all
// when dirty is nil, as Affected gives it), reusing the rest from old (a
// lightmap of the same lattice).
func (L *Lighter) Rebake(old *Lightmap, dirty func(FaceRef) bool) *Lightmap {
	if dirty == nil || L.Q.Bounces >= 2 {
		return L.Bake()
	}
	lm := L.Bake0()
	s := lm.N + 1
	todo := []int{}
	same := old != nil && old.N == lm.N && len(old.Index) == len(lm.Index)
	// which faces to light again, and the old light of the others, on
	// every CPU: a large world has many faces to look at
	redo := make([]bool, len(lm.Faces))
	parallelRows(len(lm.Faces), func(i0, i1 int) {
		for i := i0; i < i1; i++ {
			fr := lm.Faces[i]
			oi := int32(-1)
			if same && fr.S == 0 {
				oi = old.Index[L.W.idx(int(fr.X), int(fr.Y), int(fr.Z))*6+int(fr.F)]
			} else if same {
				oi = old.subFace(L.W, fr, i-int(lm.Sub[L.W.idx(int(fr.X), int(fr.Y), int(fr.Z))]))
			}
			if oi < 0 || dirty(fr) {
				redo[i] = true
				continue
			}
			copy(lm.Data[i*s*s:(i+1)*s*s], old.Data[int(oi)*s*s:(int(oi)+1)*s*s])
			lm.Mid[i] = old.Mid[oi]
		}
	})
	for i, r := range redo {
		if r {
			todo = append(todo, i)
		}
	}
	L.bakeFaces(lm, todo)
	return lm
}

// subFace returns the face of lm that is fr, -1 for none: the faces of a
// part's cell are in order, so where the cell holds the same part as
// before it is the k-th of the cell's faces then too; else it is looked
// for among them.
func (lm *Lightmap) subFace(w *World, fr FaceRef, k int) int32 {
	base := lm.Sub[w.idx(int(fr.X), int(fr.Y), int(fr.Z))]
	if base < 0 {
		return -1
	}
	same := func(i int) bool {
		g := lm.Faces[i]
		return g.X == fr.X && g.Y == fr.Y && g.Z == fr.Z && g.S > 0
	}
	if i := int(base) + k; i < len(lm.Faces) && lm.Faces[i] == fr {
		return int32(i)
	}
	for i := int(base); i < len(lm.Faces) && same(i); i++ {
		if lm.Faces[i] == fr {
			return int32(i)
		}
	}
	return -1
}

// Bake0 lays out a lightmap without computing it.
func (L *Lighter) Bake0() *Lightmap {
	w := L.W
	lm := &Lightmap{N: L.Q.Lattice, Index: make([]int32, w.W*w.D*w.H*6), Sub: make([]int32, w.W*w.D*w.H)}
	for i := range lm.Index {
		lm.Index[i] = -1
	}
	for i := range lm.Sub {
		lm.Sub[i] = -1
	}
	for z := range w.H {
		for y := range w.D {
			for x := range w.W {
				if !w.Solid(x, y, z) {
					continue
				}
				if bt := w.Block(w.Get(x, y, z)); bt != nil && bt.IsPart() {
					lm.Sub[w.idx(x, y, z)] = int32(len(lm.Faces))
					v := w.Get(x, y, z)
					for k := range max(bt.Frames, 1) {
						ft := &w.Palette[w.FrameOf(v, k)]
						for si := range ft.Part {
							mask, _ := ft.PartMask(si)
							for f := range 6 {
								if mask&(1<<f) != 0 {
									lm.Faces = append(lm.Faces, FaceRef{int16(x), int16(y), int16(z), uint8(f), uint16(si + 1), uint8(k)})
								}
							}
						}
					}
					continue
				}
				for f := range 6 {
					if w.Exposed(x, y, z, f) {
						lm.Index[w.idx(x, y, z)*6+f] = int32(len(lm.Faces))
						lm.Faces = append(lm.Faces, FaceRef{X: int16(x), Y: int16(y), Z: int16(z), F: uint8(f)})
					}
				}
			}
		}
	}
	s := lm.N + 1
	lm.Data = make([]Vec3, len(lm.Faces)*s*s)
	lm.Mid = make([]Vec3, len(lm.Faces))
	return lm
}

// bakeFaces lights the listed faces (all when list is nil). A sub-voxel
// face is small: it is lit once, at its middle, and its corners take the
// mean of that and of the faces beside it in its plane, so light runs
// smoothly across a part's surface: the faces beside a listed one get
// their corners again too.
func (L *Lighter) bakeFaces(lm *Lightmap, list []int) {
	s := lm.N + 1
	mid := lm.Mid
	each := func(list []int, fn func(fi int)) {
		n := len(lm.Faces)
		if list != nil {
			n = len(list)
		}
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
						fn(fi)
					}
				}
			}()
		}
		wg.Wait()
	}
	each(list, func(fi int) {
		L.done.Add(1)
		fr := lm.Faces[fi]
		nrm := FaceNormal[fr.F]
		out := lm.Data[fi*s*s : (fi+1)*s*s]
		if fr.S > 0 {
			if L.W.subHidden(fr) {
				clear(out)
				mid[fi] = Vec3{-1, -1, -1}
				return
			}
			mid[fi] = L.At(fr.Point(0.5, 0.5).Add(nrm.Mul(0.008)), nrm)
			return
		}
		for j := range s {
			for i := range s {
				u := 0.03 + 0.94*float64(i)/float64(lm.N)
				v := 0.03 + 0.94*float64(j)/float64(lm.N)
				p := fr.Point(u, v).Add(nrm.Mul(0.015))
				out[j*s+i] = L.At(p, nrm)
			}
		}
	})
	// the face beside sub-voxel face fr, du and dv sub-voxels along its u
	// and v, in the same cell; -1 for none
	beside := func(fr FaceRef, du, dv int) int {
		fm := faceFrame[fr.F]
		sx, sy, sz := SubCoords(int(fr.S) - 1)
		x := sx + du*int(fm[1].X) + dv*int(fm[2].X)
		y := sy + du*int(fm[1].Y) + dv*int(fm[2].Y)
		z := sz + du*int(fm[1].Z) + dv*int(fm[2].Z)
		if x < 0 || y < 0 || z < 0 || x >= Sub || y >= Sub || z >= Sub {
			return -1
		}
		fr.S = uint16(SubIndex(x, y, z) + 1)
		return lm.FaceIndex(L.W, fr)
	}
	corners := list
	if list != nil {
		// the listed sub-voxel faces and those beside them
		in := make([]bool, len(lm.Faces))
		corners = nil
		add := func(i int) {
			if i >= 0 && !in[i] {
				in[i] = true
				corners = append(corners, i)
			}
		}
		for _, fi := range list {
			if fr := lm.Faces[fi]; fr.S > 0 {
				for dv := -1; dv <= 1; dv++ {
					for du := -1; du <= 1; du++ {
						add(beside(fr, du, dv))
					}
				}
			}
		}
	}
	each(corners, func(fi int) {
		fr := lm.Faces[fi]
		if fr.S == 0 || mid[fi].X < 0 {
			return
		}
		near := func(du, dv int) (Vec3, bool) {
			if i := beside(fr, du, dv); i >= 0 && mid[i].X >= 0 {
				return mid[i], true
			}
			return Vec3{}, false
		}
		var c [4]Vec3
		for q := range 4 {
			du, dv := 2*(q&1)-1, 2*(q>>1)-1
			sum, k := mid[fi], 1.0
			for _, o := range [3][2]int{{du, 0}, {0, dv}, {du, dv}} {
				if m, ok := near(o[0], o[1]); ok {
					sum, k = sum.Add(m), k+1
				}
			}
			c[q] = sum.Mul(1 / k)
		}
		out := lm.Data[fi*s*s : (fi+1)*s*s]
		for j := range s {
			for i := range s {
				u, v := float64(i)/float64(lm.N), float64(j)/float64(lm.N)
				out[j*s+i] = c[0].Lerp(c[1], u).Lerp(c[2].Lerp(c[3], u), v)
			}
		}
	})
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
