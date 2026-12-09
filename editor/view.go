package editor

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/game"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hashrock/isometric-render/engine"
)

var (
	fill      = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	panelBg   = s.Hex("#1b1e27")
	panelLine = s.Hex("#2a2f3c")
	textMain  = s.Hex("#e8eaf0")
	textDim   = s.Hex("#8d93a5")
	accent    = s.Hex("#5b8cff")
	heading   = s.Of(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(textDim), s.MarginTop(6))
	small     = s.Of(s.FontSize(11), s.TextColor(textDim))
	side      = s.Of(s.Width(252), s.Height(s.Fill), s.Background(panelBg), s.Padding(12), s.Gap(8), s.Overflow(s.Scroll))
)

// View builds the editor's window content.
func (e *Editor) View() {
	e.ctx = ui.Current()
	ui.Shortcut(ui.Cmd, ui.KeyS, func() { e.saveOrAsk() })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyS, func() { e.saveAs() })
	ui.Shortcut(ui.Cmd, ui.KeyO, func() { e.open() })
	ui.Shortcut(ui.Cmd, ui.KeyZ, func() { e.Undo() })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, func() { e.Redo() })
	ui.Shortcut(ui.Cmd, ui.KeyY, func() { e.Redo() })
	shown := func() bool { return !e.uiHidden.Get() }
	ui.Themed(ui.DarkTheme()).Style(fill).Children(func() {
		ui.Column().Style(fill).Children(func() {
			ui.Show(shown, func() { e.toolbar() })
			ui.Row().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
				ui.Show(shown, func() { e.leftPanel() })
				ui.Column().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
					ui.Show(func() bool { return shown() && e.stageName.Get() != "" }, func() { e.stageBar() })
					e.viewEl = game.View(viewport{e}).Style(s.Width(s.Fill), s.Grow(1)).Label("Viewport").FocusRing(false).
						OnFileDrop(func(files []string) { e.dropFiles(files) })
				})
				ui.Show(shown, func() { e.rightPanel() })
			})
			ui.Show(shown, func() {
				ui.Row().Style(s.Width(s.Fill), s.Height(26), s.PaddingX(12), s.Align(s.Center), s.Background(panelBg)).Children(func() {
					ui.Text(e.status).Style(small)
				})
			})
		})
	})
}

func (e *Editor) toolbar() {
	ui.Row().Style(s.Width(s.Fill), s.Height(46), s.PaddingX(12), s.Gap(4), s.Align(s.Center), s.Background(s.Hex("#14161d")),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(panelLine)).Children(func() {
		ui.Icon(icon("box")).Style(s.Width(20), s.Height(20), s.TextColor(accent))
		ui.Text("IsoForge").Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(textMain), s.MarginLeft(4))
		ui.Row().Style(s.Height(22), s.PaddingX(8), s.Radius(11), s.Align(s.Center), s.Gap(5), s.Background(tileBg), s.MarginLeft(8)).Children(func() {
			ui.Icon(icon("file-plus")).Style(s.Width(11), s.Height(11), s.TextColor(textDim))
			ui.Text(func() string {
				name := "untitled"
				if e.Path != "" {
					name = filepath.Base(e.Path)
				}
				return name
			}).Style(small)
			ui.Show(func() bool { return e.dirtyName.Get() }, func() {
				ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(s.Hex("#ffb15c"))).Tooltip("Unsaved changes")
			})
		})
		ui.Spacer()
		ui.MenuButton("", func(m *ui.Menu) {
			m.Item("Island").Subtitle("the demo").OnClick(func() { e.LoadScene(engine.DemoScene(32), "") })
			m.Item("Cute room").Subtitle("furniture parts").OnClick(func() { e.LoadScene(engine.Sample("room"), "") })
			m.Item("Town").Subtitle("houses, shops, a park").OnClick(func() { e.LoadScene(engine.Sample("town"), "") })
			m.Item("City at night").Subtitle("towers of stacked floors").OnClick(func() { e.LoadScene(engine.Sample("city"), "") })
			m.Item("Lakeside village").Subtitle("props and animated parts at dusk").OnClick(func() { e.LoadScene(engine.Sample("village"), "") })
			m.Item("Empty field").OnClick(func() {
				sc := engine.NewScene(64, 64, 32)
				sc.World.Fill(0, 0, 0, 63, 63, 0, engine.BDirt)
				sc.World.Fill(0, 0, 1, 63, 63, 1, engine.BGrass)
				sc.AddLibraryPrefabs()
				sc.Camera.Focus.Z = 2
				sc.Camera.Zoom = 8
				e.LoadScene(sc, "")
			})
		}).Label("New").Tooltip("New scene").Style(s.Height(30)).Children(func() {
			ui.Icon(icon("file-plus")).Style(s.Width(16), s.Height(16))
		})
		iconButton("folder-open", "Open…  ⌘O", func() { e.open() })
		iconButton("save", "Save  ⌘S", func() { e.saveOrAsk() })
		e.exportButton()
		ui.Box().Style(s.Width(1), s.Height(20), s.Background(panelLine), s.MarginX(6))
		iconButton("undo-2", "Undo  ⌘Z", func() { e.Undo() })
		iconButton("redo-2", "Redo  ⇧⌘Z", func() { e.Redo() })
		ui.Box().Style(s.Width(1), s.Height(20), s.Background(panelLine), s.MarginX(6))
		ui.PrimaryButton("").Label("Play").Tooltip("Play the cat  (⇧Tab)").Style(s.Height(30)).OnClick(func() { e.togglePlay() }).Children(func() {
			ui.Icon(func() *ui.SVG {
				if e.playing.Get() {
					return icon("square")
				}
				return icon("play")
			}).Style(s.Width(14), s.Height(14)).ContentTransition(ui.ContentTransition{})
			ui.Text(func() string {
				if e.playing.Get() {
					return "Stop"
				}
				return "Play"
			}).Style(s.NoWrap(true))
		})
	})
}

