package engine

import "testing"

func TestVillageScene(t *testing.T) {
	s := Sample("village")
	if s == nil {
		t.Fatal("no village sample")
	}
	w, _ := s.Build()
	if w.Count() < 1000 {
		t.Fatalf("only %d blocks", w.Count())
	}
	props, anims := map[string]bool{}, map[string]bool{}
	for _, v := range w.Vox {
		b := &w.Palette[v]
		if v == 0 || len(b.Part) == 0 || b.IsPiece() {
			continue
		}
		name, _ := splitFrame(b.Name)
		name, _ = SplitTurn(name)
		if b.Tags == "animated" {
			anims[name] = true
		} else {
			props[name] = true
		}
	}
	if len(props) < 40 {
		t.Errorf("%d kinds of prop parts: %v", len(props), props)
	}
	if len(anims) < 10 {
		t.Errorf("%d kinds of animated parts: %v", len(anims), anims)
	}
	t.Logf("%d prop parts, %d animated parts", len(props), len(anims))
	cats := 0
	defs := s.Sprites()
	for _, e := range s.Entities {
		if d := defs[e.Sprite]; d != nil && d.Voxel == "cat" {
			cats++
		}
	}
	if cats != 1 {
		t.Errorf("%d cats", cats)
	}
	if len(s.Instances) < 20 {
		t.Errorf("%d prefab instances", len(s.Instances))
	}
}
