package gpu

import (
	"image"
	"image/png"
	"math"
	"os"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hashrock/isometric-render/engine"
)

func save(name string, img image.Image) {
	if os.Getenv("SHOTS") == "" {
		return
	}
	os.MkdirAll("../out/gpu", 0o755)
	f, _ := os.Create("../out/gpu/" + name + ".png")
	defer f.Close()
	png.Encode(f, img)
}

// shade renders scene sc through the shader, with MyGo's CPU renderer
// running it as the GPU would, w×h at scale 1.
func shade(sc *engine.Scene, lm *engine.Lightmap, L *engine.Lighter, w, h int) *image.RGBA {
	var r Renderer
	sp, _ := sc.Sprites()
	r.Upload(lm, sc.World, lm, L, sp)
	return ui.Render(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, box ui.Rect) {
			r.Draw(p, box, Frame{Cam: sc.Camera, Env: sc.Env, Entities: sc.Entities, Sprites: sp, Lighter: L})
		})
	}, w, h, 1)
}

// TestMatchesCPU compares the shader's picture with the CPU renderer's.
func TestMatchesCPU(t *testing.T) {
	sc := engine.DemoScene(20)
	sc.Env.Bloom = 0 // the shader glows differently
	const w, h = 200, 130
	sc.Camera.Zoom = 7
	for _, angle := range []float64{0, 90} {
		sc.Camera.Angle = angle
		L := sc.Lighter(engine.QualityDraft)
		lm := L.Bake()
		fr := engine.Render(sc.World, lm, sc.Env, sc.Camera, engine.RenderOpts{W: w, H: h, SSAA: 1})
		cpu := fr.Img
		sp, _ := sc.Sprites()
		engine.Composite(cpu, fr, L, sc.Entities, sp, 0)
		var empty engine.Lighter
		_ = empty
		got := shade(sc, lm, L, w, h)
		if got.Bounds().Dx() != w {
			t.Fatalf("shader image %v", got.Bounds())
		}
		save("cpu"+itoa(angle), cpu)
		save("gpu"+itoa(angle), got)
		// compare pixels, ignoring the sky gradient's slight offsets
		var sum float64
		bad := 0
		for i := 0; i < len(cpu.Pix); i += 4 {
			d := 0.0
			for c := range 3 {
				d += math.Abs(float64(cpu.Pix[i+c]) - float64(got.Pix[i+c]))
			}
			d /= 3
			sum += d
			if d > 40 {
				bad++
			}
		}
		mean := sum / float64(w*h)
		t.Logf("angle %v: mean difference %.2f, %d pixels far off", angle, mean, bad)
		if mean > 6 || bad > w*h/50 {
			t.Fatalf("angle %v: the shader differs from the CPU renderer (mean %.2f, %d far off)", angle, mean, bad)
		}
	}
}

func itoa(f float64) string {
	return string(rune('0'+int(f)/90)) + "q"
}

func TestContactShadow(t *testing.T) {
	sc := engine.NewScene(8, 8, 4)
	sc.World.Fill(0, 0, 0, 7, 7, 0, engine.BWhite)
	sc.Defs = []engine.SpriteDef{{Name: "hero", Src: "builtin:hero", Layout: "rpgmaker", PPU: 12}}
	sc.Entities = []engine.Entity{{Name: "h", Sprite: "hero", Pos: engine.V(4.5, 4.5, 1), Facing: 90}}
	sc.Camera = engine.Camera{Focus: engine.V(4, 4, 1), Zoom: 30}
	L := sc.Lighter(engine.QualityDraft)
	lm := L.Bake()
	img := shade(sc, lm, L, 160, 120)
	save("shadow", img)
	v := sc.Camera.Bind(160, 120)
	// beside the feet, toward the viewer (in front of the sprite)
	x, y, _ := v.Project(engine.V(4.58, 4.58, 1))
	near := img.RGBAAt(int(x), int(y))
	x, y, _ = v.Project(engine.V(5.7, 4.5, 1))
	far := img.RGBAAt(int(x), int(y))
	if int(near.G)+10 > int(far.G) {
		t.Fatalf("no contact shadow: near %v far %v", near, far)
	}
}

// TestPartsMatchCPU renders the sample scenes, full of parts and prefabs,
// with the shader and the CPU renderer.
func TestPartsMatchCPU(t *testing.T) {
	for _, name := range []string{"room", "town"} {
		sc := engine.Sample(name)
		sc.Env.Bloom = 0
		const w, h = 220, 150
		sc.Camera.Zoom *= 0.3
		L := sc.Lighter(engine.QualityDraft)
		lm := L.Bake()
		fr := engine.Render(L.W, lm, sc.Env, sc.Camera, engine.RenderOpts{W: w, H: h, SSAA: 1})
		sc.Entities = nil
		got := shadeWorld(sc, L.W, lm, L, w, h)
		save(name+"-cpu", fr.Img)
		save(name+"-gpu", got)
		var sum float64
		for i := 0; i < len(got.Pix); i += 4 {
			for c := range 3 {
				sum += math.Abs(float64(fr.Img.Pix[i+c]) - float64(got.Pix[i+c]))
			}
		}
		mean := sum / float64(3*w*h)
		t.Logf("%s: mean difference %.2f", name, mean)
		if mean > 6 {
			t.Fatalf("%s: the shader differs from the CPU renderer (mean %.2f)", name, mean)
		}
	}
}

func shadeWorld(sc *engine.Scene, world *engine.World, lm *engine.Lightmap, L *engine.Lighter, w, h int) *image.RGBA {
	var r Renderer
	sp, _ := sc.Sprites()
	r.Upload(lm, world, lm, L, sp)
	return ui.Render(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, box ui.Rect) {
			r.Draw(p, box, Frame{Cam: sc.Camera, Env: sc.Env, Sprites: sp, Lighter: L})
		})
	}, w, h, 1)
}
