package gpu

import (
	_ "embed"
	"image"
	"image/draw"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
	"github.com/hashrock/isometric-render/engine"
)

// The look (engine.Look) drawn over a picture already on the screen: each
// pass reads what is behind it.

//go:embed post_tilt.kage
var tiltSource string

//go:embed post_bloom.kage
var bloomSource string

//go:embed post_grade.kage
var gradeSource string

//go:embed post_vhs.kage
var vhsSource string

var (
	tiltShader  = shader.MustCompile(tiltSource)
	bloomShader = shader.MustCompile(bloomSource)
	gradeShader = shader.MustCompile(gradeSource)
	vhsShader   = shader.MustCompile(vhsSource)
)

// DrawLook treats the picture in r, in DIPs of p, with look l at time t
// (seconds: the grain and the light leak move).
func DrawLook(p *ui.Painter, r ui.Rect, l engine.Look, t float64) {
	if !l.On() {
		return
	}
	k := l.Params()
	if k.Tilt > 0.3 {
		tiltShader.Draw(p, r, shader.Options{BackdropBlur: float32(k.Tilt),
			Uniforms: map[string]any{"Band": []float32{0.55, float32(k.TiltBand)}}})
	}
	if k.Bloom > 0.01 {
		bloomShader.Draw(p, r, shader.Options{BackdropBlur: float32(k.BloomRadius),
			Uniforms: map[string]any{"Bloom": []float32{float32(k.Bloom), float32(k.BloomThreshold), 0, 0}, "Tint": vec(k.BloomTint)}})
	}
	if k.VHS > 0.01 {
		vhsShader.Draw(p, r, shader.Options{Uniforms: map[string]any{
			"Time": float32(t), "VHS": []float32{float32(k.VHS), 0, 0, 0}}})
	}
	if !l.Graded() {
		return // a tilt alone
	}
	gradeShader.Draw(p, r, shader.Options{Uniforms: map[string]any{
		"Time":       float32(t),
		"Grade":      []float32{float32(k.Saturation), float32(k.Contrast), float32(k.Fade), float32(k.Warmth)},
		"FadeColor":  vec(k.FadeColor),
		"Shadows":    vec(k.Shadows),
		"Highlights": vec(k.Highlights),
		"Lens":       []float32{float32(k.Vignette), float32(k.Grain), float32(k.Aberration), float32(k.Letterbox)},
		"Leak":       []float32{float32(k.LeakColor.X), float32(k.LeakColor.Y), float32(k.LeakColor.Z), float32(k.Leak)},
	}})
}

// ApplyLook returns img treated with look l at time t, as DrawLook treats
// a view of the picture scale pixels to the DIP (blurs and fringes are in
// DIPs): drawn on the CPU, for pictures written to files.
func ApplyLook(img *image.RGBA, l engine.Look, t, scale float64) *image.RGBA {
	if !l.On() {
		return img
	}
	b := img.Bounds()
	scale = max(scale, 0.25)
	w, h := int(math.Round(float64(b.Dx())/scale)), int(math.Round(float64(b.Dy())/scale))
	bmp := ui.NewBitmap(img)
	got := ui.Render(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Image(bmp, r, ui.FillBox)
			DrawLook(p, r, l, t)
		})
	}, w, h, float32(scale))
	// the same size as img, whatever the rounding
	out := image.NewRGBA(b)
	copy(out.Pix, img.Pix)
	draw.Draw(out, b, got, image.Point{}, draw.Src)
	return out
}
