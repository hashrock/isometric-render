package editor

import (
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hashrock/isometric-render/engine"
)

// Aids for carving a part on its stage: a strip of materials, a cut that
// hides the layers above one to reach inside, mirrored edits, fill, clear
// and turn for the frame shown, and the previous frame as an onion skin.
//
// The cut hides layers by emptying them in the entry shown; what they held
// waits in st.above, so the frame as it stands is always the entry's
// visible layers with st.above's hidden ones (shownFull). Undo snapshots
// carry st.above and the frames with the palette (partSnap).

// partSnap is the part's frames on its stage, for undo.
type partSnap struct {
	frames [][]uint8
	idx    int
	above  []uint8
	cut    int
}

// onPartStage reports whether a part is on the stage.
func (e *Editor) onPartStage() bool { return e.stage != nil && e.stage.part != 0 }

// A big part (2×2×2 cells) is edited the same way, as one canvas of
// 8×8×8 voxels: its frames, the cut and the mirrors span the cells, and
// the stage shows each cell's share in an entry of its own (st.parts, in
// the order x + 2y + 4z). A frame is res³ voxels, x fastest, then y, then
// z, res being Sub for a part and 2·Sub for a big part.

// cells is how many cells across the part on the stage is.
func (st *stageState) cells() int { return max(st.n, 1) }

// res is how many voxels across the part on the stage is.
func (st *stageState) res() int { return st.cells() * engine.Sub }

// cutOf is how many layers of the part show.
func (st *stageState) cutOf() int {
	if st.cut <= 0 || st.cut > st.res() {
		return st.res()
	}
	return st.cut
}

// fineCoords and fineIndex convert between a voxel of a frame r voxels
// across and its index.
func fineCoords(i, r int) (x, y, z int) { return i % r, i / r % r, i / (r * r) }
func fineIndex(x, y, z, r int) int      { return x + y*r + z*r*r }

// gather is the frame shown as the stage's entries hold it.
func (e *Editor) gather() []uint8 {
	st := e.stage
	n := st.cells()
	r := n * engine.Sub
	out := make([]uint8, r*r*r)
	for o, id := range st.parts {
		ox, oy, oz := fineCoords(o, n)
		for i, m := range e.Scene.World.Palette[id].Part {
			x, y, z := engine.SubCoords(i)
			out[fineIndex(ox*engine.Sub+x, oy*engine.Sub+y, oz*engine.Sub+z, r)] = m
		}
	}
	return out
}

// shownFull is the frame shown as it stands, hidden layers too.
func (e *Editor) shownFull() []uint8 {
	st := e.stage
	return withAbove(e.gather(), st.above, st.cutOf())
}

// withAbove puts the layers from cut up of above over sub.
func withAbove(sub, above []uint8, cut int) []uint8 {
	if above == nil {
		return sub
	}
	r := cubeSide(len(above))
	for i, m := range above {
		if _, _, z := fineCoords(i, r); z >= cut {
			sub[i] = m
		}
	}
	return sub
}

// cubeSide is the side of a cube of n voxels.
func cubeSide(n int) int {
	r := 1
	for r*r*r < n {
		r++
	}
	return r
}

// showSub shows frame sub on the stage, its layers above the cut hidden.
func (e *Editor) showSub(sub []uint8) {
	st := e.stage
	w := e.Scene.World
	if len(st.above) != len(sub) {
		st.above = make([]uint8, len(sub))
	}
	n := st.cells()
	r := n * engine.Sub
	cut := st.cutOf()
	for i, m := range sub {
		x, y, z := fineCoords(i, r)
		bt := &w.Palette[st.parts[fineIndex(x/engine.Sub, y/engine.Sub, z/engine.Sub, n)]]
		j := engine.SubIndex(x%engine.Sub, y%engine.Sub, z%engine.Sub)
		if z < cut {
			bt.Part[j], st.above[i] = m, 0
		} else {
			bt.Part[j], st.above[i] = 0, m
		}
	}
	for _, id := range st.parts {
		w.UpdatePart(id)
	}
	e.iconsChanged()
	e.partMats.Set(e.partMats.Peek() + 1)
}