var toolIcons = []string{"pencil", "square-dashed", "eraser", "pipette", "lightbulb", "cat", "paintbrush"}

// toolOrder is how the tools sit in the panel.
var toolOrder = []Tool{ToolPen, ToolPaint, ToolRect, ToolErase, ToolPick, ToolLight, ToolCat}

func (e *Editor) leftPanel() {
	ui.Column().Style(side).Children(func() {
		section("blocks", "TOOLS", func() {
			for row := 0; row < len(toolOrder); row += 4 {
				ui.Row().Style(s.Gap(5), s.Width(s.Fill)).Children(func() {
					for _, t := range toolOrder[row:min(row+4, len(toolOrder))] {
						i := int(t)
						on := func() bool { return e.tool.Get() == t }
						ui.Column().Style(s.Grow(1), s.Basis(0), s.Height(54), s.Gap(4), s.Align(s.Center), s.Justify(s.Center), s.Radius(8),
							s.Background(func() s.Color {
								if on() {
									return accent
								}
								return tileBg
							}), s.Hover(s.Opacity(0.85))).
							Label(toolNames[i]).Tooltip(toolNames[i] + "  (" + toolKeys[i] + ")").
							OnClick(func() { e.tool.Set(t) }).Children(func() {
							ui.Icon(icon(toolIcons[i])).Style(s.Width(18), s.Height(18), s.TextColor(func() s.Color {
								if on() {
									return s.Hex("#ffffff")
								}
								return textMain
							}))
							ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
								ui.Text(toolNames[i]).Style(s.FontSize(11), s.TextColor(textMain))
								ui.Text(toolKeys[i]).Style(s.FontSize(9), s.TextColor(s.RGBA(255, 255, 255, 0.45)))
							})
						})
					}
				})
			}
		})
		section("layers", "LAYER", func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
				pill(e.planeMode, "layers", "On a layer", "Paint on one height only, RPG Maker style  (G)")
				ui.Row().Style(s.Height(30), s.Radius(15), s.Background(tileBg), s.Align(s.Center), s.PaddingX(3)).Children(func() {
					step := func(ic, tip string, d int) {
						ui.Row().Style(s.Width(24), s.Height(24), s.Radius(12), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(tileHover))).
							Label(tip).Tooltip(tip).OnClick(func() {
							e.layer.Set(min(max(e.layer.Peek()+d, 0), e.Scene.World.H-1))
							e.planeMode.Set(true)
						}).Children(func() {
							ui.Icon(icon(ic)).Style(s.Width(13), s.Height(13), s.TextColor(textMain))
						})
					}
					step("minus", "Layer down  ([)", -1)
					ui.Text(func() string { return fmt.Sprintf("z %d", e.layer.Get()) }).Style(s.FontSize(12), s.TextColor(textMain), s.Width(38), s.TextAlign(s.Center))
					step("plus", "Layer up  (])", 1)
				})
			})
			// the layer's height against the world's, as a gauge
			ui.Box().Style(s.Width(s.Fill), s.Height(4), s.Radius(2), s.Background(tileBg)).Draw(func(p *ui.Painter, r ui.Rect) {
				h := max(e.Scene.World.H-1, 1)
				f := float32(e.layer.Peek()) / float32(h)
				c := textDim
				if e.planeMode.Peek() {
					c = accent
				}
				p.Fill(ui.Rect{X: r.X, Y: r.Y, W: max(r.W*f, 4), H: r.H}, c, 2)
			}).Ref(&e.layerGauge)
		})
		section("box", "PALETTE", func() { e.palette() })
		open := ui.NewSignal(false)
		ui.Collapsible("Shortcuts", open, func() {
			ui.Column().Style(s.Gap(3), s.PaddingTop(4)).Children(func() {
				for _, l := range [][2]string{
					{"Left click", "place · drag to paint"},
					{"Right click", "remove · drag to dig"},
					{"1–9", "hotbar"}, {"Q / E", "rotate view"},
					{"R", "turn the part or prefab"},
					{"Enter", "edit inside a part / prefab"},
					{"[ ]  , .", "part stage: layers, frames"},
					{"Pick + drag", "make a prefab"},
					{"WASD", "pan"}, {"Wheel / + −", "zoom"},
					{"Space+drag", "pan"},
					{"Tab", "hide the panels"}, {"⇧Tab", "play the cat"},
					{"⌘Z / ⇧⌘Z", "undo / redo"}, {"⌘S", "save"},
				} {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Text(l[0]).Style(s.FontSize(10), s.TextColor(textMain), s.PaddingX(5), s.PaddingY(1), s.Radius(4), s.Background(tileBg))
						ui.Text(l[1]).Style(small)
					})
				}
				ui.Text("Drop a scene (.json) on the view to open it, or a part (.txt) to add it").Style(small, s.MarginTop(4))
			})
		}).Style(s.Width(s.Fill))
	})
}

