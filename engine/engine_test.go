package engine

import (
	"bytes"
	"image"
	"image/gif"
	"math"
	"path/filepath"
	"slices"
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
	if !slices.Equal(l.World.Vox, s.World.Vox) || len(l.Entities) != len(s.Entities) || len(l.Lights) != len(s.Lights) {
		t.Fatal("scene changed on a round trip")
	}
	sp, errs := l.Sprites()
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	for _, name := range []string{"cat", "hero", "slime", "flame"} {
		if sp[name] == nil || len(sp[name].Frames) == 0 {
			t.Fatalf("sprite %s did not load", name)
		}
	}
	if n := len(sp["hero"].Frames); n != 12 {
		t.Fatalf("hero has %d frames, want 12", n)
	}
	if n := len(sp["cat"].Frames); n != 8*catFrames {
		t.Fatalf("cat has %d frames, want %d", n, 8*catFrames)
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
		if !ok || f != (FaceRef{X: 4, Y: 4, Z: 1, F: FacePZ}) {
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
	// a lamp lights its surroundings at night
	s.Env = EnvPreset("night")
	L = s.Lighter(QualityHigh)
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

func TestPartSlab(t *testing.T) {
	w := NewWorld(6, 6, 4)
	w.Fill(0, 0, 0, 5, 5, 0, BStone)
	slab := w.NewPart("slab", 0)
	pb := w.Palette[slab].Part
	for i := range pb {
		if _, _, sz := SubCoords(i); sz < Sub/2 {
			pb[i] = uint8(BPlanks)
		}
	}
	w.UpdatePart(slab)
	w.Set(2, 2, 1, slab)
	// a ray straight down lands on the slab's top, half way up the cell
	h := w.Trace(V(2.5, 2.5, 3.9), V(0, 0, -1), 10, noSkip)
	if !h.Hit || h.Cell != [3]int{2, 2, 1} || h.ID != BPlanks || h.Face != FacePZ || math.Abs(h.T-2.4) > 1e-6 {
		t.Fatalf("slab hit %+v", h)
	}
	// the stone under the slab still shows its top to the side, and the slab faces are lit
	L := NewLighter(w, EnvPreset("day"), nil, QualityDraft)
	lm := L.Bake()
	fi := lm.FaceIndex(w, h.Ref())
	if fi < 0 || lm.Faces[fi] != h.Ref() {
		t.Fatalf("face index %d for %+v", fi, h.Ref())
	}
	if c := lm.SampleFace(fi, 0.5, 0.5); c.MaxComp() < 0.5 {
		t.Fatalf("slab top is dark: %v", c)
	}
	// the stone top under the slab is not a face (covered by the part? no: parts are not opaque)
	if lm.Index[w.idx(2, 2, 0)*6+FacePZ] < 0 {
		t.Fatal("the floor under a part lost its top face")
	}
	fr := Render(w, lm, EnvPreset("day"), Camera{Focus: V(3, 3, 1), Zoom: 30}, RenderOpts{W: 200, H: 150, SSAA: 1})
	v := fr.View
	x, y, _ := v.Project(V(2.5, 2.5, 1.5))
	got, ok := fr.Pick(int(x), int(y))
	if !ok || got.S == 0 || w.Material(got) != BPlanks {
		t.Fatalf("render pick %+v %v", got, ok)
	}
}

func TestLibrary(t *testing.T) {
	pal := DefaultPalette()
	seen := map[string]bool{}
	for _, b := range pal {
		if seen[b.Name] {
			t.Errorf("two palette entries named %q", b.Name)
		}
		seen[b.Name] = true
	}
	if len(pal) > MaxPalette {
		t.Fatalf("palette of %d entries", len(pal))
	}
	for _, name := range SampleNames {
		s := Sample(name)
		w, owner := s.Build()
		n := 0
		for _, o := range owner {
			if o >= 0 {
				n++
			}
		}
		if len(s.Instances) > 0 && n == 0 {
			t.Errorf("%s: instances placed nothing", name)
		}
		if w.Count() < 100 {
			t.Errorf("%s: only %d blocks", name, w.Count())
		}
	}
}

func TestTurns(t *testing.T) {
	for r := range 4 {
		for y := range 3 {
			for x := range 5 {
				tx, ty := TurnXY(x, y, 5, 3, r)
				if ux, uy := UnturnXY(tx, ty, 5, 3, r); ux != x || uy != y {
					t.Fatalf("turn %d: %d,%d -> %d,%d -> %d,%d", r, x, y, tx, ty, ux, uy)
				}
			}
		}
	}
	// a part turned four times is itself
	p := DefaultPalette()
	var chair []uint8
	for _, b := range p {
		if b.Name == "chair" {
			chair = b.Part
		}
	}
	v := chair
	for range 4 {
		v = TurnPart(v)
	}
	if string(v) != string(chair) {
		t.Fatal("four quarter turns changed the chair")
	}
}

func TestPartText(t *testing.T) {
	w := NewWorld(2, 2, 2)
	src := `name: lantern
tags: town
turn: yes
legend: m=metal b=bulb k=black
layer 0
.mm.
.mm.
....
....
layer 2
.bb.
.bb.
....
....
layer 3
kkkk
kkkk
kkkk
kkkk
`
	d, err := ParsePart(w.Palette, src)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.AddPart(d); err != nil {
		t.Fatal(err)
	}
	id := w.Named("lantern")
	if id == 0 || w.Named("lantern@e") == 0 {
		t.Fatal("the part or its turns are missing")
	}
	if got := w.Palette[id].Part[SubIndex(1, 0, 2)]; ID(got) != w.Named("bulb") {
		t.Fatalf("sub-voxel 1,0,2 is %d", got)
	}
	// written back and read again, it is the same part
	d2, err := ParsePart(w.Palette, w.PartText(id))
	if err != nil {
		t.Fatal(err)
	}
	if string(d2.Sub) != string(d.Sub) || !d2.Turn || d2.Tags != "town" {
		t.Fatalf("round trip changed the part:\n%s", w.PartText(id))
	}
	// adding it again changes it in place, so placed copies follow
	n := len(w.Palette)
	d.Sub[0] = uint8(BStone)
	w.AddPart(d)
	if len(w.Palette) != n || ID(w.Palette[id].Part[0]) != BStone {
		t.Fatal("re-adding the part did not update it in place")
	}
}

func TestUVAtInvertsPoint(t *testing.T) {
	for _, fr := range []FaceRef{{X: 2, Y: 3, Z: 1, F: FacePX}, {X: 2, Y: 3, Z: 1, F: FaceNY, S: 23}, {X: 0, Y: 1, Z: 2, F: FacePZ, S: 64}, {X: 1, Y: 1, Z: 1, F: FaceNZ}} {
		for _, uv := range [][2]float64{{0.2, 0.7}, {0.9, 0.1}} {
			u, v := fr.UVAt(fr.Point(uv[0], uv[1]))
			if math.Abs(u-uv[0]) > 1e-9 || math.Abs(v-uv[1]) > 1e-9 {
				t.Fatalf("%+v: %v -> %v,%v", fr, uv, u, v)
			}
		}
	}
}

// TestTwoBounces: a white wall beside a red floor picks up red from the
// floor's real light on the second bounce, and the progress reaches 1.
func TestTwoBounces(t *testing.T) {
	w := NewWorld(10, 10, 6)
	w.Fill(0, 0, 0, 9, 9, 0, w.Named("red"))
	w.Fill(5, 0, 1, 5, 9, 4, BWhite)
	q := QualityDraft
	q.Bounces = 2
	L := NewLighter(w, EnvPreset("day"), nil, q)
	lm := L.Bake()
	if L.Progress() != 1 {
		t.Fatalf("progress %v", L.Progress())
	}
	c := lm.SampleFace(lm.FaceIndex(w, FaceRef{X: 5, Y: 5, Z: 1, F: FaceNX}), 0.5, 0.9)
	if !(c.X > c.Y*1.05) {
		t.Fatalf("the wall's foot is not reddened by the floor: %v", c)
	}
}

// TestAnimatedPartText: an animated part goes to text and back with its
// frames, and FrameAt walks them in time.
func TestAnimatedPartText(t *testing.T) {
	w := NewWorld(2, 2, 2)
	// a piece of the library's sign: its frames lie 4 turns × 8 pieces apart
	id := w.Named("neon-blink.0")
	b := w.Palette[id]
	if b.Frames != 2 || b.Stride != 32 {
		t.Fatalf("neon-blink.0: frames %d stride %d", b.Frames, b.Stride)
	}
	if w.Palette[w.FrameOf(w.Named("neon-blink.0@w"), 1)].Name != "neon-blink.0@w#1" {
		t.Fatalf("frame 1 of neon-blink.0@w is %s", w.Palette[w.FrameOf(w.Named("neon-blink.0@w"), 1)].Name)
	}
	txt := w.PartText(id)
	d, err := ParsePart(w.Palette, txt)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.More) != 1 || d.FPS != 2 || !d.Turn {
		t.Fatalf("parsed %d more frames at %g fps, turn %v:\n%s", len(d.More), d.FPS, d.Turn, txt)
	}
	d.Name = "blink2"
	if err := w.AddPart(d); err != nil {
		t.Fatal(err)
	}
	n := w.Named("blink2")
	if string(w.Palette[w.FrameOf(n, 1)].Part) != string(w.Palette[w.FrameOf(id, 1)].Part) {
		t.Fatal("frame 1 differs after the round trip")
	}
	if w.FrameAt(n, 0.1) != 0 || w.FrameAt(n, 0.6) != 1 || w.FrameAt(n, 1.1) != 0 {
		t.Fatal("FrameAt does not alternate at 2 fps")
	}
	// re-adding the same name changes it in place
	if err := w.AddPart(d); err != nil {
		t.Fatal(err)
	}
}

// TestGIF: an animated scene exports to a GIF whose frames differ.
func TestGIF(t *testing.T) {
	s := NewScene(12, 12, 6)
	s.World.Fill(0, 0, 0, 11, 11, 1, BStone)
	s.Instances = append(s.Instances, Instance{Prefab: "campfire", At: [3]int{4, 4, 2}})
	s.Camera = Camera{Focus: V(6, 6, 2), Zoom: 10}
	L := s.Lighter(QualityDraft)
	lm := L.Bake()
	frames := AnimFrames(L, lm, Anim{Env: s.Env, Cam: s.Camera, Opts: RenderOpts{W: 120, H: 90, SSAA: 1, Weather: Weather{Kind: "rain"}}, Frames: 6, FPS: 12}, nil)
	var buf bytes.Buffer
	if err := WriteGIF(&buf, frames, 12); err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != 6 || g.Delay[0] != 8 {
		t.Fatalf("%d frames, delay %d", len(g.Image), g.Delay[0])
	}
	if bytes.Equal(g.Image[0].Pix, g.Image[2].Pix) {
		t.Fatal("frames 0 and 2 are the same")
	}
}

// TestCatFacesItsWay: the cat's frame turns with its heading and with the
// camera, and walks only when moving.
func TestCatFacesItsWay(t *testing.T) {
	sp, err := LoadSprite(catDef(), "")
	if err != nil {
		t.Fatal(err)
	}
	v := Camera{Zoom: 20}.Bind(100, 100)
	seen := map[*SpriteFrame]bool{}
	for h := 0.0; h < 360; h += 45 {
		e := Entity{Facing: h}
		seen[sp.FrameAt(&e, &v, 0)] = true
	}
	if len(seen) != 8 {
		t.Fatalf("%d standing frames for 8 headings", len(seen))
	}
	e := Entity{Facing: 0}
	v2 := Camera{Zoom: 20, Angle: 90}.Bind(100, 100)
	if sp.FrameAt(&e, &v, 0) == sp.FrameAt(&e, &v2, 0) {
		t.Fatal("turning the camera does not turn the cat")
	}
	e.Moving = true
	walk := map[*SpriteFrame]bool{}
	for i := range 2 * catWalk {
		walk[sp.FrameAt(&e, &v, (float64(i)+0.5)/sp.Def.FPS)] = true
	}
	if len(walk) != catWalk {
		t.Fatalf("%d walking frames, want %d", len(walk), catWalk)
	}
	// off the ground it jumps: rising, at the top, coming down
	jump := map[*SpriteFrame]bool{}
	for _, vz := range []float64{12, 0.5, -12} {
		e.Air = vz
		f := sp.FrameAt(&e, &v, 0)
		if walk[f] || jump[f] {
			t.Fatalf("rising at %.1f shows a walking or another jump frame", vz)
		}
		jump[f] = true
	}
}

// TestCatIsVoxels: the cat is drawn as blocks in the scene, posed at each
// moment, not as frames.
func TestCatIsVoxels(t *testing.T) {
	sp, err := LoadSprite(catDef(), "")
	if err != nil {
		t.Fatal(err)
	}
	e := Entity{Sprite: "cat", Pos: V(4, 4, 1), Moving: true}
	a, b := RigOf(&e, sp, nil, 0), RigOf(&e, sp, nil, 0.03)
	if a == nil || len(a.Boxes) < 10 {
		t.Fatal("the cat has no blocks")
	}
	if a.Boxes[4].C == b.Boxes[4].C {
		t.Fatal("a leg does not move between two close moments")
	}
	// drawn over a floor, it covers pixels, and looks different from
	// another side
	s := NewScene(8, 8, 4)
	s.World.Fill(0, 0, 0, 7, 7, 0, BStone)
	draw := func(angle float64) *image.RGBA {
		s.Camera = Camera{Focus: V(4, 4, 1.5), Zoom: 40, Angle: angle}
		L := s.Lighter(QualityDraft)
		fr := Render(s.World, L.Bake(), s.Env, s.Camera, RenderOpts{W: 160, H: 120})
		img := image.NewRGBA(fr.Img.Bounds())
		copy(img.Pix, fr.Img.Pix)
		Composite(img, fr, L, []Entity{e}, map[string]*Sprite{"cat": sp}, 0)
		return img
	}
	x, y := draw(0), draw(30)
	if bytes.Equal(x.Pix, y.Pix) {
		t.Fatal("turning the camera 30° does not change the cat")
	}
}
