package editor

import (
	"embed"
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hashrock/isometric-render/engine"
)

// Icons are Lucide's (ISC, icons/LICENSE).
//
//go:embed icons/*.svg
var iconFS embed.FS

var lucide = map[string]*ui.SVG{}

// icon returns the Lucide icon of that name.
func icon(name string) *ui.SVG {
	if sv, ok := lucide[name]; ok {
		return sv
	}
	b, err := iconFS.ReadFile("icons/" + name + ".svg")
	if err != nil {
		panic("no icon " + name)
	}
	sv := ui.MustParseSVG(b)
	lucide[name] = sv
	return sv
}

var (
	cardBg    = s.Hex("#222633")
	tileBg    = s.Hex("#2a2f3d")
	tileHover = s.Hex("#343a4b")
	accentDim = s.RGBA(91, 140, 255, 0.22)
)

// section is a card with an icon and a title over its controls.
func section(ic, title string, fn func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(10), s.Radius(10), s.Background(cardBg)).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Icon(icon(ic)).Style(s.Width(13), s.Height(13), s.TextColor(accent))
			ui.Text(title).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(textDim), s.LetterSpacing(0.6))
		})
		fn()
	})
}

// iconButton is a toolbar button showing only an icon, with a tip.
func iconButton(ic, tip string, fn func()) ui.Element {
	return ui.Button("").Label(tip).Tooltip(tip).Style(s.Width(32), s.Height(30), s.PaddingX(0)).OnClick(fn).Children(func() {
		ui.Icon(icon(ic)).Style(s.Width(16), s.Height(16))
	})
}

type tileItem struct{ icon, label string }

// tiles is a row of choices, each an icon over its name; the chosen one
// lights up.
func tiles(items []tileItem, chosen func() int, choose func(int)) {
	tileGrid(items, len(items), chosen, choose)
}

// tileGrid is tiles in rows of cols; a short last row keeps the columns.
func tileGrid(items []tileItem, cols int, chosen func() int, choose func(int)) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		for start := 0; start < len(items); start += cols {
			tileRow(items, start, cols, chosen, choose)
		}
	})
}

func tileRow(items []tileItem, start, cols int, chosen func() int, choose func(int)) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		for k := range cols {
			i := start + k
			if i >= len(items) {
				ui.Box().Style(s.Grow(1), s.Basis(0))
				continue
			}
			it := items[i]
			on := func() bool { return chosen() == i }
			ui.Column().Style(s.Grow(1), s.Basis(0), s.Height(48), s.Gap(3), s.Align(s.Center), s.Justify(s.Center), s.Radius(7),
				s.Background(func() s.Color {
					if on() {
						return accentDim
					}
					return tileBg
				}),
				s.BorderWidth(1), s.BorderColor(func() s.Color {
					if on() {
						return accent
					}
					return s.RGBA(0, 0, 0, 0)
				}),
				s.Hover(s.Background(tileHover))).
				Label(it.label).Tooltip(it.label).OnClick(func() { choose(i) }).Children(func() {
				ui.Icon(icon(it.icon)).Style(s.Width(18), s.Height(18), s.TextColor(func() s.Color {
					if on() {
						return s.Hex("#ffffff")
					}
					return textDim
				}))
				ui.Text(it.label).Style(s.FontSize(10), s.TextColor(func() s.Color {
					if on() {
						return textMain
					}
					return textDim
				}))
			})
		}
	})
}

// sliderRow is a slider with an icon before it and its value after.
func sliderRow(ic, label string, sig *ui.Signal[float64], lo, hi float64, format string) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Tooltip(label).Children(func() {
		ui.Icon(icon(ic)).Style(s.Width(15), s.Height(15), s.TextColor(textDim))
		ui.Slider(sig, lo, hi).Label(label).Style(s.Grow(1))
		ui.Text(func() string { return fmt.Sprintf(format, sig.Get()) }).Style(s.FontSize(11), s.TextColor(textMain), s.Width(34), s.TextAlign(s.End))
	})
}