var envNames = []string{"day", "sunset", "night", "overcast"}

// bindSettings carries the panel's settings into the scene.
func (e *Editor) bindSettings() {
	ui.Watch(func() int { return e.weather.Get() }, func(v, prev int) {
		if v != prev {
			e.Scene.Weather.Kind = []string{"", "rain", "snow"}[v]
			e.weatherAmt.Set(e.Scene.Weather.Level())
			e.wake()
		}
	})
	ui.Watch(func() float64 { return e.weatherAmt.Get() }, func(v, prev float64) {
		if v != e.Scene.Weather.Level() {
			e.Scene.Weather.Amount = max(v, 0.01) // 0 would mean unset
			e.dirtyName.Set(true)
			e.wake()
		}
	})
	ui.Watch(func() engine.Look {
		return engine.Look{Name: engine.LookNames[e.look.Get()], Amount: e.lookAmt.Get(), Tilt: e.tilt.Get()}
	}, func(v, prev engine.Look) {
		if v != e.Scene.Look {
			e.Scene.Look = v
			e.dirtyName.Set(true)
			e.wake()
		}
	})
	env := func(sig *ui.Signal[float64], f func() *float64) {
		ui.Watch(func() float64 { return sig.Get() }, func(v, prev float64) {
			if p := f(); v != prev && *p != v {
				*p = v
				e.changed()
			}
		})
	}
	env(e.sunAz, func() *float64 { return &e.Scene.Env.SunAzimuth })
	env(e.sunEl, func() *float64 { return &e.Scene.Env.SunElevation })
	env(e.exposure, func() *float64 { return &e.Scene.Env.Exposure })
	ui.Effect(func() {
		e.layer.Get()
		e.planeMode.Get()
		if e.layerGauge.Valid() {
			e.layerGauge.Repaint()
		}
	})
}

func (e *Editor) rightPanel() {
	e.bindSettings()
	ui.Column().Style(side).Children(func() {
		ui.Show(e.stagePart.Get, func() { e.partPanel() })
		section("sun", "SKY", func() {
			tiles([]tileItem{{"sun", "Day"}, {"sunset", "Dusk"}, {"moon", "Night"}, {"cloud", "Grey"}},
				func() int { return slices.Index(envNames, e.envName.Get()) },
				func(i int) { e.SetEnv(envNames[i]) })
			e.sunDial()
			sliderRow("sun-medium", "Exposure", e.exposure, 0.3, 2.5, "%.2f")
		})
		section("cloud-rain", "WEATHER", func() {
			tiles([]tileItem{{"sun-dim", "Clear"}, {"cloud-rain", "Rain"}, {"snowflake", "Snow"}}, e.weather.Get, e.weather.Set)
			ui.Show(func() bool { return e.weather.Get() != 0 }, func() {
				sliderRow("cloud-rain", "Amount", e.weatherAmt, 0.05, 1, "%.2f")
			})
		})
		section("aperture", "LOOK", func() {
			tileGrid([]tileItem{{"circle-off", "None"}, {"film", "Film"}, {"flower-2", "Dream"}, {"clapperboard", "Cinema"}, {"cassette-tape", "VHS"}},
				3, e.look.Get, e.look.Set)
			ui.Show(func() bool { return e.look.Get() != 0 }, func() {
				sliderRow("blend", "Strength", e.lookAmt, 0, 1, "%.2f")
			})
			sliderRow("toy-brick", "Tilt", e.tilt, 0, 1, "%.2f")
		})
		section("lightbulb", "LIGHT TOOL  (L)", func() {
			e.lampPad()
			ui.Text("Click a block to hang a light over it; right click near one to remove it.").Style(small)
		})
		section("sparkles", "VIEW", func() {
			sliderRow("scan-line", "Outline", e.outline, 0, 1, "%.2f")
			ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				pill(e.quality, "sparkles", "Refine", "Refine the light when idle")
				pill(e.gpuOn, "cpu", "GPU", "GPU renderer (Metal / D3D / GL)")
			})
		})
		section("cat", "CAT TOOL  (P)", func() {
			ui.Text("Click the ground to place the black cat; right click near one to remove it. The first cat is the player in Play.").Style(small)
		})
	})
}

