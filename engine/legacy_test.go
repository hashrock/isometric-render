package engine

import (
	"encoding/base64"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestLoadVersion1: a file saved when blocks were twice as large loads
// as the sample it was written from, upgraded.
func TestLoadVersion1(t *testing.T) {
	l := townLegacy()
	w := l.World
	var rle []byte
	for i := 0; i < len(w.Vox); {
		j := i
		for j < len(w.Vox) && w.Vox[j] == w.Vox[i] && j-i < 255 {
			j++
		}
		rle = append(rle, byte(j-i), byte(w.Vox[i]))
		i = j
	}
	type prefab1 struct {
		Name     string     `json:"name"`
		Size     [3]int     `json:"size"`
		Vox      []uint8    `json:"vox"`
		Children []Instance `json:"children,omitempty"`
		Tags     string     `json:"tags,omitempty"`
	}
	var pfs []prefab1
	for _, p := range l.Prefabs {
		v := make([]uint8, len(p.Vox))
		for i, x := range p.Vox {
			v[i] = uint8(x)
		}
		pfs = append(pfs, prefab1{p.Name, p.Size, v, p.Children, p.Tags})
	}
	f := map[string]any{"version": 1, "size": [3]int{w.W, w.D, w.H}, "palette": w.Palette,
		"voxels": base64.StdEncoding.EncodeToString(rle), "lights": l.Lights, "env": l.Env, "camera": l.Camera,
		"sprites": l.Defs, "entities": l.Entities, "prefabs": pfs, "instances": l.Instances}
	b, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "old.json")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	// an old file has its leaves as blocks; this one, written from the
	// sample before it grows its crowns, has none
	want := townLegacy()
	for _, p := range want.Prefabs {
		p.crowns = nil
	}
	want.Upgrade()
	gw, _ := got.Build()
	ww, _ := want.Build()
	if gw.W != ww.W || gw.H != ww.H || !slices.Equal(gw.Vox, ww.Vox) {
		t.Fatalf("loaded %d×%d×%d, the sample is %d×%d×%d, or their blocks differ", gw.W, gw.D, gw.H, ww.W, ww.D, ww.H)
	}
	if got.Camera != want.Camera || len(got.Lights) != len(want.Lights) || got.Entities[0].Pos != want.Entities[0].Pos {
		t.Fatal("camera, lights or characters were not scaled like the sample")
	}
	// and it saves as version 2 and loads back the same
	q := filepath.Join(t.TempDir(), "new.json")
	if err := got.Save(q); err != nil {
		t.Fatal(err)
	}
	again, err := Load(q)
	if err != nil {
		t.Fatal(err)
	}
	aw, _ := again.Build()
	if !slices.Equal(aw.Vox, gw.Vox) {
		t.Fatal("a version 2 round trip changed the blocks")
	}
}

// TestUpgradeKeepsLook: the converted grass keeps its green lip on top
// and is dirt below, and part pieces fit back into the old part.
func TestUpgradeKeepsLook(t *testing.T) {
	s := newLegacyScene(2, 2, 2)
	s.World.Set(0, 0, 0, BGrass)
	s.World.Set(1, 0, 0, s.World.Named("chair"))
	s.Upgrade()
	w := s.World
	if w.Get(0, 0, 1) != BGrass || w.Get(0, 0, 0) != BDirt {
		t.Fatalf("grass became %s over %s", w.Palette[w.Get(0, 0, 1)].Name, w.Palette[w.Get(0, 0, 0)].Name)
	}
	n := 0
	for z := range 2 {
		for y := range 2 {
			for x := 2; x < 4; x++ {
				if b := w.Block(w.Get(x, y, z)); b != nil && b.IsPiece() {
					n++
				}
			}
		}
	}
	if n == 0 {
		t.Fatal("the chair left no pieces")
	}
}

// TestWeatherFalls: a drop seen at one place is lower on the screen a
// moment later.
func TestWeatherFalls(t *testing.T) {
	sc := NewScene(16, 16, 8)
	v := sc.Camera.Bind(400, 300)
	for _, kind := range []string{"rain", "snow"} {
		ws := Weather{Kind: kind, Amount: 1}.Setup(&v, sc.World)
		ws.Tops = nil
		ws.Ambient = V(1, 1, 1)
		dt := 0.01
		if kind == "snow" {
			dt = 0.1
		}
		// brightness down some screen columns at time tm
		col := func(tm float64) []float64 {
			var out []float64
			for y := 0.0; y < 300; y += 0.5 {
				s := 0.0
				for x := 150.0; x < 250; x += 1 {
					p, _ := v.Ray(x, y)
					s += ws.Apply(Vec3{}, math.Inf(-1), v.Cam.Zoom, tm, 1, p).X
				}
				out = append(out, s)
			}
			return out
		}
		a, b := col(0), col(dt)
		// the shift that best matches b to a is downward (positive)
		best, bi := math.Inf(1), 0
		for s := -40; s <= 40; s++ {
			d := 0.0
			for i := 40; i < len(a)-40; i++ {
				d += math.Abs(b[i] - a[i-s])
			}
			if d < best {
				best, bi = d, s
			}
		}
		if bi <= 0 {
			t.Fatalf("%s moves by %d steps, not down", kind, bi)
		}
	}
}

// TestWeatherCover: rain does not fall under a roof, and drops landing in
// the open splash.
func TestWeatherCover(t *testing.T) {
	s := NewScene(8, 8, 10)
	s.World.Fill(0, 0, 0, 7, 7, 0, BStone)
	s.World.Fill(0, 0, 8, 3, 7, 8, BPlanks) // a roof over the west half
	v := s.Camera.Bind(200, 150)
	ws := Weather{Kind: "rain"}.Setup(&v, s.World)
	if !ws.covered(V(1.5, 3.5, 4)) || ws.covered(V(6.5, 3.5, 4)) || ws.covered(V(1.5, 3.5, 9.5)) {
		t.Fatal("cover is wrong under and beside the roof")
	}
	// pixels that see the floor under the roof: the cover takes drops away
	// there (Tops nil: no cover)
	ws.Light(s.Env, nil)
	bare := ws
	bare.Tops = nil
	removed := 0
	for y := 1.0; y < 7; y += 0.13 {
		for x := 1.0; x < 3; x += 0.11 {
			sx, sy, hd := v.Project(V(x, y, 1))
			p, _ := v.Ray(sx, sy)
			for _, tm := range []float64{0, 0.3, 0.6, 0.9} {
				a := ws.Apply(V(0.3, 0.3, 0.3), hd, v.Cam.Zoom, tm, 1, p)
				b := bare.Apply(V(0.3, 0.3, 0.3), hd, v.Cam.Zoom, tm, 1, p)
				if a != b {
					removed++
				}
			}
		}
	}
	if removed == 0 {
		t.Fatal("no drops were taken away under the roof")
	}
	n := 0
	for i := range 400 {
		p := V(float64(i%20)*0.37, float64(i/20)*0.29, 1)
		if Splash(p, 0.3, 1) > 0.1 {
			n++
		}
	}
	if n == 0 {
		t.Fatal("no splashes")
	}
	// now and then a drop bounces up
	b := 0
	for i := range 4000 {
		p := V(float64(i%80)*0.071, float64(i/80)*0.083, 1)
		for _, tm := range []float64{0.1, 0.25, 0.4} {
			if Bounce(p, v.D, tm, 1) > 0.5 {
				b++
			}
		}
	}
	if b == 0 {
		t.Fatal("no drop bounced")
	}
}
