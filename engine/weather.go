package engine

import (
	"math"
	"sort"
)

// Weather is rain or snow falling over the scene. It is drawn, not baked:
// changing it costs no light.
type Weather struct {
	Kind   string  `json:"kind,omitempty"`   // "", "rain" or "snow"
	Amount float64 `json:"amount,omitempty"` // 0..1, how much
}

// Code returns 0 for clear, 1 for rain, 2 for snow.
func (wt Weather) Code() float64 {
	switch wt.Kind {
	case "rain":
		return 1
	case "snow":
		return 2
	}
	return 0
}

// WeatherLayers is how many depth layers of drops a pixel shows: layers
// lie a cell apart along the view, and a pixel draws those just in front
// of what it sees, so drops fill the space under a roof too, and the ones
// there can be taken out.
const WeatherLayers = 24

// WeatherSetup is what drawing weather in a view needs; the shader gets
// the same numbers, so the CPU and the GPU draw the same drops.
type WeatherSetup struct {
	Code, Amount float64
	Spacing      float64    // world depth between layers
	Span         float64    // half the world's depth: near drops are drawn bigger
	Anchor       [2]float64 // the focus in screen units, so drops stay put as the view pans
	FocusDepth   float64    // the focus's depth along the view

	// what drops hit: a drop under something (a roof, a tree) is not
	// there. Tops holds each column's height (x fastest), W×D of them.
	Tops  []int32
	W, D  int
	Focus Vec3
	ViewD Vec3 // toward the viewer, unit

	// the light a drop catches: from the sky and the sun, and from the
	// brightest lamps (at most MaxDropLights)
	Ambient Vec3
	Lamps   []LightSource
}

// MaxDropLights is how many lamps light rain and snow.
const MaxDropLights = 16

// Light sets the light drops catch from env and lamps.
func (ws *WeatherSetup) Light(env Env, lamps []LightSource) {
	sun := env.SunDir()
	ws.Ambient = Hex(env.HorizonColor).Lerp(Hex(env.SkyColor), 0.5).Mul(env.SkyIntensity * 0.9).
		Add(Hex(env.SunColor).Mul(env.SunIntensity * 0.35 * math.Max(sun.Z, 0)))
	ls := append([]LightSource(nil), lamps...)
	sort.Slice(ls, func(i, j int) bool { return ls[i].Color.MaxComp() > ls[j].Color.MaxComp() })
	ws.Lamps = ls[:min(len(ls), MaxDropLights)]
}

// dropLight is the light falling on a drop at p.
// lit is how much lamp light it is, 0..1: drops out of any lamp's light
// are fainter.
func (ws *WeatherSetup) dropLight(p Vec3) (c Vec3, lit float64) {
	c = ws.Ambient
	for _, l := range ws.Lamps {
		d := l.Pos.Sub(p).Len()
		if d >= l.Radius {
			continue
		}
		win := 1 - (d/l.Radius)*(d/l.Radius)
		k := win * win / (1 + 0.35*d*d/(Scale*Scale)) * 4
		c = c.Add(l.Color.Mul(k))
		lit += k * l.Color.MaxComp()
	}
	return c, min(lit*2, 1)
}

// ColumnTops returns, for each column x, y of w (x fastest), the height
// above its highest solid cell.
func ColumnTops(w *World) []int32 {
	t := make([]int32, w.W*w.D)
	for y := range w.D {
		for x := range w.W {
			t[x+y*w.W] = int32(w.Height(x, y))
		}
	}
	return t
}

// covered reports whether the world point p is under something.
func (ws *WeatherSetup) covered(p Vec3) bool {
	x, y := int(math.Floor(p.X)), int(math.Floor(p.Y))
	if ws.Tops == nil || x < 0 || y < 0 || x >= ws.W || y >= ws.D {
		return false
	}
	return p.Z < float64(ws.Tops[x+y*ws.W])
}

// Setup returns the weather setup for a view of world w.
func (wt Weather) Setup(v *View, w *World) WeatherSetup {
	ws := WeatherSetup{Code: wt.Code(), Amount: wt.Amount}
	if ws.Amount <= 0 {
		ws.Amount = 0.6
	}
	ws.Spacing = 1
	ws.Span = math.Max(float64(w.W+w.D+w.H)/2, 1)
	f := v.Cam.Focus
	ws.FocusDepth = f.Dot(v.D)
	ws.Focus, ws.ViewD = f, v.D
	if ws.Code != 0 && w != nil {
		ws.Tops, ws.W, ws.D = ColumnTops(w), w.W, w.D
	}
	S := v.Cam.Zoom
	ws.Anchor = [2]float64{(v.Ex[0]*f.X + v.Ey[0]*f.Y + v.Ez[0]*f.Z) / S, (v.Ex[1]*f.X + v.Ey[1]*f.Y + v.Ez[1]*f.Z) / S}
	return ws
}