// stageBar shows the prefab on its stage: its name, its size, and the
// ways back.
func (e *Editor) stageBar() {
	ui.Row().Style(s.Width(s.Fill), s.Height(42), s.PaddingX(12), s.Gap(6), s.Align(s.Center),
		s.Background(s.RGBA(70, 190, 120, 0.16)), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.RGBA(120, 230, 160, 0.5))).Children(func() {
		ui.Icon(icon("package-open")).Style(s.Width(16), s.Height(16), s.TextColor(s.RGB(120, 230, 160)))
		ui.Text(func() string {
			if e.stagePart.Get() && e.partRes.Get() > engine.Sub {
				return "Big part “" + e.stageName.Get() + "”"
			}
			if e.stagePart.Get() {
				return "Part “" + e.stageName.Get() + "”"
			}
			return "Prefab “" + e.stageName.Get() + "”"
		}).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(textMain), s.NoWrap(true))
		ui.Show(e.stagePart.Get, func() { e.frameBar() })
		ui.Show(func() bool { return !e.stagePart.Get() }, func() { e.stageSize() })
		ui.Spacer()
		ui.Show(func() bool { return e.stagePart.Get() && e.partRes.Get() == engine.Sub }, func() {
			if e.LibraryDir != "" {
				iconButton("library-big", "Save to library: keep this part for every scene", func() { e.SaveToLibrary() })
			}
			iconButton("file-down", "Export… the part as a text file", func() { e.exportPart() })
		})
		ui.Show(func() bool { return !e.stagePart.Get() }, func() {
			ui.Button("").Label("Discard").Tooltip("Leave it as it was").OnClick(func() { e.LeaveStage(false) }).Children(func() {
				ui.Icon(icon("x")).Style(s.Width(14), s.Height(14))
				ui.Text("Discard").Style(s.NoWrap(true))
			})
		})
		ui.Show(e.stagePart.Get, func() {
			// the part's bar is full of frame controls: Discard as an icon
			iconButton("x", "Discard", func() { e.LeaveStage(false) })
		})
		ui.PrimaryButton("").Label("Done").Tooltip("Write it back: every copy follows").OnClick(func() { e.LeaveStage(true) }).Children(func() {
			ui.Icon(icon("check")).Style(s.Width(14), s.Height(14))
			ui.Text("Done").Style(s.NoWrap(true))
		})
	})
}

// frameBar is the part's frames on its stage: which one shows, to step,
// add, drop and play them, and how fast.
func (e *Editor) frameBar() {
	btn := func(ic, tip string, on func()) {
		ui.Row().Style(s.Width(26), s.Height(26), s.Radius(13), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(tileHover))).
			Label(tip).Tooltip(tip).OnClick(on).Children(func() {
			ui.Icon(icon(ic)).Style(s.Width(14), s.Height(14), s.TextColor(textMain))
		})
	}
	ui.Row().Style(s.Gap(4), s.Align(s.Center), s.MarginLeft(8)).Children(func() {
		ui.Icon(icon("film")).Style(s.Width(14), s.Height(14), s.TextColor(textDim))
		ui.Row().Style(s.Height(30), s.Radius(15), s.Background(tileBg), s.Align(s.Center), s.PaddingX(3), s.Gap(2)).Children(func() {
			btn("chevron-left", "Previous frame  (,)", func() { e.framePlay.Set(false); e.showFrame(e.frameIdx.Peek()-1, true) })
			ui.Text(func() string { return fmt.Sprintf("%d / %d", e.frameIdx.Get()+1, e.frameCount.Get()) }).
				Style(s.FontSize(12), s.TextColor(textMain), s.Width(40), s.TextAlign(s.Center)).Tooltip("Frame shown / frames")
			btn("chevron-right", "Next frame  (.)", func() { e.framePlay.Set(false); e.showFrame(e.frameIdx.Peek()+1, true) })
		})
		btn("copy-plus", "Add a frame: a copy of this one, after it", e.addFrame)
		ui.Show(func() bool { return e.frameCount.Get() > 1 }, func() {
			btn("trash-2", "Remove this frame", e.dropFrame)
			ui.Row().Style(s.Width(26), s.Height(26), s.Radius(13), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(tileHover))).
				Label("Play").Tooltip("Play the frames").OnClick(func() { e.framePlay.Set(!e.framePlay.Peek()) }).Children(func() {
				ui.Show(e.framePlay.Get, func() { ui.Icon(icon("pause")).Style(s.Width(14), s.Height(14), s.TextColor(textMain)) })
				ui.Show(func() bool { return !e.framePlay.Get() }, func() { ui.Icon(icon("play")).Style(s.Width(14), s.Height(14), s.TextColor(textMain)) })
			})
			ui.Row().Style(s.Height(30), s.Radius(15), s.Background(tileBg), s.Align(s.Center), s.PaddingX(3), s.Gap(2)).Children(func() {
				btn("minus", "Slower", func() { e.frameFPS.Set(slower(e.frameFPS.Peek())) })
				ui.Text(func() string { return fmt.Sprintf("%g fps", e.frameFPS.Get()) }).Style(s.FontSize(12), s.TextColor(textMain), s.Width(44), s.TextAlign(s.Center))
				btn("plus", "Faster", func() { e.frameFPS.Set(faster(e.frameFPS.Peek())) })
			})
		})
	})
}