// pill is a switch drawn as an icon and a name that light up when on.
func pill(sig *ui.Signal[bool], ic, label, tip string) {
	ui.Row().Style(s.Grow(1), s.Basis(0), s.Height(30), s.Gap(6), s.PaddingX(8), s.Align(s.Center), s.Justify(s.Center), s.Radius(15),
		s.Background(func() s.Color {
			if sig.Get() {
				return accentDim
			}
			return tileBg
		}),
		s.BorderWidth(1), s.BorderColor(func() s.Color {
			if sig.Get() {
				return accent
			}
			return s.RGBA(0, 0, 0, 0)
		}), s.Hover(s.Background(tileHover))).
		Label(label).Tooltip(tip).OnClick(func() { sig.Set(!sig.Peek()) }).Children(func() {
		ui.Icon(icon(ic)).Style(s.Width(14), s.Height(14), s.TextColor(func() s.Color {
			if sig.Get() {
				return s.Hex("#ffffff")
			}
			return textDim
		}))
		ui.Text(label).Style(s.FontSize(11), s.TextColor(func() s.Color {
			if sig.Get() {
				return textMain
			}
			return textDim
		}))
	})
}

func hexColor(h string) s.Color { return s.Hex(h) }

// ----- the sun dial -----

// sunDial sets the sun's direction and height together: the ground of the
// scene seen as the viewport sees it, turning with the camera. Where the
// pointer is on the ground is where the sun stands over: at the rim it is
// low, at the middle high. A post in the middle casts its shadow.
func (e *Editor) sunDial() {
	var el ui.Element
	var size ui.Rect
	// geometry, from the box's size: the center, and the screen vectors of
	// the world's x and y at a scale that makes the ground's rim R wide
	geom := func(w, h float32) (cx, cy float32, ex, ey [2]float64, sc float64) {
		a := e.camAngle.Peek() * math.Pi / 180
		c, sn := math.Cos(a), math.Sin(a)
		R := float64(min(w/2-16, (h - 40)))
		sc = R / math.Sqrt2
		return w / 2, h*0.62 + 2, [2]float64{(c - sn) * sc, (c + sn) * sc / 2}, [2]float64{(-sn - c) * sc, (c - sn) * sc / 2}, sc
	}
	set := func(x, y float32) {
		cx, cy, ex, ey, _ := geom(size.W, size.H)
		px, py := float64(x-cx), float64(y-cy)
		det := ex[0]*ey[1] - ey[0]*ex[1]
		wx := (px*ey[1] - ey[0]*py) / det
		wy := (ex[0]*py - ex[1]*px) / det
		rho := math.Min(math.Hypot(wx, wy), 1)
		az := math.Mod(math.Atan2(wy, wx)*180/math.Pi+360, 360)
		el := math.Max(3, math.Min(89, math.Acos(rho)*180/math.Pi))
		e.sunAz.Set(math.Round(az))
		e.sunEl.Set(math.Round(el))
	}
	down := false
	el = ui.Box().Style(s.Width(s.Fill), s.Height(150), s.Radius(8), s.Cursor(s.CursorPointer)).
		Label("Sun").Tooltip("Drag: where the sun stands; the rim is low, the middle high").
		OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				down = true
				set(ev.X, ev.Y)
			case ui.PointerMove:
				if down {
					set(ev.X, ev.Y)
				}
			case ui.PointerRelease, ui.PointerCancel:
				down = false
			}
		}).
		Draw(func(p *ui.Painter, r ui.Rect) {
			size = r
			cx, cy, ex, ey, sc := geom(r.W, r.H)
			cx, cy = cx+r.X, cy+r.Y
			az, elv := e.sunAz.Peek()*math.Pi/180, e.sunEl.Peek()*math.Pi/180
			hi := float32(math.Sin(elv))
			// the sky: warm and dark when the sun is low, blue when high
			low := 1 - hi
			top := s.RGB(uint8(30+30*hi), uint8(40+70*hi), uint8(70+120*hi))
			bot := s.RGB(uint8(60+170*low+40*hi), uint8(60+80*low+90*hi), uint8(70+20*low+130*hi))
			p.FillGradient(r, ui.LinearGradient{From: top, To: bot, Angle: 180}, 8)
			at := func(wx, wy, wz float64) (float32, float32) {
				return cx + float32(wx*ex[0]+wy*ey[0]), cy + float32(wx*ex[1]+wy*ey[1]-wz*engine.K*sc)
			}
			// the ground
			var g ui.Path
			for i := 0; i <= 64; i++ {
				t := float64(i) / 64 * 2 * math.Pi
				x, y := at(math.Cos(t), math.Sin(t), 0)
				if i == 0 {
					g.MoveTo(x, y)
				} else {
					g.LineTo(x, y)
				}
			}
			g.Close()
			sx, sy := at(math.Cos(az), math.Sin(az), 0)
			lit := float32(0.25 + 0.6*hi)
			p.FillPathRadialGradient(&g, ui.RadialGradient{Stops: []ui.GradientStop{
				{Color: s.RGBA(120, 170, 110, lit), At: 0}, {Color: s.RGBA(40, 60, 50, 0.9), At: 1},
			}, Center: ui.Point{X: (sx - r.X) / r.W, Y: (sy - r.Y) / r.H}, Radius: r.W * 0.9})
			p.StrokePath(&g, 1, s.RGBA(255, 255, 255, 0.25))
			// rings of equal height (30°, 60°) and the directions every 45°
			for _, a := range []float64{30, 60} {
				var ring ui.Path
				rr := math.Cos(a * math.Pi / 180)
				for i := 0; i <= 48; i++ {
					t := float64(i) / 48 * 2 * math.Pi
					x, y := at(rr*math.Cos(t), rr*math.Sin(t), 0)
					if i == 0 {
						ring.MoveTo(x, y)
					} else {
						ring.LineTo(x, y)
					}
				}
				ring.Dash(0, 3, 3)
				p.StrokePath(&ring, 1, s.RGBA(255, 255, 255, 0.14))
			}
			for i := range 8 {
				t := float64(i) * math.Pi / 4
				x0, y0 := at(0.9*math.Cos(t), 0.9*math.Sin(t), 0)
				x1, y1 := at(math.Cos(t), math.Sin(t), 0)
				w := float32(1)
				if i%2 == 0 {
					w = 2
				}
				p.Line(x0, y0, x1, y1, w, s.RGBA(255, 255, 255, 0.35))
			}
			// +x and +y, as the world names them
			for _, ax := range []struct {
				x, y float64
				n    string
			}{{1.18, 0, "x"}, {0, 1.18, "y"}} {
				x, y := at(ax.x, ax.y, 0)
				l := p.ShapeText(ax.n, s.Of(s.FontSize(10)), 20)
				p.Text(l, x-3, y-7, s.RGBA(255, 255, 255, 0.45))
			}
			// the post and its shadow, away from the sun
			const post = 0.28
			ln := math.Min(post/math.Tan(elv), 1.1)
			bx, by := at(0, 0, 0)
			tx, ty := at(-math.Cos(az)*ln, -math.Sin(az)*ln, 0)
			p.Line(bx, by, tx, ty, 7, s.RGBA(0, 0, 0, 0.35))
			hx, hy := at(0, 0, post)
			p.Line(bx, by, hx, hy, 5, s.Hex("#d9dde8"))
			// the sun, over its point on the ground
			rho := math.Cos(elv)
			gx, gy := at(math.Cos(az)*rho, math.Sin(az)*rho, 0)
			ux, uy := at(math.Cos(az)*rho, math.Sin(az)*rho, math.Sin(elv))
			var drop ui.Path
			drop.MoveTo(gx, gy).LineTo(ux, uy).Dash(0, 2, 3)
			p.StrokePath(&drop, 1, s.RGBA(255, 230, 160, 0.6))
			p.Fill(ui.Rect{X: gx - 3, Y: gy - 1.5, W: 6, H: 3}, s.RGBA(255, 230, 160, 0.8), 1.5)
			p.FillRadialGradient(ui.Rect{X: ux - 18, Y: uy - 18, W: 36, H: 36}, ui.RadialGradient{Stops: []ui.GradientStop{
				{Color: s.RGBA(255, 220, 140, 0.55), At: 0}, {Color: s.RGBA(255, 200, 120, 0), At: 1},
			}}, 18)
			p.Fill(ui.Rect{X: ux - 6, Y: uy - 6, W: 12, H: 12}, s.Hex("#ffd36b"), 6)
			p.Border(ui.Rect{X: ux - 6, Y: uy - 6, W: 12, H: 12}, s.Hex("#fff3c4"), 1.5, 6)
		})
	ui.Effect(func() {
		e.sunAz.Get()
		e.sunEl.Get()
		e.camAngle.Get()
		el.Repaint()
	})
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Icon(icon("sun")).Style(s.Width(13), s.Height(13), s.TextColor(textDim))
		ui.Text(func() string { return fmt.Sprintf("direction %3.0f°", e.sunAz.Get()) }).Style(s.FontSize(11), s.TextColor(textMain), s.Grow(1))
		ui.Text(func() string { return fmt.Sprintf("height %2.0f°", e.sunEl.Get()) }).Style(s.FontSize(11), s.TextColor(textMain))
	})
}