// setCut shows the part's layers below cut only (1 to res).
func (e *Editor) setCut(cut int) {
	if !e.onPartStage() {
		return
	}
	cut = min(max(cut, 1), e.stage.res())
	full := e.shownFull()
	e.stage.cut = cut
	e.partCut.Set(cut)
	e.showSub(full)
	e.changed()
}

// partSnapshot is the stage's frames for a snapshot, nil off a part stage.
func (e *Editor) partSnapshot() *partSnap {
	if !e.onPartStage() {
		return nil
	}
	st := e.stage
	ps := &partSnap{idx: e.frameIdx.Peek(), cut: st.cutOf(), above: append([]uint8(nil), st.above...)}
	for _, f := range st.frames {
		ps.frames = append(ps.frames, append([]uint8(nil), f...))
	}
	return ps
}

// restorePart brings back the stage's frames after the palette came back
// from a snapshot, keeping today's cut.
func (e *Editor) restorePart(ps *partSnap) {
	if !e.onPartStage() || ps == nil || int(slices.Max(e.stage.parts)) >= len(e.Scene.World.Palette) {
		return
	}
	st := e.stage
	full := withAbove(e.gather(), ps.above, ps.cut)
	st.frames = nil
	for _, f := range ps.frames {
		st.frames = append(st.frames, append([]uint8(nil), f...))
	}
	k := min(ps.idx, len(st.frames)-1)
	copy(st.frames[k], full)
	e.frameIdx.Set(k)
	e.frameCount.Set(len(st.frames))
	e.showSub(full)
}

// partTargets is voxel sx, sy, sz of the part being edited (counted from
// its first cell's corner) and its mirror images on the stage, across all
// its cells; layers the cut hides are left out.
func (e *Editor) partTargets(sx, sy, sz int) [][3]int {
	out := [][3]int{{sx, sy, sz}}
	st := e.stage
	if st == nil || st.part == 0 || st.part != e.in.part {
		return out
	}
	if sz >= st.cutOf() {
		return nil
	}
	r := st.res()
	if e.mirrorX.Peek() {
		for _, c := range out {
			if m := [3]int{r - 1 - c[0], c[1], c[2]}; !slices.Contains(out, m) {
				out = append(out, m)
			}
		}
	}
	if e.mirrorY.Peek() {
		for _, c := range out {
			if m := [3]int{c[0], r - 1 - c[1], c[2]}; !slices.Contains(out, m) {
				out = append(out, m)
			}
		}
	}
	return out
}

// partMaterial is the slot's material for a part, or 0 with a toast.
func (e *Editor) partMaterial() engine.ID {
	b := e.currentBlock()
	if bt := e.Scene.World.Block(b); bt == nil || bt.IsPart() || b > 255 {
		e.toast("Choose a material (one of the first 255 blocks) for the slot")
		return 0
	}
	return b
}

// setVisible sets every shown sub-voxel of the frame to m, as one step.
func (e *Editor) setVisible(m engine.ID) {
	if !e.onPartStage() {
		return
	}
	e.framePlay.Set(false)
	e.checkpoint()
	full := e.shownFull()
	cut := e.stage.cutOf()
	r := e.stage.res()
	for i := range full {
		if _, _, z := fineCoords(i, r); z < cut {
			full[i] = uint8(m)
		}
	}
	e.showSub(full)
	e.changed()
}

// fillFrame fills the frame's shown layers with the slot's material.
func (e *Editor) fillFrame() {
	if !e.onPartStage() {
		return
	}
	if m := e.partMaterial(); m != 0 {
		e.setVisible(m)
	}
}

// clearFrame empties the frame's shown layers.
func (e *Editor) clearFrame() { e.setVisible(0) }

// turnFrame turns the whole frame a quarter turn about Z, as one step.
func (e *Editor) turnFrame() {
	if !e.onPartStage() {
		return
	}
	e.framePlay.Set(false)
	e.checkpoint()
	e.showSub(engine.TurnPart(e.shownFull()))
	e.changed()
}

// stepFrame shows the frame d after the one shown.
func (e *Editor) stepFrame(d int) {
	if !e.onPartStage() {
		return
	}
	e.framePlay.Set(false)
	e.showFrame(e.frameIdx.Peek()+d, true)
}

