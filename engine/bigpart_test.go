package engine

import "testing"

// TestBigPartRoundTrip: the library's chair and campfire read as big parts
// and written back unchanged leave their pieces as they were.
func TestBigPartRoundTrip(t *testing.T) {
	s := NewScene(8, 8, 4)
	for _, name := range []string{"chair", "campfire", "flag"} {
		d, ok := s.BigPartOf(name)
		if !ok {
			t.Fatalf("%s is not a big part", name)
		}
		if d.Name != name || len(d.Frames[0]) != BigSub*BigSub*BigSub {
			t.Fatalf("%s read as %q, %d voxels", name, d.Name, len(d.Frames[0]))
		}
		before := clonePal(s.World.Palette)
		if moved, err := s.SetBigPart(name, d); err != nil || moved != nil {
			t.Fatalf("%s written back: moved %v, %v", name, moved, err)
		}
		for i := range before {
			if string(before[i].Part) != string(s.World.Palette[i].Part) || before[i].Name != s.World.Palette[i].Name {
				t.Fatalf("%s written back changed entry %d (%s)", name, i, before[i].Name)
			}
		}
	}
	if d, _ := s.BigPartOf("chair"); !d.Turn || len(d.Frames) != 1 {
		t.Fatalf("the chair: turn %v, %d frames", d.Turn, len(d.Frames))
	}
	if d, _ := s.BigPartOf("campfire"); d.Turn || len(d.Frames) != 3 || d.FPS <= 0 {
		t.Fatalf("the campfire: turn %v, %d frames at %g", d.Turn, len(d.Frames), d.FPS)
	}
	if s.IsBigPart("nothing") {
		t.Fatal("a missing prefab is a big part")
	}
}

// TestBigPartEdit: a voxel changed in the chair changes its piece and the
// piece's turned variants, so a turned instance shows it turned.
func TestBigPartEdit(t *testing.T) {
	s := NewScene(8, 8, 4)
	w := s.World
	d, _ := s.BigPartOf("chair")
	stone := w.Named("stone")
	d.Frames[0][BigIndex(7, 0, 7)] = uint8(stone) // octant 1 + 4 = 5, its corner 3,0,3
	if _, err := s.SetBigPart("chair", d); err != nil {
		t.Fatal(err)
	}
	p5 := w.Named("chair.5")
	if w.Palette[p5].Part[SubIndex(3, 0, 3)] != uint8(stone) {
		t.Fatal("the piece did not change")
	}
	if want := TurnPart(w.Palette[p5].Part); string(w.Palette[w.Named("chair.5@w")].Part) != string(want) {
		t.Fatal("the turned piece does not follow")
	}
	if p := s.Prefab("chair"); p.Vox[5] != p5 {
		t.Fatalf("the prefab's cell 5 holds %d, not %d", p.Vox[5], p5)
	}
	s.Instances = append(s.Instances, Instance{Prefab: "chair", At: [3]int{2, 2, 0}, Rot: 1})
	bw, _ := s.Build()
	// octant 5 (x 1, y 0, z 1) turned once lands at x 1, y 1
	if got := bw.Get(3, 3, 1); got != w.Named("chair.5@w") {
		t.Fatalf("the turned instance shows %d there", got)
	}
}

// TestBigPartNewAndFrames: a new animated big part makes its prefab and
// pieces; taking a frame away moves them, and placed copies follow.
func TestBigPartNewAndFrames(t *testing.T) {
	s := NewScene(8, 8, 4)
	w := s.World
	stone, planks := w.Named("stone"), w.Named("planks")
	f0 := make([]uint8, BigSub*BigSub*BigSub)
	for x := range BigSub {
		f0[BigIndex(x, 0, 0)] = uint8(stone)
	}
	f1 := append([]uint8(nil), f0...)
	f1[BigIndex(0, 7, 7)] = uint8(planks) // octant 2 + 4 = 6, empty in frame 0
	n := len(w.Palette)
	if _, err := s.SetBigPart("thing", BigPart{Name: "thing", Turn: true, Frames: [][]uint8{f0, f1}, FPS: 4}); err != nil {
		t.Fatal(err)
	}
	if len(w.Palette) != n+2*4*8 || !s.IsBigPart("thing") {
		t.Fatalf("%d entries added", len(w.Palette)-n)
	}
	p := s.Prefab("thing")
	if p.Vox[0] == 0 || p.Vox[1] == 0 || p.Vox[6] == 0 || p.Vox[2] != 0 || p.Vox[7] != 0 {
		t.Fatalf("the prefab holds %v", p.Vox)
	}
	p6 := p.Vox[6]
	if b := w.Palette[p6]; b.Frames != 2 || b.FPS != 4 || b.Stride != 32 || !b.IsPiece() {
		t.Fatalf("piece 6: %d frames, stride %d, tags %q", b.Frames, b.Stride, b.Tags)
	}
	if w.Palette[w.FrameOf(p6, 1)].Part[SubIndex(0, 3, 3)] != uint8(planks) {
		t.Fatal("frame 1 of piece 6 is not as drawn")
	}
	s.Instances = append(s.Instances, Instance{Prefab: "thing", At: [3]int{0, 0, 0}})
	w.Set(5, 5, 0, p6) // a piece set in the world itself
	if bw, _ := s.Build(); !bw.Animated() {
		t.Fatal("the placed big part does not animate")
	}
	if _, err := s.SetBigPart("thing2", BigPart{Name: "thing", Frames: [][]uint8{f0}}); err == nil {
		t.Fatal("a second big part of the same pieces' names was made")
	}
	// one frame now: the pieces move
	moved, err := s.SetBigPart("thing", BigPart{Name: "thing", Turn: true, Frames: [][]uint8{f1}})
	if err != nil || moved == nil {
		t.Fatalf("moved %v, %v", moved, err)
	}
	np6 := s.Prefab("thing").Vox[6]
	if np6 == p6 || w.Palette[np6].Frames > 1 || w.Get(5, 5, 0) != np6 || w.Palette[p6].Name != "" {
		t.Fatalf("piece 6 is %d (was %d), the world holds %d", np6, p6, w.Get(5, 5, 0))
	}
	if d, ok := s.BigPartOf("thing"); !ok || len(d.Frames) != 1 || string(d.Frames[0]) != string(f1) {
		t.Fatal("the big part does not read back as written")
	}
}

func clonePal(p []BlockType) []BlockType {
	out := append([]BlockType(nil), p...)
	for i := range out {
		out[i].Part = append([]uint8(nil), out[i].Part...)
	}
	return out
}
