package engine

import (
	"math"
	"testing"
	"time"
)

func idNamed(w *World, name string) ID {
	for i := range w.Palette {
		if w.Palette[i].Name == name {
			return ID(i)
		}
	}
	panic(name)
}

// TestRebake: lighting again only the faces an edit affects gives the
// light of lighting them all.
func TestRebake(t *testing.T) {
	sc := DemoScene(32)
	base, _ := sc.Build()
	cx, cy := base.W/2, base.D/2
	stone, lamp := idNamed(base, "stone"), idNamed(base, "lamp")
	part := base.NewPart("carved", stone)
	base.Set(cx-3, cy-3, base.Height(cx-3, cy-3), part)
	edits := []struct {
		name string
		do   func(w *World)
	}{
		{"block", func(w *World) { z := w.Height(cx, cy); w.Set(cx, cy, z, stone); w.Set(cx+1, cy, z, stone) }},
		{"pillar", func(w *World) {
			for range 14 {
				h := w.Height(cx-6, cy+4)
				w.Set(cx-6, cy+4, h, stone)
				w.Set(cx-5, cy+4, h, stone)
			}
		}},
		{"dig", func(w *World) {
			for dx := range 4 {
				for dy := range 4 {
					w.Set(cx+5+dx, cy-5+dy, w.Height(cx+5+dx, cy-5+dy)-1, 0)
				}
			}
		}},
		{"lamp", func(w *World) { w.Set(cx+3, cy+3, w.Height(cx+3, cy+3), lamp) }},
		{"carve", func(w *World) {
			// a part's sub-voxels: the cells holding it change
			for i := range 16 {
				w.Palette[part].Part[48+i] = 0
			}
			w.UpdatePart(part)
		}},
	}
	for _, q := range []Quality{QualityDraft, QualityHigh} {
		oldL := NewLighter(base, sc.Env, sc.Lights, q)
		oldLm := oldL.Bake()
		for _, ed := range edits {
			w := base.Clone()
			ed.do(w)
			L := NewLighter(w, sc.Env, sc.Lights, q)
			t0 := time.Now()
			dirty := L.Affected(oldL)
			n := 0
			lm := L.Rebake(oldLm, func(fr FaceRef) bool {
				d := dirty(fr)
				if d {
					n++
				}
				return d
			})
			inc := time.Since(t0)
			t0 = time.Now()
			full := NewLighter(w, sc.Env, sc.Lights, q).Bake()
			all := time.Since(t0)
			var worst, sum float64
			wi := 0
			for i := range full.Data {
				a, b := full.Data[i], lm.Data[i]
				// as the eye sees it: relative to the light there
				e := math.Max(math.Abs(a.X-b.X), math.Max(math.Abs(a.Y-b.Y), math.Abs(a.Z-b.Z))) / (0.05 + math.Max(a.X, math.Max(a.Y, a.Z)))
				if e > worst {
					worst, wi = e, i
				}
				sum += e
			}
			t.Logf("%s %-6s: %5d of %5d faces lit again (%4.1f%%), %v vs %v; worst %.3f, mean %.5f",
				map[int]string{1: "draft", 2: "high"}[q.Lattice], ed.name, n, len(lm.Faces), 100*float64(n)/float64(len(lm.Faces)), inc.Round(time.Millisecond), all.Round(time.Millisecond), worst, sum/float64(len(full.Data)))
			if worst > 1e-9 {
				fr := lm.Faces[wi/((lm.N+1)*(lm.N+1))]
				t.Errorf("%s: lit again differs from lit whole by %.3f, at %+v", ed.name, worst, fr)
			}
		}
	}
}