// partUsed is the materials in the part's frames, most used first.
func (e *Editor) partUsed() []engine.ID {
	st := e.stage
	if st == nil || st.part == 0 {
		return nil
	}
	count := map[engine.ID]int{}
	add := func(sub []uint8) {
		for _, m := range sub {
			if m != 0 {
				count[engine.ID(m)]++
			}
		}
	}
	k := e.frameIdx.Peek()
	for i, f := range st.frames {
		if i != k {
			add(f)
		}
	}
	add(e.shownFull())
	var ids []engine.ID
	for id := range count {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b engine.ID) int {
		if count[a] != count[b] {
			return count[b] - count[a]
		}
		return int(a) - int(b)
	})
	return ids
}

// partMaterials are the materials a part may hold, in palette order.
func (e *Editor) partMaterials() []engine.ID {
	pal := e.Scene.World.Palette
	var ids []engine.ID
	for i := 1; i < min(len(pal), 256); i++ {
		if _, r := engine.SplitTurn(pal[i].Name); !pal[i].IsPart() && r == 0 {
			ids = append(ids, engine.ID(i))
		}
	}
	return ids
}

// partPanel is the part's tools beside it on its stage: materials, the
// cut, mirrors, fill, clear, turn and the onion skin.
func (e *Editor) partPanel() {
	section("puzzle", "PART TOOLS", func() {
		ui.DynamicOn(func() [2]int { return [2]int{e.partMats.Get(), e.paletteVer.Get()} }, func([2]int) {
			used := e.partUsed()
			ui.Text("In this part").Style(small)
			e.swatches(used)
			var rest []engine.ID
			for _, id := range e.partMaterials() {
				if !slices.Contains(used, id) {
					rest = append(rest, id)
				}
			}
			ui.Text("Materials — more in Blocks on the left").Style(small)
			e.swatches(rest[:min(len(rest), 3*swatchCols)])
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.MarginTop(4)).Children(func() {
			ui.Icon(icon("layers")).Style(s.Width(14), s.Height(14), s.TextColor(textDim))
			ui.Text("Layers").Style(small, s.Width(40))
			ui.Row().Style(s.Grow(1), s.Height(28), s.Radius(14), s.Background(tileBg), s.Align(s.Center), s.PaddingX(3), s.Gap(2)).Children(func() {
				ui.DynamicOn(e.partRes.Get, func(res int) {
					for k := 1; k <= res; k++ {
						tip := fmt.Sprintf("Show layers 1–%d, hide the ones above  ([ / ])", k)
						if k == res {
							tip = "Show every layer  (])"
						}
						ui.Row().Style(s.Grow(1), s.Basis(0), s.Height(22), s.Radius(11), s.Align(s.Center), s.Justify(s.Center),
							s.Background(func() s.Color {
								if e.partCut.Get() >= k {
									return accentDim
								}
								return s.RGBA(0, 0, 0, 0)
							}), s.Hover(s.Background(tileHover))).
							Label(fmt.Sprintf("Layers up to %d", k)).Tooltip(tip).OnClick(func() { e.setCut(k) }).Children(func() {
							ui.Text(fmt.Sprint(k)).Style(s.FontSize(11), s.TextColor(func() s.Color {
								if e.partCut.Get() >= k {
									return textMain
								}
								return textDim
							}))
						})
					}
				})
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			pill(e.mirrorX, "flip-horizontal-2", "Mirror X", "Mirror edits across the part's middle along X (across all its cells)")
			pill(e.mirrorY, "flip-vertical-2", "Mirror Y", "Mirror edits across the part's middle along Y (across all its cells)")
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			act := func(ic, label, tip string, fn func()) {
				ui.Row().Style(s.Grow(1), s.Basis(0), s.Height(30), s.Gap(5), s.Align(s.Center), s.Justify(s.Center), s.Radius(8),
					s.Background(tileBg), s.Hover(s.Background(tileHover))).
					Label(label).Tooltip(tip).OnClick(fn).Children(func() {
					ui.Icon(icon(ic)).Style(s.Width(14), s.Height(14), s.TextColor(textMain))
					ui.Text(label).Style(s.FontSize(11), s.TextColor(textMain))
				})
			}
			act("paint-bucket", "Fill", "Fill the frame's shown layers with the slot's material", e.fillFrame)
			act("square-x", "Clear", "Empty the frame's shown layers", e.clearFrame)
			act("rotate-cw", "Turn", "Turn the frame a quarter turn", e.turnFrame)
		})
		ui.Show(func() bool { return e.frameCount.Get() > 1 }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				pill(e.onion, "ghost", "Onion skin", "Show the previous frame's voxels faintly, where this frame has none  (frames: , / .)")
			})
		})
	})
}

