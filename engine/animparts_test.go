package engine

import (
	"bytes"
	"testing"
)

func TestAnimParts(t *testing.T) {
	pal := DefaultPalette()
	w := &World{Palette: pal}
	if len(animParts) < 10 {
		t.Fatalf("only %d animated parts", len(animParts))
	}
	for _, text := range animParts {
		d, err := ParsePart(pal, text)
		if err != nil {
			t.Fatal(err)
		}
		fs := d.frames()
		if len(fs) < 2 || d.FPS <= 0 {
			t.Errorf("%s: %d frames at %g fps", d.Name, len(fs), d.FPS)
		}
		for i := range fs {
			for j := range i {
				if bytes.Equal(fs[i], fs[j]) {
					t.Errorf("%s: frames %d and %d are the same", d.Name, j, i)
				}
			}
		}
		id := w.Named(d.Name)
		if id == 0 {
			t.Errorf("%s is not in the default palette", d.Name)
			continue
		}
		b := pal[id]
		if b.Tags != "animated" || b.Frames != len(fs) || b.Frame != 0 || b.FPS != d.FPS {
			t.Errorf("%s: tags %q, frames %d, frame %d, fps %g", d.Name, b.Tags, b.Frames, b.Frame, b.FPS)
		}
		for k := range fs {
			if f := pal[w.FrameOf(id, k)]; !bytes.Equal(f.Part, fs[k]) || f.Frame != k {
				t.Errorf("%s: frame %d is not where FrameOf says", d.Name, k)
			}
		}
		if d.Turn && w.Named(d.Name+"@w") == 0 {
			t.Errorf("%s has no turned variant", d.Name)
		}
		if bytes.Count(b.Part, []byte{0}) == len(b.Part) {
			t.Errorf("%s is empty", d.Name)
		}
	}
	// They come after the library's pieces: no earlier index moved.
	last := 0
	for i, b := range pal {
		if b.IsPiece() {
			last = i
		}
	}
	for _, text := range animParts {
		d, _ := ParsePart(pal, text)
		if int(w.Named(d.Name)) < last {
			t.Errorf("%s comes before the pieces", d.Name)
		}
	}
}