// slower and faster step a frame rate: by halves below 1 fps (a traffic
// light), by ones above.
func slower(f float64) float64 {
	if f <= 1 {
		return max(f/2, 0.25)
	}
	return math.Floor(f - 0.5)
}

func faster(f float64) float64 {
	if f < 1 {
		return f * 2
	}
	return min(math.Floor(f)+1, 30)
}

// stageSize steps the prefab's size on its stage.
func (e *Editor) stageSize() {
	ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Icon(icon("ruler")).Style(s.Width(14), s.Height(14), s.TextColor(textDim), s.MarginLeft(8))
		for a, n := range []string{"W", "D", "H"} {
			ui.Row().Style(s.Height(28), s.Radius(14), s.Background(tileBg), s.Align(s.Center), s.PaddingX(3)).Children(func() {
				step := func(ic string, d int) {
					tip := map[int]string{-1: "Smaller", 1: "Larger"}[d] + " along " + n
					ui.Row().Style(s.Width(22), s.Height(22), s.Radius(11), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(tileHover))).
						Label(tip).Tooltip(tip).OnClick(func() { e.resizeStage(a, d) }).Children(func() {
						ui.Icon(icon(ic)).Style(s.Width(12), s.Height(12), s.TextColor(textMain))
					})
				}
				step("minus", -1)
				ui.Text(func() string {
					if e.stageName.Get() == "" || e.stage == nil || e.stage.size == nil {
						return n
					}
					return fmt.Sprintf("%s %d", n, e.stage.size.Get()[a])
				}).Style(s.FontSize(12), s.TextColor(textMain), s.Width(40), s.TextAlign(s.Center))
				step("plus", 1)
			})
		}
	})
}

// ----- files -----

func (e *Editor) dropFiles(files []string) {
	for _, f := range files {
		switch strings.ToLower(filepath.Ext(f)) {
		case ".json":
			sc, err := engine.Load(f)
			if err != nil {
				e.toast("Open failed: " + err.Error())
				continue
			}
			e.LoadScene(sc, f)
		case ".txt":
			e.importPartFile(f)
		}
	}
}

func (e *Editor) open() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "Open scene",
		Filters: []mygo.FileFilter{{Name: "Scenes", Extensions: []string{"json"}}}})
	if err != nil || len(paths) == 0 {
		return
	}
	sc, err := engine.Load(paths[0])
	if err != nil {
		e.toast("Open failed: " + err.Error())
		return
	}
	e.LoadScene(sc, paths[0])
}

func (e *Editor) saveOrAsk() {
	if e.stage != nil {
		e.LeaveStage(true) // save the scene, the prefab written back
	}
	if e.Path == "" {
		e.saveAs()
		return
	}
	if err := e.Save(); err != nil {
		e.toast("Save failed: " + err.Error())
	}
}

func (e *Editor) saveAs() {
	if e.stage != nil {
		e.LeaveStage(true)
	}
	p, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Title: "Save scene", DefaultPath: "scene.json",
		Filters: []mygo.FileFilter{{Name: "Scenes", Extensions: []string{"json"}}}})
	if err != nil || p == "" {
		return
	}
	e.Path = p
	if err := e.Save(); err != nil {
		e.toast("Save failed: " + err.Error())
	}
}

