package engine

import (
	"math"
	"path/filepath"
	"testing"
)

func TestRaycast(t *testing.T) {
	w := NewWorld(8, 8, 8)
	w.Set(5, 2, 2, BStone)
	hit, tt, cell, face := w.Raycast(V(0.5, 2.5, 2.5), V(1, 0, 0), 100, noSkip)
	if !hit || cell != [3]int{5, 2, 2} || face != FaceNX || math.Abs(tt-4.5) > 1e-6 {
		t.Fatalf("hit=%v t=%v cell=%v face=%d", hit, tt, cell, face)
	}
	if hit, _, _, _ := w.Raycast(V(0.5, 2.5, 2.5), V(1, 0, 0), 100, [3]int{5, 2, 2}); hit {
		t.Fatal("the skipped cell still hit")
	}
	if hit, _, _, _ := w.Raycast(V(0.5, 2.5, 2.5), V(0, 0, 1), 100, noSkip); hit {
		t.Fatal("hit in open sky")
	}
	// from above the grid, down
	if hit, _, cell, _ := w.Raycast(V(5.5, 2.5, 20), V(0, 0, -1), 100, noSkip); !hit || cell != [3]int{5, 2, 2} {
		t.Fatalf("down ray from above: %v %v", hit, cell)
	}
}

func TestSceneRoundTrip(t *testing.T) {
	s := DemoScene(24)
	p := filepath.Join(t.TempDir(), "s.json")
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	l, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(l.World.Vox) != string(s.World.Vox) || len(l.Entities) != len(s.Entities) || len(l.Lights) != len(s.Lights) {
		t.Fatal("scene changed on a round trip")
	}
	sp, errs := l.Sprites()
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	for _, name := range []string{"hero", "slime", "flame"} {
		if sp[name] == nil || len(sp[name].Frames) == 0 {
			t.Fatalf("sprite %s did not load", name)
		}
	}
	if n := len(sp["hero"].Frames); n != 12 {
		t.Fatalf("hero has %d frames, want 12", n)
	}
	if sp["flame"].Def.Layout != "gif" || len(sp["flame"].Frames) != 6 {
		t.Fatalf("flame gif: %s, %d frames", sp["flame"].Def.Layout, len(sp["flame"].Frames))
	}
}

// TestProjectPick checks that the pixel where a face projects picks it.
func TestProjectPick(t *testing.T) {
	s := NewScene(8, 8, 4)
	s.World.Fill(0, 0, 0, 7, 7, 0, BGrass)
	s.World.Set(4, 4, 1, BStone)
	for _, angle := range []float64{0, 90, 180, 270, 30} {
		s.Camera = Camera{Focus: V(4, 4, 1), Zoom: 20, Angle: angle}
		lm := s.Lighter(QualityDraft).Bake()
		fr := Render(s.World, lm, s.Env, s.Camera, RenderOpts{W: 400, H: 300, SSAA: 1})
		x, y, _ := fr.View.Project(V(4.5, 4.5, 2))
		f, ok := fr.Pick(int(x), int(y))
		if !ok || f != (FaceRef{4, 4, 1, FacePZ}) {
			t.Fatalf("angle %v: picked %+v %v", angle, f, ok)
		}
		p := fr.View.OnPlane(x, y, 2)
		if math.Abs(p.X-4.5) > 1e-6 || math.Abs(p.Y-4.5) > 1e-6 {
			t.Fatalf("angle %v: OnPlane gave %v", angle, p)
		}
	}
}

// TestLightIsSoft checks a few physical expectations of the bake.
func TestLightIsSoft(t *testing.T) {
	s := NewScene(12, 12, 6)
	s.World.Fill(0, 0, 0, 11, 11, 0, BWhite)
	s.World.Fill(6, 0, 1, 6, 11, 3, BWhite) // a wall
	s.Env = EnvPreset("day")
	L := s.Lighter(QualityHigh)
	open := L.At(V(2.5, 6.5, 1.01), V(0, 0, 1), false)
	corner := L.At(V(5.97, 6.5, 1.01), V(0, 0, 1), false)
	if corner.Y >= open.Y {
		t.Fatalf("a concave corner is not darker: %v vs %v", corner, open)
	}
	// a lamp lights its surroundings
	s.World.Set(2, 2, 1, BLamp)
	L2 := s.Lighter(QualityHigh)
	near := L2.At(V(3.5, 2.5, 1.01), V(0, 0, 1), false)
	before := L.At(V(3.5, 2.5, 1.01), V(0, 0, 1), false)
	if near.X <= before.X {
		t.Fatalf("the lamp adds no light: %v vs %v", near, before)
	}
}

// TestRayPickMatchesRaster checks that the grid walk picks the faces the
// rasterizer drew, over a whole image.
func TestRayPickMatchesRaster(t *testing.T) {
	s := DemoScene(20)
	for _, a := range []float64{0, 90, 37} {
		s.Camera.Angle = a
		lm := s.Lighter(QualityDraft).Bake()
		fr := Render(s.World, lm, s.Env, s.Camera, RenderOpts{W: 320, H: 200, SSAA: 1})
		bad, n := 0, 0
		for y := 0; y < fr.H; y += 3 {
			for x := 0; x < fr.W; x += 3 {
				want, ok1 := fr.Pick(x, y)
				got, ok2 := fr.View.Pick(s.World, float64(x)+0.5, float64(y)+0.5)
				n++
				if ok1 != ok2 || want != got {
					bad++
				}
			}
		}
		// edges of faces may round either way
		if float64(bad)/float64(n) > 0.02 {
			t.Fatalf("angle %v: %d of %d pixels pick another face", a, bad, n)
		}
	}
}