const swatchCols = 6

// swatches is a grid of materials; a click puts one in the hotbar slot.
func (e *Editor) swatches(ids []engine.ID) {
	if len(ids) == 0 {
		ui.Text("—").Style(small)
		return
	}
	const cols = swatchCols
	for row := 0; row < len(ids); row += cols {
		ui.Row().Style(s.Gap(4)).Children(func() {
			for _, b := range ids[row:min(row+cols, len(ids))] {
				name, _ := engine.SplitTurn(e.Scene.World.Palette[b].Name)
				ui.Box().Style(s.Width(30), s.Height(30), s.Radius(6),
					s.Background(func() s.Color {
						if e.hotbar.Get()[e.slot.Get()] == b {
							return s.RGBA(91, 140, 255, 0.5)
						}
						return tileBg
					}), s.Hover(s.Background(tileHover))).
					Label("Material " + name).Tooltip(name + " — to the hotbar slot").
					OnClick(func() {
						hb := e.hotbar.Peek()
						hb[e.slot.Peek()] = b
						e.hotbar.Set(hb)
						e.stamp.Set("")
					}).
					Draw(func(p *ui.Painter, r ui.Rect) {
						if bt := e.Scene.World.Block(b); bt != nil {
							DrawCube(p, r.X+r.W/2, r.Y+r.H/2+1, 8, bt)
						}
					})
			}
		})
	}
}

// drawPartAids draws the cut, the mirror planes and the onion skin over
// the part on its stage.
func (e *Editor) drawPartAids(p *ui.Painter, v *engine.View) {
	st := e.stage
	if st == nil || st.part == 0 || e.in.kind != insidePart {
		return
	}
	c := e.in.cell
	lo := engine.V(float64(c[0]), float64(c[1]), float64(c[2]))
	cut := st.cutOf()
	n := float64(st.cells())
	r := st.res()
	const u = 1.0 / engine.Sub
	if cut < r {
		z := float64(cut) * u
		e.wireBoxV(p, v, lo.Add(engine.V(0, 0, z)), lo.Add(engine.V(n, n, z)), s.RGBA(120, 200, 255, 0.8), 1.4)
	}
	h := float64(cut) * u
	if e.mirrorX.Peek() {
		e.wireBoxV(p, v, lo.Add(engine.V(n/2, 0, 0)), lo.Add(engine.V(n/2, n, h)), s.RGBA(255, 120, 200, 0.75), 1.2)
	}
	if e.mirrorY.Peek() {
		e.wireBoxV(p, v, lo.Add(engine.V(0, n/2, 0)), lo.Add(engine.V(n, n/2, h)), s.RGBA(255, 120, 200, 0.75), 1.2)
	}
	if !e.onion.Peek() || len(st.frames) < 2 || e.framePlay.Peek() {
		return
	}
	nf := len(st.frames)
	prev := st.frames[(e.frameIdx.Peek()-1+nf)%nf]
	cur := e.gather()
	col := s.RGBA(255, 170, 90, 0.6)
	for i, m := range prev {
		sx, sy, sz := fineCoords(i, r)
		if m == 0 || cur[i] != 0 || sz >= cut {
			continue
		}
		a := lo.Add(engine.V(float64(sx)*u, float64(sy)*u, float64(sz)*u))
		e.wireBoxV(p, v, a.Add(engine.V(0.02, 0.02, 0.02)), a.Add(engine.V(u-0.02, u-0.02, u-0.02)), col, 1)
	}
}