// LoadScene replaces the scene being edited.
func (e *Editor) LoadScene(sc *engine.Scene, path string) {
	e.stage = nil
	e.stageName.Set("")
	e.stagePart.Set(false)
	e.Scene, e.Path = sc, path
	e.undo, e.redo = nil, nil
	e.in = insideState{}
	e.insideName.Set("")
	e.stamp.Set("")
	e.rot.Set(0)
	e.weather.Set(int(sc.Weather.Code()))
	e.weatherAmt.Set(sc.Weather.Level())
	e.look.Set(max(0, slices.Index(engine.LookNames, sc.Look.Name)))
	e.lookAmt.Set(lookAmount(sc.Look))
	e.tilt.Set(sc.Look.Tilt)
	e.iconsChanged()
	e.paletteVer.Set(e.paletteVer.Peek() + 1)
	if sc.Camera.Zoom <= 0 {
		sc.Camera.Zoom = 20
	}
	e.angleTo, e.zoomTo, e.focusTo = sc.Camera.Angle, sc.Camera.Zoom, sc.Camera.Focus
	e.envName.Set("custom")
	e.sunAz.Set(sc.Env.SunAzimuth)
	e.sunEl.Set(sc.Env.SunElevation)
	e.exposure.Set(sc.Env.Exposure)
	e.playing.Set(false)
	e.mu.Lock()
	e.baked = nil
	e.lastBake = [2]*bakeResult{}
	e.mu.Unlock()
	e.frame = nil
	e.frameRes.Store(nil)
	e.changed()
	e.dirtyName.Set(false)
}

