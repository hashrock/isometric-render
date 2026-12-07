package editor

import (
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hashrock/isometric-render/engine"
)

// Export sizes and qualities, as the export panel offers them.
var (
	exportSizes     = []string{"1×", "2×", "4K"}
	exportQualities = []string{"Draft", "High", "Ultra"}
)

// exportSize returns the picture size for a size choice: the viewport's,
// twice it, or 3840 wide with the viewport's shape.
func (e *Editor) exportSize(choice int) (int, int) {
	vw, vh := max(e.viewPx[0], 64), max(e.viewPx[1], 64)
	switch choice {
	case 1:
		return vw * 2, vh * 2
	case 2:
		return 3840, int(math.Round(3840 * float64(vh) / float64(vw)))
	}
	return vw, vh
}

// Export renders the scene as it shows now (camera, light, sprites) to a
// PNG at path, at a size and quality choice, in the background, with its
// progress in the toolbar.
func (e *Editor) Export(path string, size, quality int) {
	w, h := e.exportSize(size)
	q := []engine.Quality{engine.QualityDraft, engine.QualityHigh, engine.QualityUltra}[quality]
	ssaa := 2
	if quality == 2 {
		ssaa = 3
	}
	cam := e.Scene.Camera
	cam.Zoom *= float64(w) / float64(max(e.viewPx[0], 64))
	world := e.built.Clone()
	env := e.Scene.Env
	lights := append([]engine.PointLight(nil), e.Scene.Lights...)
	ents := append([]engine.Entity(nil), e.Scene.Entities...)
	sprites, _ := e.Scene.Sprites()
	outline, now, weather := e.outline.Peek(), e.now, e.Scene.Weather
	e.exporting.Set(0)
	run := func(report func(float64)) (image.Image, error) {
		L := engine.NewLighter(world, env, lights, q)
		stop := make(chan bool)
		go func() {
			t := time.NewTicker(150 * time.Millisecond)
			defer t.Stop()
			for {
				select {
				case <-stop:
					return
				case <-t.C:
					report(L.Progress() * 0.9)
				}
			}
		}()
		lm := L.Bake()
		close(stop)
		report(0.92)
		fr := engine.Render(world, lm, env, cam, engine.RenderOpts{W: w, H: h, SSAA: ssaa, Outline: outline, Time: now, Weather: weather})
		img := image.NewRGBA(fr.Img.Bounds())
		copy(img.Pix, fr.Img.Pix)
		engine.Composite(img, fr, L, ents, sprites, now)
		return img, writePNG(path, img)
	}
	finish := func(err error, took time.Duration) {
		e.exporting.Set(-1)
		if err != nil {
			e.toast("Export failed: " + err.Error())
			return
		}
		e.toast(fmt.Sprintf("Exported %s (%d×%d, %s) in %.1fs", filepath.Base(path), w, h, exportQualities[quality], took.Seconds()))
	}
	t0 := time.Now()
	if e.Sync || e.ctx == nil {
		_, err := run(func(float64) {})
		finish(err, time.Since(t0))
		return
	}
	go func() {
		_, err := run(func(p float64) { e.ctx.Post(func() { e.exporting.Set(p) }) })
		e.ctx.Post(func() { finish(err, time.Since(t0)) })
	}()
}

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// exportButton is the toolbar's Export button and its panel.
func (e *Editor) exportButton() {
	btn := ui.Button(func() string {
		if p := e.exporting.Get(); p >= 0 {
			return fmt.Sprintf("Exporting %d%%", int(p*100))
		}
		return "Export…"
	}).Label("Export").OnClick(func() {
		if e.exporting.Peek() < 0 {
			e.exportOpen.Set(!e.exportOpen.Peek())
		}
	})
	ui.Popover(btn, e.exportOpen, func(panel ui.Element) {
		ui.Column().Style(s.Width(260), s.Gap(8), s.Padding(4)).Children(func() {
			ui.Text("Export PNG").Style(s.FontSize(13), s.FontWeight(s.Bold))
			ui.Text("Size").Style(small)
			ui.Segmented(e.expSize, exportSizes...).Label("Export size").Style(s.Width(s.Fill))
			ui.Text("Light quality").Style(small)
			ui.Segmented(e.expQ, exportQualities...).Label("Export quality").Style(s.Width(s.Fill))
			ui.Text(func() string {
				w, h := e.exportSize(e.expSize.Get())
				note := []string{"quick, the editor's draft light", "the editor's refined light", "finer light, two real bounces: takes a while"}[e.expQ.Get()]
				return fmt.Sprintf("%d × %d px — %s", w, h, note)
			}).Style(small)
			ui.PrimaryButton("Export PNG…").Style(s.Width(s.Fill)).OnClick(func() {
				e.exportOpen.Set(false)
				name := "scene.png"
				if e.Path != "" {
					name = strings.TrimSuffix(filepath.Base(e.Path), filepath.Ext(e.Path)) + ".png"
				}
				p, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Title: "Export PNG", DefaultPath: name,
					Filters: []mygo.FileFilter{{Name: "PNG images", Extensions: []string{"png"}}}})
				if err != nil || p == "" {
					return
				}
				e.Export(p, e.expSize.Peek(), e.expQ.Peek())
			})
		})
	})
}