func fract(x float64) float64 { return x - math.Floor(x) }

// whash is a small hash of three numbers to three in [0, 1) (Hoskins's,
// without sine, so the shader's agrees).
func whash(x, y, z float64) (float64, float64, float64) {
	p0, p1, p2 := fract(x*0.1031), fract(y*0.1030), fract(z*0.0973)
	d := p0*(p1+33.33) + p1*(p0+33.33) + p2*(p2+33.33)
	p0, p1, p2 = p0+d, p1+d, p2+d
	return fract((p0 + p1) * p2), fract((p0 + p0) * p1), fract((p1 + p0) * p0)
}

// amount is how much weather there is, 0.6 when unset.
func (wt Weather) amount() float64 {
	if wt.Amount <= 0 {
		return 0.6
	}
	return wt.Amount
}

// Surface changes the color alb (linear) of a surface in the weather: rain
// wets everything a little darker, and up-facing surfaces open to the sky
// (up, open) most; snow settles white on those.
//
// vd is the direction toward the viewer: a drop bouncing up off the
// surface is drawn where it is seen against it.
func (wt Weather) Surface(alb Vec3, up, open bool, p Vec3, t float64, vd Vec3) Vec3 {
	amt := wt.amount()
	switch wt.Code() {
	case 1:
		if up && open {
			return alb.Mul(1 - 0.32*amt).Add(V(0.45, 0.5, 0.55).Mul(Splash(p, t, amt))).
				Add(V(0.6, 0.65, 0.7).Mul(Bounce(p, vd, t, amt)))
		}
		return alb.Mul(1 - 0.12*amt)
	case 2:
		if up && open {
			return alb.Lerp(V(0.86, 0.88, 0.92), min(1, 1.4*amt)*0.9)
		}
	}
	return alb
}

// Bounce is how bright, at p on a surface open to the rain, a drop is that
// now and then hops up from a splash and falls back: it flies up to a
// quarter cell high, and is seen on the surface below it along vd.
func Bounce(p, vd Vec3, t, amt float64) float64 {
	const g, period, top = 0.5, 0.7, 0.25
	// where the drop is seen is off its landing place by up to this
	ox, oy := vd.X/vd.Z*top/2, vd.Y/vd.Z*top/2
	bi, bj := math.Floor((p.X+ox)/g), math.Floor((p.Y+oy)/g)
	best := 0.0
	for dj := -1.0; dj <= 1; dj++ {
		for di := -1.0; di <= 1; di++ {
			i, j := bi+di, bj+dj
			h0, h1, h2 := whash(i, j, 7.1)
			ph := fract(t/period + h0)
			n := math.Floor(t/period + h0)
			on, hop, dir := whash(i, j, n)
			u := ph / 0.6
			if on >= 0.55*amt || hop >= 0.3 || u >= 1 {
				continue
			}
			h := top * 4 * u * (1 - u)
			a := dir * 2 * math.Pi
			x := (i+0.25+0.5*h1)*g + math.Cos(a)*0.12*u
			y := (j+0.25+0.5*h2)*g + math.Sin(a)*0.12*u
			d := math.Hypot(p.X-(x-vd.X/vd.Z*h), p.Y-(y-vd.Y/vd.Z*h))
			best = math.Max(best, 1-smoothstep(0.02, 0.04, d))
		}
	}
	return best
}

// Splash is how bright a raindrop's splash is at p on a surface open to
// the rain at time t: rings that spread and fade where drops land, one
// place in each half-cell square, at random moments.
func Splash(p Vec3, t, amt float64) float64 {
	const g, period = 0.5, 0.7
	i, j := math.Floor(p.X/g), math.Floor(p.Y/g)
	h0, h1, h2 := whash(i, j, 7.1)
	ph := fract(t/period + h0)
	n := math.Floor(t/period + h0)
	on, _, _ := whash(i, j, n)
	if on >= 0.55*amt {
		return 0
	}
	cx, cy := (i+0.25+0.5*h1)*g, (j+0.25+0.5*h2)*g
	d := math.Hypot(p.X-cx, p.Y-cy)
	r := 0.03 + 0.17*ph
	ring := 1 - smoothstep(0, 0.03, math.Abs(d-r))
	return ring * (1 - ph) * (1 - ph)
}

