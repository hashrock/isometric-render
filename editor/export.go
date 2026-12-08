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
	"github.com/hashrock/isometric-render/gpu"
)

// Export sizes and qualities, as the export panel offers them.
var (
	exportSizes     = []string{"1×", "2×", "4K"}
	exportQualities = []string{"Draft", "High", "Ultra"}
	exportFormats   = []string{"PNG", "GIF"}
	gifLengths      = []float64{1, 2, 4} // seconds
)

// gifFPS is the frame rate of GIF exports.
const gifFPS = 12.5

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
func (e *Editor) Export(path string, size, quality int) { e.export(path, size, quality, 0) }

// ExportGIF is Export as a looping GIF of secs seconds from now.
func (e *Editor) ExportGIF(path string, size, quality int, secs float64) {
	e.export(path, size, quality, secs)
}

func (e *Editor) export(path string, size, quality int, secs float64) {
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
	// the look as the viewport shows it: its DIPs, in the picture's pixels
	look, lookScale := e.Scene.Look, float64(w)/float64(max(e.viewRect.W, 64))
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
					if secs > 0 {
						report(L.Progress() * 0.5)
					} else {
						report(L.Progress() * 0.9)
					}
				}
			}
		}()
		lm := L.Bake()
		close(stop)
		if secs > 0 {
			// an animation: the bake is the first half of the work
			n := max(int(math.Round(secs*gifFPS)), 2)
			frames := engine.AnimFrames(L, lm, engine.Anim{Env: env, Cam: cam, Entities: ents, Sprites: sprites, Frames: n, FPS: gifFPS,
				Opts: engine.RenderOpts{W: w, H: h, SSAA: min(ssaa, 2), Outline: outline, Time: now, Weather: weather}},
				func(done, total int) { report(0.5 + 0.45*float64(done)/float64(total)) })
			for i, f := range frames {
				frames[i] = gpu.ApplyLook(f, look, now+float64(i)/gifFPS, lookScale)
			}
			report(0.97)
			f, err := os.Create(path)
			if err != nil {
				return nil, err
			}
			if err := engine.WriteGIF(f, frames, gifFPS); err != nil {
				f.Close()
				return nil, err
			}
			return frames[0], f.Close()
		}
		report(0.92)
		fr := engine.Render(world, lm, env, cam, engine.RenderOpts{W: w, H: h, SSAA: ssaa, Outline: outline, Time: now, Weather: weather, Lights: L.Sources()})
		img := image.NewRGBA(fr.Img.Bounds())
		copy(img.Pix, fr.Img.Pix)
		engine.Composite(img, fr, L, ents, sprites, now)
		img = gpu.ApplyLook(img, look, now, lookScale)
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
	btn := ui.Button("").Label("Export").Tooltip("Export a PNG or GIF").Style(s.Height(30)).OnClick(func() {
		if e.exporting.Peek() < 0 {
			e.exportOpen.Set(!e.exportOpen.Peek())
		}
	}).Children(func() {
		ui.Icon(icon("image-down")).Style(s.Width(16), s.Height(16))
		ui.Text(func() string {
			if p := e.exporting.Get(); p >= 0 {
				return fmt.Sprintf("%d%%", int(p*100))
			}
			return "Export"
		}).Style(s.NoWrap(true))
	})
	ui.Popover(btn, e.exportOpen, func(panel ui.Element) {
		ui.Column().Style(s.Width(260), s.Gap(8), s.Padding(4)).Children(func() {
			ui.Text("Export").Style(s.FontSize(13), s.FontWeight(s.Bold))
			ui.Segmented(e.expFmt, exportFormats...).Label("Export format").Style(s.Width(s.Fill))
			ui.Text("Size").Style(small)
			ui.Segmented(e.expSize, exportSizes...).Label("Export size").Style(s.Width(s.Fill))
			ui.Text("Light quality").Style(small)
			ui.Segmented(e.expQ, exportQualities...).Label("Export quality").Style(s.Width(s.Fill))
			ui.Text(func() string {
				w, h := e.exportSize(e.expSize.Get())
				note := []string{"quick, the editor's draft light", "the editor's refined light", "finer light, two real bounces: takes a while"}[e.expQ.Get()]
				return fmt.Sprintf("%d × %d px — %s", w, h, note)
			}).Style(small)
			ui.Show(func() bool { return e.expFmt.Get() == 1 }, func() {
				ui.Text("Length").Style(small)
				ui.Segmented(e.expLen, "1 s", "2 s", "4 s").Label("GIF length").Style(s.Width(s.Fill))
				ui.Text(func() string {
					n := int(math.Round(gifLengths[e.expLen.Get()] * gifFPS))
					return fmt.Sprintf("%d frames, looping: animated parts, weather and sprites move", n)
				}).Style(small)
			})
			ui.PrimaryButton(func() string { return "Export " + exportFormats[e.expFmt.Get()] + "…" }).Label("Export file").Style(s.Width(s.Fill)).OnClick(func() {
				e.exportOpen.Set(false)
				gif := e.expFmt.Peek() == 1
				ext, kind := ".png", "PNG images"
				if gif {
					ext, kind = ".gif", "GIF animations"
				}
				name := "scene" + ext
				if e.Path != "" {
					name = strings.TrimSuffix(filepath.Base(e.Path), filepath.Ext(e.Path)) + ext
				}
				p, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Title: "Export " + exportFormats[e.expFmt.Peek()], DefaultPath: name,
					Filters: []mygo.FileFilter{{Name: kind, Extensions: []string{ext[1:]}}}})
				if err != nil || p == "" {
					return
				}
				if gif {
					e.ExportGIF(p, e.expSize.Peek(), e.expQ.Peek(), gifLengths[e.expLen.Peek()])
				} else {
					e.Export(p, e.expSize.Peek(), e.expQ.Peek())
				}
			})
		})
	})
}