// palette lists blocks, parts and prefabs, in tabs.
func (e *Editor) palette() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Text(func() string {
			if n := e.insideName.Get(); n != "" {
				return "Editing “" + n + "”"
			}
			return "Click one to put it in the hotbar slot"
		}).Style(small, s.Grow(1))
		ui.Show(func() bool { return e.insideName.Get() != "" && !e.stagePart.Get() }, func() {
			ui.Button("Done").Style(s.Height(24)).OnClick(func() { e.Leave() })
		})
	})
	ui.Segmented(e.palTab, "Blocks", "Parts", "Prefabs").Label("Palette").Style(s.Width(s.Fill))
	ui.DynamicOn(func() [2]int { return [2]int{e.palTab.Get(), e.paletteVer.Get()} }, func(k [2]int) {
		pal := e.Scene.World.Palette
		choose := e.choose
		cell := func(b engine.ID, icon bool) {
			var el ui.Element
			el = ui.Box().Style(s.Width(46), s.Height(46), s.Radius(8),
				s.Background(func() s.Color {
					if e.stamp.Get() == "" && e.hotbar.Get()[e.slot.Get()] == b {
						return s.RGBA(91, 140, 255, 0.45)
					}
					return s.Hex("#262b37")
				}), s.Hover(s.Background(s.Hex("#323849")))).
				Label(pal[b].Name).
				OnClick(func() { choose(b) }).
				Draw(func(p *ui.Painter, r ui.Rect) {
					bt := e.Scene.World.Block(b)
					if bt == nil {
						return
					}
					if icon {
						if bmp := e.partIcon(b, el); bmp != nil {
							p.Image(bmp, ui.Rect{X: r.X + 2, Y: r.Y + 2, W: r.W - 4, H: r.H - 4}, ui.Contain)
						}
						return
					}
					DrawCube(p, r.X+r.W/2, r.Y+r.H/2+1, 12, bt)
				})
		}
		grid := func(ids []engine.ID, icon bool) {
			for row := 0; row < len(ids); row += 4 {
				ui.Row().Style(s.Gap(6)).Children(func() {
					for _, b := range ids[row:min(row+4, len(ids))] {
						cell(b, icon)
					}
				})
			}
		}
		switch k[0] {
		case 0:
			var ids []engine.ID
			for i := 1; i < len(pal); i++ {
				if !pal[i].IsPart() {
					ids = append(ids, engine.ID(i))
				}
			}
			grid(ids, false)
		case 1:
			groups := map[string][]engine.ID{}
			var order []string
			for i := 1; i < len(pal); i++ {
				if _, r := engine.SplitTurn(pal[i].Name); !pal[i].IsPart() || r != 0 || pal[i].Frame != 0 || pal[i].IsPiece() {
					continue
				}
				tag := pal[i].Tags
				if tag == "" {
					tag = "mine"
				}
				if _, ok := groups[tag]; !ok {
					order = append(order, tag)
				}
				groups[tag] = append(groups[tag], engine.ID(i))
			}
			copying := func() string {
				if b := e.Scene.World.Block(e.hotbar.Get()[e.slot.Get()]); b != nil && b.IsPart() {
					if d, _, ok := e.Scene.World.PartOf(e.hotbar.Get()[e.slot.Get()]); ok {
						return d.Name
					}
				}
				return ""
			}
			ui.Button("").Label("New part").Tooltip(func() string {
				if copying() != "" {
					return "Make a copy of the part in the hotbar slot under a new name, and carve it alone"
				}
				return "Cut the block in the hotbar slot into 4×4×4 voxels and carve it, alone"
			}).Style(s.Width(s.Fill), s.Height(s.Auto), s.MinHeight(32), s.PaddingY(4)).OnClick(func() { e.NewPart() }).Children(func() {
				ui.Icon(func() *ui.SVG {
					if copying() != "" {
						return icon("copy-plus")
					}
					return icon("plus")
				}).Style(s.Width(14), s.Height(14))
				ui.Text(func() string {
					if n := copying(); n != "" {
						return "Copy “" + n + "” as a new part"
					}
					name := "a block"
					if b := e.Scene.World.Block(e.hotbar.Get()[e.slot.Get()]); b != nil {
						name, _ = engine.SplitTurn(b.Name)
					}
					return "New part from " + name
				}).Style(s.MaxLines(2), s.Shrink(1), s.MinWidth(0))
			})
			ui.Button("").Label("New big part").Tooltip(func() string {
				return "Carve 2×2×2 cells as one block of 8×8×8 voxels, starting from the block in the hotbar slot — like the library's chair or campfire. It becomes a prefab."
			}).Style(s.Width(s.Fill), s.Height(s.Auto), s.MinHeight(32), s.PaddingY(4)).OnClick(func() { e.NewBigPart() }).Children(func() {
				ui.Icon(icon("box")).Style(s.Width(14), s.Height(14))
				ui.Text("New big part (8³)").Style(s.MaxLines(2), s.Shrink(1), s.MinWidth(0))
			})
			ui.Text("A part is one block cut into 4×4×4 voxels, for small furniture, trims and details; a big part is 2×2×2 blocks at 8×8×8.").Style(small)
			e.libraryGroup()
			for _, tag := range order {
				title := strings.ToUpper(tag)
				if tag == "mine" {
					title = "MY PARTS"
				}
				ui.Text(title).Style(small, s.MarginTop(6))
				ids := groups[tag]
				for row := 0; row < len(ids); row += 3 {
					ui.Row().Style(s.Gap(6)).Children(func() {
						for _, b := range ids[row:min(row+3, len(ids))] {
							e.partTile(b, choose)
						}
					})
				}
			}
			if len(order) > 0 {
				ui.Text("Click one to put it in the hotbar slot; double-click to edit it alone. New part copies the selected one.").Style(small)
			}
		case 2:
			prefabs := e.Scene.Prefabs
			for row := 0; row < len(prefabs); row += 2 {
				ui.Row().Style(s.Gap(6)).Children(func() {
					for _, pf := range prefabs[row:min(row+2, len(prefabs))] {
						name := pf.Name
						var el ui.Element
						ui.Column().Style(s.Width(111), s.Height(104), s.Radius(8), s.Align(s.Center), s.Padding(4),
							s.Background(func() s.Color {
								if e.stamp.Get() == name {
									return s.RGBA(91, 140, 255, 0.45)
								}
								return s.Hex("#262b37")
							}), s.Hover(s.Background(s.Hex("#323849")))).
							Label(name).
							OnClick(func() {
								e.stamp.Set(name)
								e.tool.Set(ToolPen)
							}).
							OnPointer(func(ev ui.PointerEvent) {
								if ev.Kind == ui.PointerPress && ev.Clicks == 2 && e.stageName.Peek() == "" {
									if e.Scene.IsBigPart(name) {
										e.EditBigPart(name)
									} else {
										e.EditPrefab(name)
									}
								}
							}).Children(func() {
							el = ui.Box().Style(s.Width(100), s.Height(78)).Draw(func(p *ui.Painter, r ui.Rect) {
								if bmp := e.prefabIcon(name, el); bmp != nil {
									p.Image(bmp, r, ui.Contain)
								}
							})
							ui.Text(name).Style(s.FontSize(11), s.TextColor(textMain))
						})
					}
				})
			}
			if len(prefabs) == 0 {
				ui.Text("No prefabs yet: with Pick (I), drag a box over blocks to make one.").Style(small)
			}
			ui.Show(func() bool { return e.stamp.Get() != "" && e.stageName.Get() == "" }, func() {
				ui.Button("").Label("Edit prefab").Tooltip("Edit the chosen prefab alone, on its own floor").Style(s.Width(s.Fill)).
					OnClick(func() { e.EditPrefab(e.stamp.Peek()) }).Children(func() {
					ui.Icon(icon("package-open")).Style(s.Width(14), s.Height(14))
					ui.Text(func() string { return "Edit “" + e.stamp.Get() + "” alone" }).Style(s.NoWrap(true))
				})
				ui.Show(func() bool { e.paletteVer.Get(); return e.Scene.IsBigPart(e.stamp.Get()) }, func() {
					ui.Button("").Label("Carve big part").Tooltip("Carve the chosen big part voxel by voxel, 8×8×8 across its 2×2×2 cells").Style(s.Width(s.Fill)).
						OnClick(func() { e.EditBigPart(e.stamp.Peek()) }).Children(func() {
						ui.Icon(icon("box")).Style(s.Width(14), s.Height(14))
						ui.Text(func() string { return "Carve “" + e.stamp.Get() + "” (8³)" }).Style(s.NoWrap(true))
					})
				})
			})
			ui.Text("Double-click a prefab to edit it alone; a big part (2×2×2 pieces, like the chair) opens to carve at 8×8×8.").Style(small)
		}
	})
}

