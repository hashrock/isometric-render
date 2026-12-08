package engine

import "testing"

// TestSetPart: a part read whole and written back with another frame
// moves to the palette's end, and placed copies follow at their turn.
func TestSetPart(t *testing.T) {
	sc := &Scene{World: NewWorld(8, 8, 4)}
	w := sc.World
	stone := w.Named("stone")
	d := PartDef{Name: "box", Turn: true, Sub: make([]uint8, Sub*Sub*Sub)}
	d.Sub[0] = uint8(stone)
	if err := w.AddPart(d); err != nil {
		t.Fatal(err)
	}
	first := w.Named("box")
	w.Set(1, 1, 1, first+2) // turned
	got, f, ok := w.PartOf(first + 2)
	if !ok || f != first || !got.Turn || len(got.More) != 0 {
		t.Fatalf("PartOf: %v %v %+v", ok, f, got)
	}
	// the same size: in place
	got.Sub[1] = uint8(stone)
	if at, err := sc.SetPart(first, got); err != nil || at != first || w.Palette[first].Part[1] == 0 {
		t.Fatalf("in place: %v %v", at, err)
	}
	// a second frame: moved
	f2 := append([]uint8(nil), got.Sub...)
	f2[2] = uint8(stone)
	got.More, got.FPS = [][]uint8{f2}, 4
	at, err := sc.SetPart(first, got)
	if err != nil || at == first {
		t.Fatalf("moved: %v %v", at, err)
	}
	if v := w.Get(1, 1, 1); v != at+2 {
		t.Fatalf("the placed copy is %d, want %d", v, at+2)
	}
	b := w.Palette[at+2]
	if b.Frames != 2 || b.FPS != 4 || w.FrameOf(at+2, 1) != at+6 || w.Palette[at+4].Part[2] == 0 {
		t.Fatalf("the moved part: %+v", b)
	}
	if again, f, _ := w.PartOf(at + 6); f != at || len(again.More) != 1 || again.Name != "box" {
		t.Fatalf("PartOf a later frame: %v %+v", f, again)
	}
	if w.Palette[first].Name != "" || !w.Palette[first].IsPiece() {
		t.Fatal("the old entries are not hidden")
	}
}
