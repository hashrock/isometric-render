package editor

import (
	"fmt"
	"path/filepath"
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
	ui.Themed(ui.DarkTheme()).Style(fill).Children(func() {
		ui.Column().Style(fill).Children(func() {
			e.toolbar()
			ui.Row().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
				e.leftPanel()
				e.viewEl = game.View(viewport{e}).Style(s.Grow(1), s.Height(s.Fill)).Label("Viewport").FocusRing(false).
					OnFileDrop(func(files []string) { e.dropFiles(files) })
				e.rightPanel()
			})
			ui.Row().Style(s.Width(s.Fill), s.Height(26), s.PaddingX(12), s.Align(s.Center), s.Background(panelBg)).Children(func() {
				ui.Text(e.status).Style(small)
			})
		})
	})
}

func (e *Editor) toolbar() {
	ui.Row().Style(s.Width(s.Fill), s.Height(44), s.PaddingX(12), s.Gap(8), s.Align(s.Center), s.Background(s.Hex("#14161d"))).Children(func() {
		ui.Text("IsoForge").Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(textMain))
		ui.Text(func() string {
			name := "untitled"
			if e.Path != "" {
				name = filepath.Base(e.Path)
			}
			if e.dirtyName.Get() {
				name += " •"
			}
			return name
		}).Style(small)
		ui.Spacer()
		ui.MenuButton("New", func(m *ui.Menu) {
			m.Item("Island").Subtitle("the demo").OnClick(func() { e.LoadScene(engine.DemoScene(32), "") })
			m.Item("Cute room").Subtitle("furniture parts").OnClick(func() { e.LoadScene(engine.Sample("room"), "") })
			m.Item("Town").Subtitle("houses, shops, a park").OnClick(func() { e.LoadScene(engine.Sample("town"), "") })
			m.Item("City at night").Subtitle("towers of stacked floors").OnClick(func() { e.LoadScene(engine.Sample("city"), "") })
			m.Item("Empty field").OnClick(func() {
				sc := engine.NewScene(64, 64, 32)
				sc.World.Fill(0, 0, 0, 63, 63, 0, engine.BDirt)
				sc.World.Fill(0, 0, 1, 63, 63, 1, engine.BGrass)
				sc.AddLibraryPrefabs()
				sc.Camera.Focus.Z = 2
				sc.Camera.Zoom = 8
				e.LoadScene(sc, "")
			})
		}).Label("New")
		ui.Button("Open…").OnClick(func() { e.open() })
		ui.Button("Save").OnClick(func() { e.saveOrAsk() })
		e.exportButton()
		ui.Button("Undo").OnClick(func() { e.Undo() })
		ui.Button("Redo").OnClick(func() { e.Redo() })
		ui.PrimaryButton(func() string {
			if e.playing.Get() {
				return "■ Stop (Tab)"
			}
			return "▶ Play (Tab)"
		}).OnClick(func() { e.togglePlay() })
	})
}

func (e *Editor) leftPanel() {
	ui.Column().Style(side).Children(func() {
		ui.Text("TOOLS").Style(heading)
		for row := 0; row < len(toolNames); row += 2 {
			ui.Row().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
				for i := row; i < min(row+2, len(toolNames)); i++ {
					t := Tool(i)
					ui.Row().Style(s.Grow(1), s.Height(30), s.PaddingX(10), s.Align(s.Center), s.Radius(6),
						s.Background(func() s.Color {
							if e.tool.Get() == t {
								return accent
							}
							return s.Hex("#262b37")
						}), s.Hover(s.Opacity(0.85))).
						OnClick(func() { e.tool.Set(t) }).Children(func() {
						ui.Text(toolNames[i]).Style(s.FontSize(12), s.TextColor(textMain), s.Grow(1))
						ui.Text(toolKeys[i]).Style(s.FontSize(10), s.TextColor(s.RGBA(255, 255, 255, 0.5)))
					})
				}
			})
		}
		ui.Text("LAYER (RPG Maker style)").Style(heading)
		ui.Switch(e.planeMode, "Paint on a layer  (G)")
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Button("−").Style(s.Width(32)).OnClick(func() { e.layer.Set(max(e.layer.Peek()-1, 0)); e.planeMode.Set(true) })
			ui.Text(func() string { return fmt.Sprintf("z = %d", e.layer.Get()) }).Style(s.FontSize(13), s.TextColor(textMain), s.Width(60), s.TextAlign(s.Center))
			ui.Button("+").Style(s.Width(32)).OnClick(func() {
				e.layer.Set(min(e.layer.Peek()+1, e.Scene.World.H-1))
				e.planeMode.Set(true)
			})
		})
		ui.Text("[ ]  move the layer").Style(small)
		e.palette()
		ui.Text("CONTROLS").Style(heading)
		for _, l := range []string{
			"Left click  place · drag to paint",
			"Right click  remove · drag to dig",
			"1–9  hotbar   Q / E  rotate view",
			"R  turn the part or prefab",
			"Enter  edit inside a part / prefab",
			"Pick (I) + drag  make a prefab",
			"WASD  pan   wheel / + −  zoom",
			"Space+drag or middle drag  pan",
			"Tab  play the character",
			"⌘Z / ⇧⌘Z  undo / redo   ⌘S  save",
			"Drop PNG / GIF here to add sprites",
		} {
			ui.Text(l).Style(small)
		}
	})
}

