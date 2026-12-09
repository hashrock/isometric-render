package engine

// Look is how the finished picture is treated, as a camera and its film
// would: grain, a darkening toward the corners, colors pushed warm or
// cool, a glow around bright things, a blur above and below a sharp band
// (as a miniature photographed close up). It works on the picture, not
// on the light: changing it costs nothing.
type Look struct {
	Name   string  `json:"name"`   // one of LookNames, "" for none
	Amount float64 `json:"amount"` // 0..1, how strongly
	// Tilt is a tilt-shift of its own, whatever the look: 0..1, how
	// soft the picture gets above and below a sharp band
	Tilt float64 `json:"tilt,omitempty"`
}

// TiltMax and TiltBand are the blur of a Tilt of 1, in DIPs, and the
// sharp band's half height then, of the picture's.
const (
	TiltMax  = 7.0
	TiltBand = 0.13
)

// LookParams are the numbers a look comes to. Colors are on the screen's
// scale (sRGB), 0..1.
type LookParams struct {
	Saturation, Contrast float64
	Fade                 float64 // how far blacks are lifted toward FadeColor
	FadeColor            Vec3
	Warmth               float64 // toward orange (+) or blue (−)
	Shadows, Highlights  Vec3    // tints added to the dark and the bright
	Vignette             float64 // darkening toward the corners
	Grain                float64 // film grain
	Aberration           float64 // red and blue fringes toward the edges, in DIPs
	Bloom                float64 // glow around bright things
	BloomThreshold       float64 // how bright a thing glows from
	BloomTint            Vec3
	BloomRadius          float64 // in DIPs
	Tilt                 float64 // blur above and below the sharp band, in DIPs
	TiltBand             float64 // the sharp band's half height, of the picture's
	Leak                 float64 // a warm light leaking in at a corner
	LeakColor            Vec3
	Letterbox            float64 // black bars, of the picture's height each
	VHS                  float64 // played from a worn tape: lines astray, colors smeared, noise
}

// LookNames are the looks, in the order the editor shows them.
var LookNames = []string{"", "film", "dream", "cinema", "vhs"}

var neutralLook = LookParams{Saturation: 1, Contrast: 1, BloomThreshold: 1, BloomTint: V(1, 1, 1), BloomRadius: 12, TiltBand: 0.5}

var looks = map[string]LookParams{
	// a warm, faded photograph on old film
	"film": {Saturation: 0.82, Contrast: 1.04, Fade: 0.2, FadeColor: sHex("#2a2030"), Warmth: 0.5,
		Shadows: V(-0.02, 0.02, 0.05), Highlights: V(0.06, 0.03, -0.03), Vignette: 0.45, Grain: 0.07,
		Aberration: 0.8, Bloom: 0.35, BloomThreshold: 0.62, BloomTint: V(1, 0.8, 0.6), BloomRadius: 14,
		Leak: 0.22, LeakColor: sHex("#ff8a3d"), TiltBand: 0.5},
	// soft and pastel, glowing, as a remembered afternoon
	"dream": {Saturation: 0.92, Contrast: 0.92, Fade: 0.18, FadeColor: sHex("#5a4a78"), Warmth: 0.1,
		Shadows: V(0, 0.01, 0.07), Highlights: V(0.07, 0.02, 0.05), Vignette: 0.25, Grain: 0.025,
		Aberration: 1.4, Bloom: 0.75, BloomThreshold: 0.5, BloomTint: V(1, 0.85, 0.95), BloomRadius: 18,
		Tilt: 3, TiltBand: 0.28, Leak: 0.12, LeakColor: sHex("#ff9ad5")},
	// teal shadows and orange light, between black bars
	"cinema": {Saturation: 0.95, Contrast: 1.15, Fade: 0.06, FadeColor: sHex("#0d2028"), Warmth: 0.15,
		Shadows: V(-0.04, 0.03, 0.07), Highlights: V(0.08, 0.03, -0.05), Vignette: 0.5, Grain: 0.04,
		Aberration: 0.5, Bloom: 0.4, BloomThreshold: 0.6, BloomTint: V(1, 0.75, 0.5), BloomRadius: 16,
		TiltBand: 0.5, Letterbox: 0.1},
	// a home video from the nineties, played once too often
	"vhs": {Saturation: 1.12, Contrast: 1.08, Fade: 0.1, FadeColor: sHex("#1a1430"), Warmth: 0.2,
		Shadows: V(0.01, -0.01, 0.04), Highlights: V(0.04, 0.02, -0.02), Vignette: 0.4, Grain: 0.03,
		Aberration: 0.6, Bloom: 0.45, BloomThreshold: 0.55, BloomTint: V(1, 0.9, 0.85), BloomRadius: 8,
		TiltBand: 0.5, VHS: 1},
}

// On reports whether the look changes the picture.
func (l Look) On() bool { return l.Graded() || l.Tilt > 0 }

// Graded reports whether the look has a style (not only its tilt).
func (l Look) Graded() bool { _, ok := looks[l.Name]; return ok && l.Amount > 0 }

// withTilt adds the look's own tilt to p: the stronger blur wins.
func (l Look) withTilt(p LookParams) LookParams {
	if t := min(max(l.Tilt, 0), 1) * TiltMax; t > p.Tilt {
		p.Tilt, p.TiltBand = t, TiltBand
	}
	return p
}

// Params returns the numbers of the look at its amount: none at 0, the
// look's own at 1.
func (l Look) Params() LookParams {
	p, ok := looks[l.Name]
	if !ok {
		return l.withTilt(neutralLook)
	}
	k := min(max(l.Amount, 0), 1)
	n := neutralLook
	f := func(a, b float64) float64 { return a + (b-a)*k }
	v := func(a, b Vec3) Vec3 { return a.Lerp(b, k) }
	return l.withTilt(LookParams{
		Saturation: f(n.Saturation, p.Saturation), Contrast: f(n.Contrast, p.Contrast),
		Fade: f(0, p.Fade), FadeColor: p.FadeColor, Warmth: f(0, p.Warmth),
		Shadows: v(Vec3{}, p.Shadows), Highlights: v(Vec3{}, p.Highlights),
		Vignette: f(0, p.Vignette), Grain: f(0, p.Grain), Aberration: f(0, p.Aberration),
		Bloom: f(0, p.Bloom), BloomThreshold: p.BloomThreshold, BloomTint: p.BloomTint, BloomRadius: p.BloomRadius,
		Tilt: f(0, p.Tilt), TiltBand: p.TiltBand,
		Leak: f(0, p.Leak), LeakColor: p.LeakColor, Letterbox: f(0, p.Letterbox), VHS: f(0, p.VHS),
	})
}

// sHex reads a color as the screen shows it (sRGB, not made linear).
func sHex(s string) Vec3 {
	s = s[1:]
	var v [3]float64
	for i := range 3 {
		v[i] = float64(hexByte(s[2*i])<<4|hexByte(s[2*i+1])) / 255
	}
	return Vec3{v[0], v[1], v[2]}
}