// Apply draws the weather over color c (linear, before exposure) at screen
// units ox, oy from the center, over a surface at depth hit (relative to
// the focus, larger nearer; -Inf for the sky), at time t. S is pixels per
// screen unit. The air thickens with distance (grey-blue in rain, white in
// snow), and nearer drops fall longer, wider and brighter than far ones.
//
// p is the point on the focus plane seen at this pixel, to place each
// drop in the world: drops under a roof or a tree are not drawn.
func (ws *WeatherSetup) Apply(c Vec3, ox, oy, hit, S, t, exposure float64, p Vec3) Vec3 {
	if ws.Code == 0 {
		return c
	}
	amt := ws.Amount
	ax, ay := ws.Anchor[0]+ox, ws.Anchor[1]+oy
	hitW := hit + ws.FocusDepth
	inv := 1 / math.Max(exposure, 1e-3)
	span := ws.Span
	far := 1.0
	if !math.IsInf(hit, -1) {
		far = min(max((span-hit)/(2*span), 0), 1)
	}
	// the haze is as bright as the sky makes it: dark at night
	a := ws.Ambient
	hz := inv * min(1, (0.3*a.X+0.59*a.Y+0.11*a.Z)*exposure/0.69)
	if ws.Code == 1 {
		lum := 0.3*c.X + 0.59*c.Y + 0.11*c.Z
		c = c.Lerp(V(lum, lum, lum), 0.3*amt).Mul(1 - 0.15*amt)
		c = c.Lerp(V(0.46, 0.5, 0.58).Mul(hz), 0.45*amt*far)
	} else {
		c = c.Lerp(V(0.8, 0.83, 0.9).Mul(hz), 0.4*amt*far)
	}
	pd := p.Dot(ws.ViewD)
	// the layers start just in front of what the pixel sees, or of the
	// ground's level where it sees nothing
	start := hitW
	if math.IsInf(hit, -1) {
		start = pd - p.Z/ws.ViewD.Z
	}
	k0 := math.Floor(start/ws.Spacing) + 1
	for i := range WeatherLayers {
		k := k0 + float64(i)
		// the layer's point at this pixel, in the world
		q := p.Add(ws.ViewD.Mul(k*ws.Spacing - pd))
		if ws.covered(q) {
			continue
		}
		near := min(max((k*ws.Spacing-ws.FocusDepth+span)/(2*span), 0), 1)
		if ws.Code == 1 {
			const cw, ch = 0.5, 2.4
			L := 0.25 + 0.45*near
			aa := ax - ay*0.12
			bb := ay - t*9.8 + k*13.7
			ci, cj := math.Floor(aa/cw), math.Floor(bb/ch)
			hx, hy, hz := whash(ci, cj, k)
			if hx >= 0.03*amt {
				continue
			}
			lx := aa - (ci+0.2+0.6*hy)*cw
			ly := bb - (cj+0.05+0.3*hz)*ch
			if ly <= 0 || ly >= L {
				continue
			}
			wd := math.Max(0.01, (0.3+0.45*near)/S)
			lc, lit := ws.dropLight(q)
			a := (1 - smoothstep(wd*0.5, wd, math.Abs(lx))) * (0.2 + 0.5*near) * ly / L * (0.5 + 0.5*lit)
			// a drop is clear: what lies behind shows through, brightened
			// by the light it catches
			c = c.Mul(1 - 0.25*a).Add(lc.Hadamard(V(0.8, 0.85, 0.95)).Mul(0.55 * a))
		} else {
			const cw = 0.6
			aa := ax + (0.1+0.2*near)*math.Sin(t*1.2+k*1.7+ay*0.9)
			bb := ay - t*(0.6+0.5*near) + k*13.7
			ci, cj := math.Floor(aa/cw), math.Floor(bb/cw)
			hx, hy, hz := whash(ci, cj, k)
			if hx >= 0.02*amt {
				continue
			}
			lx := aa - (ci+0.2+0.6*hy)*cw
			ly := bb - (cj+0.2+0.6*hz)*cw
			r := math.Max(0.015, (0.45+near)/S)
			lc, lit := ws.dropLight(q)
			a := (1 - smoothstep(r*0.4, r, math.Sqrt(lx*lx+ly*ly))) * (0.45 + 0.5*near) * (0.5 + 0.5*lit)
			// a flake is lit like a little white ball, a bit see-through
			c = c.Mul(1 - 0.7*a).Add(lc.Mul(0.8 * a))
		}
	}
	return c
}