// partTile is a part in the palette: its picture over its name.
func (e *Editor) partTile(b engine.ID, choose func(engine.ID)) {
	pal := e.Scene.World.Palette
	name, _ := engine.SplitTurn(pal[b].Name)
	var el ui.Element
	ui.Column().Style(s.Width(66), s.Height(74), s.Radius(8), s.Align(s.Center), s.Padding(3), s.Gap(2),
		s.Background(func() s.Color {
			if e.stamp.Get() == "" && e.hotbar.Get()[e.slot.Get()] == b {
				return s.RGBA(91, 140, 255, 0.45)
			}
			return s.Hex("#262b37")
		}), s.Hover(s.Background(s.Hex("#323849")))).
		Label(name).Tooltip(name + " — click: to hotbar · double-click: edit · New part copies the selected one").
		OnClick(func() { choose(b) }).
		OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Clicks == 2 && e.stageName.Peek() == "" {
				e.EditPart(b)
			}
		}).Children(func() {
		el = ui.Box().Style(s.Width(48), s.Height(48)).Draw(func(p *ui.Painter, r ui.Rect) {
			if bmp := e.partIcon(b, el); bmp != nil {
				p.Image(bmp, r, ui.Contain)
			}
		})
		ui.Text(name).Style(s.FontSize(10), s.TextColor(textMain), s.NoWrap(true))
	})
}

// lookAmount is how strongly look l is shown in the panel: full for a
// scene with none yet.
func lookAmount(l engine.Look) float64 {
	if l.Name == "" {
		return 1
	}
	return l.Amount
}

// libraryGroup is My library in the Parts tab: the parts kept on disk for
// every scene, those not in this scene yet too.
func (e *Editor) libraryGroup() {
	if e.LibraryDir == "" {
		return
	}
	ui.Row().Style(s.Gap(5), s.Align(s.Center), s.MarginTop(6)).Children(func() {
		ui.Icon(icon("library-big")).Style(s.Width(12), s.Height(12), s.TextColor(textDim))
		ui.Text("MY LIBRARY").Style(small)
	})
	lib := e.library
	if len(lib) == 0 {
		ui.Text("Empty. On a part's stage, “Save to library” keeps it for every scene.").Style(small)
		return
	}
	for row := 0; row < len(lib); row += 3 {
		ui.Row().Style(s.Gap(6)).Children(func() {
			for _, p := range lib[row:min(row+3, len(lib))] {
				e.libTile(p)
			}
		})
	}
}

// libTile is a part of My library: its picture over its name. A click
// puts it in the hotbar, adding it to the scene first.
func (e *Editor) libTile(p libPart) {
	loaded := func() engine.ID {
		if id := e.Scene.World.Named(p.Name); id != 0 && e.Scene.World.Palette[id].IsPart() {
			return id
		}
		return 0
	}
	tip := p.Name + " — click: add to this scene and the hotbar · double-click: edit it for this scene only"
	if loaded() != 0 {
		tip = p.Name + " (in this scene) — click: to hotbar · double-click: edit it for this scene only"
	}
	var el ui.Element
	ui.Column().Style(s.Width(66), s.Height(74), s.Radius(8), s.Align(s.Center), s.Padding(3), s.Gap(2),
		s.Background(func() s.Color {
			if id := loaded(); id != 0 && e.stamp.Get() == "" && e.hotbar.Get()[e.slot.Get()] == id {
				return s.RGBA(91, 140, 255, 0.45)
			}
			return s.Hex("#262b37")
		}), s.Hover(s.Background(s.Hex("#323849")))).
		Label("Library: " + p.Name).Tooltip(tip).
		OnClick(func() { e.useLibraryPart(p) }).
		OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Clicks == 2 && e.stageName.Peek() == "" {
				if id, ok := e.useLibraryPart(p); ok {
					e.EditPart(id)
				}
			}
		}).Children(func() {
		el = ui.Box().Style(s.Width(48), s.Height(48)).Draw(func(pt *ui.Painter, r ui.Rect) {
			var bmp *ui.Bitmap
			if id := loaded(); id != 0 {
				bmp = e.partIcon(id, el)
			} else {
				bmp = e.libPartIcon(p, el)
			}
			if bmp != nil {
				pt.Image(bmp, r, ui.Contain)
			}
		})
		ui.Text(p.Name).Style(s.FontSize(10), s.TextColor(textMain), s.NoWrap(true))
	})
}