var envNames = []string{"day", "sunset", "night", "overcast"}

func (e *Editor) rightPanel() {
	ui.Column().Style(side).Children(func() {
		ui.Text("LIGHTING").Style(heading)
		envIdx := ui.NewSignal(-1)
		ui.Segmented(envIdx, "Day", "Dusk", "Night", "Grey").Label("Lighting preset")
		ui.Watch(func() int { return envIdx.Get() }, func(v, prev int) {
			if v >= 0 && v != prev {
				e.SetEnv(envNames[v])
			}
		})
		ui.Text("Weather").Style(small)
		ui.Segmented(e.weather, "Clear", "Rain", "Snow").Label("Weather")
		ui.Watch(func() int { return e.weather.Get() }, func(v, prev int) {
			if v != prev {
				e.Scene.Weather.Kind = []string{"", "rain", "snow"}[v]
				e.wake()
			}
		})
		slider := func(label string, sig *ui.Signal[float64], lo, hi float64, apply func(v float64)) {
			ui.Row().Style(s.Width(s.Fill)).Children(func() {
				ui.Text(label).Style(s.FontSize(12), s.TextColor(textMain), s.Grow(1))
				ui.Text(func() string { return fmt.Sprintf("%.2f", sig.Get()) }).Style(small)
			})
			ui.Slider(sig, lo, hi).Label(label).Style(s.Width(s.Fill))
			ui.Watch(func() float64 { return sig.Get() }, func(v, prev float64) {
				if v != prev {
					apply(v)
				}
			})
		}
		slider("Sun direction", e.sunAz, 0, 360, func(v float64) {
			if e.Scene.Env.SunAzimuth != v {
				e.Scene.Env.SunAzimuth = v
				e.changed()
			}
		})
		slider("Sun height", e.sunEl, 3, 89, func(v float64) {
			if e.Scene.Env.SunElevation != v {
				e.Scene.Env.SunElevation = v
				e.changed()
			}
		})
		slider("Exposure", e.exposure, 0.3, 2.5, func(v float64) {
			if e.Scene.Env.Exposure != v {
				e.Scene.Env.Exposure = v
				e.changed()
			}
		})
		slider("Outline", e.outline, 0, 1, func(float64) {})
		ui.Switch(e.quality, "Refine light when idle")
		ui.Switch(e.gpuOn, "GPU renderer (Metal / D3D / GL)")

		ui.Text("LIGHT TOOL (L)").Style(heading)
		ui.Row().Style(s.Gap(6)).Children(func() {
			for _, c := range []string{"#ffb15c", "#ffe2b0", "#7fd6ff", "#ff7fb6", "#9dff8a", "#b18cff"} {
				ui.Box().Style(s.Width(26), s.Height(26), s.Radius(13), s.Background(s.Hex(c)),
					s.BorderWidth(func() float32 {
						if e.lightCol.Get() == c {
							return 3
						}
						return 0
					}), s.BorderColor(s.RGB(255, 255, 255))).
					Label("Light color " + c).
					OnClick(func() { e.lightCol.Set(c); e.tool.Set(ToolLight) })
			}
		})
		slider("Intensity", e.lightInt, 0.5, 15, func(float64) {})
		ui.Text("Click a block to hang a light over it;\nright click near one to remove it.").Style(small)

		ui.Text("SPRITES (P)").Style(heading)
		ui.Dynamic(func() {
			e.dirtyName.Get() // rebuild when the scene changes
			for _, d := range e.Scene.Defs {
				name := d.Name
				ui.Row().Style(s.Width(s.Fill), s.Height(28), s.PaddingX(10), s.Align(s.Center), s.Radius(6),
					s.Background(func() s.Color {
						if e.spriteSel.Get() == name {
							return accent
						}
						return s.Hex("#262b37")
					})).
					OnClick(func() { e.spriteSel.Set(name); e.tool.Set(ToolSprite) }).
					Children(func() {
						ui.Text(name).Style(s.FontSize(12), s.TextColor(textMain), s.Grow(1))
						ui.Text(d.Layout).Style(s.FontSize(10), s.TextColor(s.RGBA(255, 255, 255, 0.5)))
					})
			}
		})
		ui.Button("Import PNG / GIF…").Style(s.Width(s.Fill)).OnClick(func() { e.importDialog() })
		ui.Text("3×4 sheets load as RPG Maker characters\n(the first one is the player in Play).\nOther PNGs are strips of square frames.").Style(small)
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
		case ".png", ".gif":
			if err := e.ImportSprite(f); err != nil {
				e.toast("Import failed: " + err.Error())
				continue
			}
			if e.hover.ok {
				e.addEntity(e.hover.point)
			}
		}
	}
}