// ----- the light's color and strength -----

// lampPad shows the light the Light tool hangs: its color as a glow whose
// size is its intensity; dragging across sets the intensity.
func (e *Editor) lampPad() {
	var el ui.Element
	const lo, hi = 0.5, 15.0
	var w float32
	set := func(x float32) {
		f := math.Max(0, math.Min(1, float64(x/w)))
		e.lightInt.Set(math.Round(lo*math.Pow(hi/lo, f)*10) / 10)
		e.tool.Set(ToolLight)
	}
	down := false
	ui.Row().Style(s.Gap(6), s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
		for _, c := range []string{"#ffb15c", "#ffe2b0", "#7fd6ff", "#ff7fb6", "#9dff8a", "#b18cff"} {
			ui.Box().Style(s.Width(26), s.Height(26), s.Radius(13), s.Background(hexColor(c)),
				s.BorderWidth(func() float32 {
					if e.lightCol.Get() == c {
						return 3
					}
					return 0
				}), s.BorderColor(s.RGB(255, 255, 255)), s.Hover(s.Scale(1.1))).
				Label("Light color " + c).Tooltip("Light color").
				OnClick(func() { e.lightCol.Set(c); e.tool.Set(ToolLight) })
		}
	})
	el = ui.Box().Style(s.Width(s.Fill), s.Height(64), s.Radius(8), s.Background(s.Hex("#12141b")), s.Cursor(s.CursorResizeEW)).
		Label("Light intensity").Tooltip("Drag across: the light's intensity").
		OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				down = true
				set(ev.X)
			case ui.PointerMove:
				if down {
					set(ev.X)
				}
			case ui.PointerRelease, ui.PointerCancel:
				down = false
			}
		}).
		Draw(func(p *ui.Painter, r ui.Rect) {
			w = r.W
			v := e.lightInt.Peek()
			f := float32(math.Log(v/lo) / math.Log(hi/lo))
			col := p.Theme().Resolve(hexColor(e.lightCol.Peek()))
			// the floor it lights, and the glow over it
			cx := r.X + r.W*f
			rad := 14 + 46*f
			p.Clip(r, 8, func() {
				p.FillRadialGradient(ui.Rect{X: cx - rad*2, Y: r.Y + r.H - rad, W: rad * 4, H: rad * 2}, ui.RadialGradient{Stops: []ui.GradientStop{
					{Color: s.RGBA(col.R, col.G, col.B, 0.45), At: 0}, {Color: s.RGBA(col.R, col.G, col.B, 0), At: 1},
				}}, 0)
				p.FillRadialGradient(ui.Rect{X: cx - rad, Y: r.Y + r.H/2 - rad, W: rad * 2, H: rad * 2}, ui.RadialGradient{Stops: []ui.GradientStop{
					{Color: s.RGBA(col.R, col.G, col.B, 0.8), At: 0}, {Color: s.RGBA(col.R, col.G, col.B, 0), At: 1},
				}}, rad)
			})
			p.Fill(ui.Rect{X: cx - 5, Y: r.Y + r.H/2 - 5, W: 10, H: 10}, s.RGB(255, 255, 255), 5)
			// the scale's ticks
			for i := 0; i <= 10; i++ {
				x := r.X + 6 + (r.W-12)*float32(i)/10
				p.Line(x, r.Y+r.H-5, x, r.Y+r.H-2, 1, s.RGBA(255, 255, 255, 0.25))
			}
			l := p.ShapeText(fmt.Sprintf("%.1f", v), s.Of(s.FontSize(11)), 60)
			p.Text(l, r.X+8, r.Y+6, s.RGBA(255, 255, 255, 0.8))
		})
	ui.Effect(func() {
		e.lightInt.Get()
		e.lightCol.Get()
		el.Repaint()
	})
}
