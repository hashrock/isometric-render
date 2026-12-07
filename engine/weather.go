package engine

import "math"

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

// WeatherLayers is how many depth layers the drops fall in.
const WeatherLayers = 12

// WeatherSetup is what drawing weather in a view needs; the shader gets
// the same numbers, so the CPU and the GPU draw the same drops.
type WeatherSetup struct {
	Code, Amount float64
	Spacing      float64    // world depth between layers
	First        float64    // index of the first layer
	Anchor       [2]float64 // the focus in screen units, so drops stay put as the view pans
	FocusDepth   float64    // the focus's depth along the view
}

// Setup returns the weather setup for a view of world w.
func (wt Weather) Setup(v *View, w *World) WeatherSetup {
	ws := WeatherSetup{Code: wt.Code(), Amount: wt.Amount}
	if ws.Amount <= 0 {
		ws.Amount = 0.6
	}
	ws.Spacing = math.Max(float64(w.W+w.D+w.H)/WeatherLayers, 1)
	f := v.Cam.Focus
	ws.FocusDepth = f.Dot(v.D)
	ws.First = math.Floor(ws.FocusDepth/ws.Spacing) - WeatherLayers/2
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

// Apply draws the weather over color c (linear, before exposure) at screen
// units ox, oy from the center, over a surface at depth hit (relative to
// the focus; -Inf for the sky), at time t. S is pixels per screen unit.
func (ws *WeatherSetup) Apply(c Vec3, ox, oy, hit, S, t, exposure float64) Vec3 {
	if ws.Code == 0 {
		return c
	}
	ax, ay := ws.Anchor[0]+ox, ws.Anchor[1]+oy
	hitW := hit + ws.FocusDepth
	inv := 1 / math.Max(exposure, 1e-3)
	if ws.Code == 1 {
		c = c.Mul(1 - 0.12*ws.Amount)
	}
	for i := range WeatherLayers {
		k := ws.First + float64(i)
		if k*ws.Spacing <= hitW {
			continue
		}
		if ws.Code == 1 {
			const cw, ch, L = 0.5, 2.4, 0.9
			aa := ax - ay*0.1
			bb := ay - t*7 + k*13.7 // screen y grows downward: drops fall
			ci, cj := math.Floor(aa/cw), math.Floor(bb/ch)
			hx, hy, hz := whash(ci, cj, k)
			if hx >= 0.18*ws.Amount {
				continue
			}
			lx := aa - (ci+0.2+0.6*hy)*cw
			ly := bb - (cj+0.1+0.5*hz)*ch
			if ly <= 0 || ly >= L {
				continue
			}
			wd := math.Max(0.02, 0.9/S)
			a := (1 - smoothstep(wd*0.5, wd, math.Abs(lx))) * 0.6 * ly / L
			c = c.Lerp(V(0.78, 0.84, 0.95).Mul(inv), a)
		} else {
			const cw = 0.6
			aa := ax + 0.18*math.Sin(t*1.2+k*1.7+ay*0.9)
			bb := ay - t*0.9 + k*13.7
			ci, cj := math.Floor(aa/cw), math.Floor(bb/cw)
			hx, hy, hz := whash(ci, cj, k)
			if hx >= 0.12*ws.Amount {
				continue
			}
			lx := aa - (ci+0.2+0.6*hy)*cw
			ly := bb - (cj+0.2+0.6*hz)*cw
			r := math.Max(0.04, 1.4/S)
			a := (1 - smoothstep(r*0.5, r, math.Sqrt(lx*lx+ly*ly))) * 0.9
			c = c.Lerp(V(1, 1, 1).Mul(inv), a)
		}
	}
	return c
}