func (e *Editor) importDialog() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "Import sprite", Multiple: true,
		Filters: []mygo.FileFilter{{Name: "Images", Extensions: []string{"png", "gif"}}}})
	if err != nil {
		return
	}
	for _, p := range paths {
		if err := e.ImportSprite(p); err != nil {
			e.toast("Import failed: " + err.Error())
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
	if e.Path == "" {
		e.saveAs()
		return
	}
	if err := e.Save(); err != nil {
		e.toast("Save failed: " + err.Error())
	}
}

func (e *Editor) saveAs() {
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
	e.Scene, e.Path = sc, path
	e.undo, e.redo = nil, nil
	e.in = insideState{}
	e.insideName.Set("")
	e.stamp.Set("")
	e.rot.Set(0)
	e.weather.Set(int(sc.Weather.Code()))
	e.iconsChanged()
	e.paletteVer.Set(e.paletteVer.Peek() + 1)
	if sc.Camera.Zoom <= 0 {
		sc.Camera.Zoom = 20
	}
	e.angleTo, e.zoomTo, e.focusTo = sc.Camera.Angle, sc.Camera.Zoom, sc.Camera.Focus
	e.sunAz.Set(sc.Env.SunAzimuth)
	e.sunEl.Set(sc.Env.SunElevation)
	e.exposure.Set(sc.Env.Exposure)
	if len(sc.Defs) > 0 {
		e.spriteSel.Set(sc.Defs[0].Name)
	}
	e.playing.Set(false)
	e.mu.Lock()
	e.baked = nil
	e.mu.Unlock()
	e.frame = nil
	e.frameRes.Store(nil)
	sc.Sprites()
	e.spriteGen++
	e.changed()
	e.dirtyName.Set(false)
}

// palette lists blocks, parts and prefabs, in tabs.
func (e *Editor) palette() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.MarginTop(6)).Children(func() {
		ui.Text(func() string {
			if n := e.insideName.Get(); n != "" {
				return "EDITING “" + n + "”"
			}
			return "PALETTE → hotbar slot"
		}).Style(heading, s.Grow(1))
		ui.Show(func() bool { return e.insideName.Get() != "" }, func() {
			ui.Button("Done").Style(s.Height(24)).OnClick(func() { e.Leave() })
		})
	})
	ui.Segmented(e.palTab, "Blocks", "Parts", "Prefabs").Label("Palette").Style(s.Width(s.Fill))
	ui.DynamicOn(func() [2]int { return [2]int{e.palTab.Get(), e.paletteVer.Get()} }, func(k [2]int) {
		pal := e.Scene.World.Palette
		choose := func(b engine.ID) {
			hb := e.hotbar.Peek()
			hb[e.slot.Peek()] = b
			e.hotbar.Set(hb)
			e.stamp.Set("")
			if t := e.tool.Peek(); t != ToolPen && t != ToolRect {
				e.tool.Set(ToolPen)
			}
		}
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
			for _, tag := range order {
				ui.Text(strings.ToUpper(tag)).Style(small, s.MarginTop(4))
				grid(groups[tag], true)
			}
			ui.Text("Enter on a placed block makes it a part to carve.").Style(small)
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
		}
	})
}
