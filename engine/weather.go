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

// Drops are placed in the world: each cell of a grid over the scene may
// hold one, and the grid slides down as time goes, so the drops fall. A
// pixel follows its line of sight through the grid's cells, from what it
// sees up to the top of the air, and draws the drops the line passes
// close to. So rain and snow turn with the camera, near ones pass in
// front of far ones, and blocks hide the ones behind them.

// WeatherSteps is the most cells a pixel looks through.
const WeatherSteps = 40

// Rain falls this fast (cells a second), straight down unless it slants
// (cells sideways a cell down), its streaks this long; snow falls this
// fast.
const (
	rainSpeed, rainSlantX, rainSlantY, rainLen = 18.0, 0, 0, 0.8
	rainOdds, snowOdds                         = 1.28, 2.0 // drops a cell
	snowSpeed                                  = 0.7
)

// weatherCell is how big the grid's cells are: a drop is wholly in its
// cell, so a cell is all a pixel need look at for it.
const weatherCell = 2

// weatherWrap keeps the grid's slide small enough for the shader's
// floats.
const weatherWrap = 4096

// WeatherSetup is what drawing weather in a view needs; the shader gets
// the same numbers, so the CPU and the GPU draw the same drops.
type WeatherSetup struct {
	Code, Amount float64
	Top          float64 // the top of the air: drops fall below it, a little over the highest thing
	Span         float64 // half the world's depth: near drops are drawn brighter
	FocusDepth   float64 // the focus's depth along the view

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
	ws := WeatherSetup{Code: wt.Code(), Amount: wt.amount()}
	ws.Span = math.Max(float64(w.W+w.D+w.H)/2, 1)
	f := v.Cam.Focus
	ws.FocusDepth = f.Dot(v.D)
	ws.Focus, ws.ViewD = f, v.D
	if ws.Code != 0 && w != nil {
		ws.Tops, ws.W, ws.D = ColumnTops(w), w.W, w.D
		// the air reaches a few cells over the highest thing
		top := int32(0)
		for _, h := range ws.Tops {
			top = max(top, h)
		}
		ws.Top = float64(top) + 4
	}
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

// Level is how much weather there is: when unset, a light rain (0.2)
// or a fair snow (0.6).
func (wt Weather) Level() float64 { return wt.amount() }

// amount is Level.
func (wt Weather) amount() float64 {
	if wt.Amount <= 0 {
		if wt.Kind == "rain" {
			return 0.2
		}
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
// third of a cell high, and is seen on the surface below it along vd.
func Bounce(p, vd Vec3, t, amt float64) float64 {
	const g, period, top = 0.5, 0.7, 0.32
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
			x := (i+0.25+0.5*h1)*g + math.Cos(a)*0.16*u
			y := (j+0.25+0.5*h2)*g + math.Sin(a)*0.16*u
			d := math.Hypot(p.X-(x-vd.X/vd.Z*h), p.Y-(y-vd.Y/vd.Z*h))
			best = math.Max(best, 1-smoothstep(0.03, 0.055, d))
		}
	}
	return best
}

// Splash is how bright a raindrop's splash is at p on a surface open to
// the rain at time t: rings that spread and fade where drops land, one
// place in each half-cell square, at random moments; a ring spreads past
// its square, so the squares around are looked at too.
func Splash(p Vec3, t, amt float64) float64 {
	const g, period = 0.5, 0.7
	bi, bj := math.Floor(p.X/g), math.Floor(p.Y/g)
	best := 0.0
	for dj := -1.0; dj <= 1; dj++ {
		for di := -1.0; di <= 1; di++ {
			i, j := bi+di, bj+dj
			h0, h1, h2 := whash(i, j, 7.1)
			ph := fract(t/period + h0)
			n := math.Floor(t/period + h0)
			on, _, _ := whash(i, j, n)
			if on >= 0.55*amt {
				continue
			}
			cx, cy := (i+0.25+0.5*h1)*g, (j+0.25+0.5*h2)*g
			d := math.Hypot(p.X-cx, p.Y-cy)
			r := 0.04 + 0.28*ph
			ring := 1 - smoothstep(0, 0.045, math.Abs(d-r))
			best = math.Max(best, ring*(1-ph)*(1-ph))
		}
	}
	return best
}

// Apply draws the weather over color c (linear, before exposure) seen
// along the line of sight through p (a point on it, as View.Ray gives),
// over a surface at depth hit (relative to the focus, larger nearer; -Inf
// for the sky), at time t. S is pixels per world unit. The air thickens
// with distance (grey-blue in rain, white in snow), and drops in front of
// the surface are drawn: streaks of rain, flakes of snow.
func (ws *WeatherSetup) Apply(c Vec3, hit, S, t, exposure float64, p Vec3) Vec3 {
	if ws.Code == 0 {
		return c
	}
	amt := ws.Amount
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
	D := ws.ViewD
	pd := p.Dot(D)
	// the line of sight, p + D·s, from what the pixel sees, or the
	// ground's level where it sees nothing, up to the top of the air
	s0 := -p.Z / D.Z
	if !math.IsInf(hit, -1) {
		s0 = hit + ws.FocusDepth - pd
	}
	s1 := (ws.Top - p.Z) / D.Z
	if s1 <= s0 {
		return c
	}
	// the grid is sheared along the rain's slant and slid down by time:
	// in it a drop stands still
	var sx, sy, slide, odds float64
	if ws.Code == 1 {
		sx, sy = rainSlantX, rainSlantY
		slide = math.Mod(t*rainSpeed, weatherWrap)
		odds = rainOdds * amt
	} else {
		slide = math.Mod(t*snowSpeed, weatherWrap)
		odds = snowOdds * amt
	}
	const G = weatherCell
	toGrid := func(q Vec3) Vec3 { return Vec3{(q.X + sx*q.Z) / G, (q.Y + sy*q.Z) / G, (q.Z + slide) / G} }
	toWorld := func(g Vec3) Vec3 {
		z := g.Z*G - slide
		return Vec3{g.X*G - sx*z, g.Y*G - sy*z, z}
	}
	o := toGrid(p.Add(D.Mul(s0)))
	d := [3]float64{(D.X + sx*D.Z) / G, (D.Y + sy*D.Z) / G, D.Z / G}
	og := [3]float64{o.X, o.Y, o.Z}
	var cell [3]float64
	var next, step [3]float64
	for i := range 3 {
		cell[i] = math.Floor(og[i])
		switch {
		case d[i] > 0:
			step[i], next[i] = (cell[i]+1-og[i])/d[i], 1/d[i]
		case d[i] < 0:
			step[i], next[i] = (cell[i]-og[i])/d[i], -1/d[i]
		default:
			step[i], next[i] = math.Inf(1), math.Inf(1)
		}
	}
	dir := [3]float64{math.Copysign(1, d[0]), math.Copysign(1, d[1]), math.Copysign(1, d[2])}
	dv := Vec3{d[0], d[1], d[2]}
	dd := dv.Dot(dv)
	dxy2 := max(d[0]*d[0]+d[1]*d[1], 1e-12)
	invDxy := 1 / math.Sqrt(dxy2)
	wd := math.Max(0.015, 0.8/S)
	rad := math.Max(0.06, 1.5/S)
	// how much the drops cover, and where they are on the whole: they are
	// lit, and taken away under a roof, once, after (lights are many;
	// drops on one pixel few, and close)
	cover, seenW := 0.0, 0.0
	var seen Vec3
	sw1, cw1 := math.Sincos(t * 1.3)
	sw2, cw2 := math.Sincos(t * 1.1)
	enter := 0.0
	for range WeatherSteps {
		if s0+enter >= s1 {
			break
		}
		ax := 0
		if step[1] < step[ax] {
			ax = 1
		}
		if step[2] < step[ax] {
			ax = 2
		}
		cx, cy, cz := cell[0], cell[1], cell[2]
		h0, h1, h2 := whash(cx, cy, cz)
		for j := 0.0; j < odds; j++ {
			// a cell holds a drop for each whole of the odds, and maybe
			// one more, each placed by numbers stirred from the last's
			if j > 0 {
				h0, h1, h2 = fract(h1*31.7+0.137), fract(h2*31.7+0.137), fract(h0*31.7+0.137)
			}
			on := min(odds-j, 1)
			if h0 >= on {
				continue
			}
			v := h0 / on
			// the drop is near the line where the grid's line passes it:
			// worked out in the grid, a little off the world's under
			// the rain's slant
			if ws.Code == 1 {
				// a streak upright in the grid, its foot low enough that
				// its top is in the cell
				gx, gy, gz := cx+0.1+0.8*h1, cy+0.1+0.8*h2, cz+0.05+0.5*v
				rx, ry := gx-o.X, gy-o.Y
				at := (rx*d[0] + ry*d[1]) / dxy2 // where the line passes it
				dist := math.Abs(rx*d[1]-ry*d[0]) * invDxy * G
				u := (o.Z + d[2]*at - gz) / (rainLen / G)
				if at < 0 || dist >= wd || u < 0 || u > 1 {
					continue
				}
				q := toWorld(Vec3{gx, gy, gz + u*rainLen/G})
				near := min(max((pd+s0+at-ws.FocusDepth+span)/(2*span), 0), 1)
				al := (1 - smoothstep(wd*0.5, wd, dist)) * (0.35 + 0.45*near) * (1 - 0.75*u)
				cover = 1 - (1-cover)*(1-al)
				seen, seenW = seen.Add(q.Mul(al)), seenW+al
				continue
			}
			// a flake drifts about its place as it falls: swings of its
			// own size and moment
			r := rad * (0.7 + 0.6*fract(v*7.31))
			g := Vec3{cx + 0.15 + 0.7*h1 + 0.05*((2*fract(h1*17.3)-1)*sw1+(2*fract(h2*17.3)-1)*cw1),
				cy + 0.15 + 0.7*h2 + 0.05*((2*fract(h1*23.9)-1)*sw2+(2*fract(h2*23.9)-1)*cw2), cz + 0.1 + 0.8*v}
			rel := g.Sub(o)
			at := rel.Dot(dv) / dd
			off := rel.Sub(dv.Mul(at))
			if at < 0 || off.Dot(off)*G*G >= r*r {
				continue
			}
			dist := off.Len() * G
			q := toWorld(g)
			near := min(max((pd+s0+at-ws.FocusDepth+span)/(2*span), 0), 1)
			al := (1 - smoothstep(r*0.4, r, dist)) * (0.55 + 0.4*near)
			cover = 1 - (1-cover)*(1-al)
			seen, seenW = seen.Add(q.Mul(al)), seenW+al
		}
		enter = step[ax]
		cell[ax] += dir[ax]
		step[ax] += next[ax]
	}
	if at := seen.Mul(1 / max(seenW, 1e-9)); cover > 0 && !ws.covered(at) {
		lc, lit := ws.dropLight(at)
		al := cover * (0.5 + 0.5*lit)
		if ws.Code == 1 {
			// a drop is clear: what lies behind shows through,
			// brightened by the light it catches
			c = c.Mul(1 - 0.25*al).Add(lc.Hadamard(V(0.8, 0.85, 0.95)).Mul(0.55 * al))
		} else {
			// a flake is lit like a little white ball, a bit see-through
			c = c.Mul(1 - 0.7*al).Add(lc.Mul(0.8 * al))
		}
	}
	return c
}
