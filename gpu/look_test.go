package gpu

import (
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hashrock/isometric-render/engine"
)

// TestLook: each look changes the picture, and none leaves it as it was.
func TestLook(t *testing.T) {
	sc := engine.TownScene()
	sc.Camera.Zoom = 14
	L := sc.Lighter(engine.QualityDraft)
	lm := L.Bake()
	const w, h = 480, 320
	fr := engine.Render(L.W, lm, sc.Env, sc.Camera, engine.RenderOpts{W: w, H: h, SSAA: 1, Time: 1.3})
	bmp := ui.NewBitmap(fr.Img)
	for _, name := range engine.LookNames {
		got := ui.Render(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, box ui.Rect) {
				p.Image(bmp, box, ui.FillBox)
				DrawLook(p, box, engine.Look{Name: name, Amount: 1}, 1.3)
			})
		}, w, h, 1)
		if name != "" {
			save("look-"+name, got)
		}
		var d float64
		for j := 0; j < len(got.Pix); j += 4 {
			for c := range 3 {
				d += math.Abs(float64(fr.Img.Pix[j+c]) - float64(got.Pix[j+c]))
			}
		}
		d /= 3 * w * h
		t.Logf("%q: changes %.2f", name, d)
		if (name == "") != (d < 0.5) {
			t.Fatalf("look %q changes the picture by %.2f", name, d)
		}
	}
}
