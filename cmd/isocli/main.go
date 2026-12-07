// Command isocli drives the isometric engine from the shell: make scenes,
// edit blocks, lights and sprites, render PNGs and contact sheets, pick
// pixels and time the renderer.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/hashrock/isometric-render/engine"
)

const usage = `isocli — isometric voxel engine CLI

  new      -o scene.json [-preset demo|room|town|city|flat|empty] [-size 32]
  info     scene.json
  render   scene.json -o out.png [-w 1280 -h 800 -ssaa 2 -q draft|high|ultra -angle a -zoom z -env day|sunset|night|overcast -t sec -outline 0.4 -weather rain|snow]
           -o out.gif writes an animation: -frames 24 -fps 12
  sheet    scene.json -o out.png   four camera angles × (day, sunset, night) in one image
  set      scene.json x y z block       (block: name or index, a part turned as lantern@e; air removes)
  fill     scene.json x0 y0 z0 x1 y1 z1 block
  light    scene.json add x y z [#color intensity radius] | list | clear
  entity   scene.json add name sprite x y [z] | list | rm name
  env      scene.json preset|key=value...
  pick     scene.json px py [-w -h]   what face is under a pixel
  bench    scene.json
  assets   -o dir                    write the built-in sprites as files
  ui       scene.json -o out.png [-w 1280 -h 800]   screenshot of the editor, headless
  parts    [scene.json] -o out.png [-only name]    every part and prefab on one sheet
  part     show [scene.json] name                 a part as text (layers of characters)
  part     add scene.json part.txt                add or change a part from text; copies follow
  place    scene.json prefab x y z [s|e|n|w]      place a prefab, its front facing that way
  prefabs  [scene.json]                           list prefabs with their sizes
`

func main() {
	if len(os.Args) < 2 {
		fmt.Print(usage)
		os.Exit(2)
	}
	cmd, args := os.Args[1], os.Args[2:]
	var err error
	switch cmd {
	case "new":
		err = cmdNew(args)
	case "info":
		err = cmdInfo(args)
	case "render":
		err = cmdRender(args)
	case "sheet":
		err = cmdSheet(args)
	case "set":
		err = cmdSet(args)
	case "fill":
		err = cmdFill(args)
	case "light":
		err = cmdLight(args)
	case "entity":
		err = cmdEntity(args)
	case "env":
		err = cmdEnv(args)
	case "pick":
		err = cmdPick(args)
	case "bench":
		err = cmdBench(args)
	case "assets":
		err = cmdAssets(args)
	case "ui":
		err = cmdUI(args)
	case "parts":
		err = cmdParts(args)
	case "part":
		err = cmdPart(args)
	case "place":
		err = cmdPlace(args)
	case "prefabs":
		err = cmdPrefabs(args)
	default:
		fmt.Print(usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// parse splits positional args from flags wherever they appear.
func parse(fs *flag.FlagSet, args []string) []string {
	var pos []string
	for len(args) > 0 {
		fs.Parse(args)
		args = fs.Args()
		if len(args) > 0 {
			pos = append(pos, args[0])
			args = args[1:]
		}
	}
	return pos
}

func cmdNew(args []string) error {
	fs := flag.NewFlagSet("new", flag.ExitOnError)
	out := fs.String("o", "scene.json", "output")
	preset := fs.String("preset", "demo", "demo|room|town|city|flat|empty")
	size := fs.Int("size", 32, "world width and depth, in pairs of cells (the demo's island scale)")
	parse(fs, args)
	var s *engine.Scene
	switch *preset {
	case "demo":
		s = engine.DemoScene(*size)
	case "room", "town", "city":
		s = engine.Sample(*preset)
	case "flat":
		n := *size * engine.Scale
		s = engine.NewScene(n, n, 32)
		s.World.Fill(0, 0, 0, n-1, n-1, 0, engine.BDirt)
		s.World.Fill(0, 0, 1, n-1, n-1, 1, engine.BGrass)
		s.AddLibraryPrefabs()
		s.Camera.Focus.Z, s.Camera.Zoom = 2, 8
	default:
		n := *size * engine.Scale
		s = engine.NewScene(n, n, 32)
		s.AddLibraryPrefabs()
		s.Camera.Zoom = 8
	}
	if err := s.Save(*out); err != nil {
		return err
	}
	fmt.Printf("wrote %s (%d blocks)\n", *out, s.World.Count())
	return nil
}

func load(pos []string) (*engine.Scene, string, error) {
	if len(pos) < 1 {
		return nil, "", fmt.Errorf("missing scene file")
	}
	s, err := engine.Load(pos[0])
	return s, pos[0], err
}

func cmdInfo(args []string) error {
	s, _, err := load(args)
	if err != nil {
		return err
	}
	w := s.World
	fmt.Printf("size %d×%d×%d, %d blocks, %d lights, %d sprites, %d entities\n", w.W, w.D, w.H, w.Count(), len(s.Lights), len(s.Defs), len(s.Entities))
	counts := map[engine.ID]int{}
	for _, v := range w.Vox {
		counts[v]++
	}
	for i, b := range w.Palette {
		if i > 0 && counts[engine.ID(i)] > 0 {
			fmt.Printf("  %2d %-8s %d\n", i, b.Name, counts[engine.ID(i)])
		}
	}
	for _, e := range s.Entities {
		fmt.Printf("  entity %-10s %-6s at %.1f,%.1f,%.1f\n", e.Name, e.Sprite, e.Pos.X, e.Pos.Y, e.Pos.Z)
	}
	return nil
}

type renderFlags struct {
	w, h, ssaa         *int
	q, env, weather    *string
	angle, zoom, t, ol *float64
}

func addRenderFlags(fs *flag.FlagSet) renderFlags {
	return renderFlags{
		w: fs.Int("w", 1280, "width"), h: fs.Int("h", 800, "height"), ssaa: fs.Int("ssaa", 2, "supersampling"),
		q: fs.String("q", "high", "draft|high|ultra"), env: fs.String("env", "", "lighting preset"),
		angle: fs.Float64("angle", -1, "camera angle (deg)"), zoom: fs.Float64("zoom", 0, "zoom"),
		weather: fs.String("weather", "", "clear|rain|snow (default: the scene's)"),
		t:       fs.Float64("t", 0, "animation time"), ol: fs.Float64("outline", 0.35, "outline strength"),
	}
}

func quality(q string) engine.Quality { return engine.QualityNamed(q) }

// renderScene bakes and renders s, with sprites, reporting timings.
func renderScene(s *engine.Scene, rf renderFlags, verbose bool) (*image.RGBA, *engine.Frame, error) {
	if *rf.env != "" {
		s.Env = engine.EnvPreset(*rf.env)
	}
	if *rf.weather != "" {
		s.Weather.Kind = strings.TrimPrefix(*rf.weather, "clear")
	}
	if *rf.angle >= 0 {
		s.Camera.Angle = *rf.angle
	}
	if *rf.zoom > 0 {
		s.Camera.Zoom = *rf.zoom
	}
	t0 := time.Now()
	L := s.Lighter(quality(*rf.q))
	lm := L.Bake()
	t1 := time.Now()
	fr := engine.Render(L.W, lm, s.Env, s.Camera, engine.RenderOpts{W: *rf.w, H: *rf.h, SSAA: *rf.ssaa, Outline: *rf.ol, Time: *rf.t, Weather: s.Weather, Lights: L.Sources()})
	t2 := time.Now()
	sprites, errs := s.Sprites()
	for _, e := range errs {
		fmt.Fprintln(os.Stderr, "warning:", e)
	}
	img := image.NewRGBA(fr.Img.Bounds())
	copy(img.Pix, fr.Img.Pix)
	engine.Composite(img, fr, L, s.Entities, sprites, *rf.t)
	t3 := time.Now()
	if verbose {
		fmt.Printf("bake %v (%d faces, %d lights)  render %v  sprites %v\n", t1.Sub(t0).Round(time.Millisecond), len(lm.Faces), len(L.Lights), t2.Sub(t1).Round(time.Millisecond), t3.Sub(t2).Round(time.Millisecond))
	}
	return img, fr, nil
}

func writePNG(path string, img image.Image) error {
	if dir := filepath.Dir(path); dir != "" {
		os.MkdirAll(dir, 0o755)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

func cmdRender(args []string) error {
	fs := flag.NewFlagSet("render", flag.ExitOnError)
	out := fs.String("o", "out/render.png", "output png, or gif for an animation")
	frames := fs.Int("frames", 24, "gif: frames")
	fps := fs.Float64("fps", 12, "gif: frames per second")
	rf := addRenderFlags(fs)
	pos := parse(fs, args)
	s, _, err := load(pos)
	if err != nil {
		return err
	}
	if strings.HasSuffix(strings.ToLower(*out), ".gif") {
		return renderGIF(s, rf, *out, *frames, *fps)
	}
	img, _, err := renderScene(s, rf, true)
	if err != nil {
		return err
	}
	fmt.Println("wrote", *out)
	return writePNG(*out, img)
}

// renderGIF bakes s once and writes frames of its animation as a GIF.
func renderGIF(s *engine.Scene, rf renderFlags, out string, frames int, fps float64) error {
	if *rf.env != "" {
		s.Env = engine.EnvPreset(*rf.env)
	}
	if *rf.weather != "" {
		s.Weather.Kind = strings.TrimPrefix(*rf.weather, "clear")
	}
	if *rf.angle >= 0 {
		s.Camera.Angle = *rf.angle
	}
	if *rf.zoom > 0 {
		s.Camera.Zoom = *rf.zoom
	}
	t0 := time.Now()
	L := s.Lighter(quality(*rf.q))
	lm := L.Bake()
	t1 := time.Now()
	sprites, _ := s.Sprites()
	imgs := engine.AnimFrames(L, lm, engine.Anim{Env: s.Env, Cam: s.Camera, Entities: s.Entities, Sprites: sprites, Frames: frames, FPS: fps,
		Opts: engine.RenderOpts{W: *rf.w, H: *rf.h, SSAA: *rf.ssaa, Outline: *rf.ol, Time: *rf.t, Weather: s.Weather}}, nil)
	t2 := time.Now()
	if dir := filepath.Dir(out); dir != "" {
		os.MkdirAll(dir, 0o755)
	}
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	if err := engine.WriteGIF(f, imgs, fps); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	fmt.Printf("bake %v  %d frames %v  gif %v\nwrote %s\n", t1.Sub(t0).Round(time.Millisecond), frames, t2.Sub(t1).Round(time.Millisecond), time.Since(t2).Round(time.Millisecond), out)
	return nil
}

func cmdSheet(args []string) error {
	fs := flag.NewFlagSet("sheet", flag.ExitOnError)
	out := fs.String("o", "out/sheet.png", "output png")
	rf := addRenderFlags(fs)
	*rf.w, *rf.h = 480, 320
	pos := parse(fs, args)
	envs := []string{"day", "sunset", "night"}
	angles := []float64{0, 90, 180, 270}
	sheet := image.NewRGBA(image.Rect(0, 0, *rf.w*len(angles), *rf.h*len(envs)))
	for r, env := range envs {
		for c, a := range angles {
			s, _, err := load(pos)
			if err != nil {
				return err
			}
			*rf.env, *rf.angle = env, a
			img, _, err := renderScene(s, rf, false)
			if err != nil {
				return err
			}
			draw.Draw(sheet, img.Bounds().Add(image.Pt(c**rf.w, r**rf.h)), img, image.Point{}, draw.Src)
		}
	}
	fmt.Println("wrote", *out)
	return writePNG(*out, sheet)
}

func blockIndex(s *engine.Scene, name string) (engine.ID, error) {
	if n, err := strconv.Atoi(name); err == nil {
		return engine.ID(n), nil
	}
	for i, b := range s.World.Palette {
		if b.Name == name {
			return engine.ID(i), nil
		}
	}
	return 0, fmt.Errorf("unknown block %q", name)
}

func ints(ss []string) ([]int, error) {
	out := make([]int, len(ss))
	for i, s := range ss {
		v, err := strconv.Atoi(s)
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

func cmdSet(args []string) error {
	if len(args) != 5 {
		return fmt.Errorf("usage: set scene.json x y z block")
	}
	s, path, err := load(args)
	if err != nil {
		return err
	}
	c, err := ints(args[1:4])
	if err != nil {
		return err
	}
	b, err := blockIndex(s, args[4])
	if err != nil {
		return err
	}
	s.World.Set(c[0], c[1], c[2], b)
	return s.Save(path)
}

func cmdFill(args []string) error {
	if len(args) != 8 {
		return fmt.Errorf("usage: fill scene.json x0 y0 z0 x1 y1 z1 block")
	}
	s, path, err := load(args)
	if err != nil {
		return err
	}
	c, err := ints(args[1:7])
	if err != nil {
		return err
	}
	b, err := blockIndex(s, args[7])
	if err != nil {
		return err
	}
	s.World.Fill(c[0], c[1], c[2], c[3], c[4], c[5], b)
	return s.Save(path)
}

func floats(ss []string) ([]float64, error) {
	out := make([]float64, len(ss))
	for i, s := range ss {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

func cmdLight(args []string) error {
	s, path, err := load(args)
	if err != nil {
		return err
	}
	if len(args) < 2 {
		return fmt.Errorf("usage: light scene.json add|list|clear")
	}
	switch args[1] {
	case "list":
		for i, l := range s.Lights {
			fmt.Printf("%d at %.1f,%.1f,%.1f %s ×%.1f r%.0f\n", i, l.Pos.X, l.Pos.Y, l.Pos.Z, l.Color, l.Intensity, l.Radius)
		}
		return nil
	case "clear":
		s.Lights = nil
	case "add":
		if len(args) < 5 {
			return fmt.Errorf("usage: light scene.json add x y z [#color intensity radius]")
		}
		p, err := floats(args[2:5])
		if err != nil {
			return err
		}
		l := engine.PointLight{Pos: engine.V(p[0], p[1], p[2]), Color: "#ffd8a0", Intensity: 5, Radius: 9, Size: 0.3}
		if len(args) > 5 {
			l.Color = args[5]
		}
		if len(args) > 6 {
			l.Intensity, _ = strconv.ParseFloat(args[6], 64)
		}
		if len(args) > 7 {
			l.Radius, _ = strconv.ParseFloat(args[7], 64)
		}
		s.Lights = append(s.Lights, l)
	}
	return s.Save(path)
}

func cmdEntity(args []string) error {
	s, path, err := load(args)
	if err != nil {
		return err
	}
	if len(args) < 2 {
		return fmt.Errorf("usage: entity scene.json add|list|rm")
	}
	switch args[1] {
	case "list":
		for _, e := range s.Entities {
			fmt.Printf("%s (%s) at %.2f,%.2f,%.2f facing %.0f\n", e.Name, e.Sprite, e.Pos.X, e.Pos.Y, e.Pos.Z, e.Facing)
		}
		return nil
	case "rm":
		var keep []engine.Entity
		for _, e := range s.Entities {
			if e.Name != args[2] {
				keep = append(keep, e)
			}
		}
		s.Entities = keep
	case "add":
		if len(args) < 6 {
			return fmt.Errorf("usage: entity scene.json add name sprite x y [z]")
		}
		p, err := floats(args[4:])
		if err != nil {
			return err
		}
		z := float64(s.World.Height(int(p[0]), int(p[1])))
		if len(p) > 2 {
			z = p[2]
		}
		s.Entities = append(s.Entities, engine.Entity{Name: args[2], Sprite: args[3], Pos: engine.V(p[0], p[1], z), Facing: 90})
	}
	return s.Save(path)
}

func cmdEnv(args []string) error {
	s, path, err := load(args)
	if err != nil {
		return err
	}
	for _, a := range args[1:] {
		k, v, ok := strings.Cut(a, "=")
		if !ok {
			s.Env = engine.EnvPreset(a)
			continue
		}
		f, _ := strconv.ParseFloat(v, 64)
		switch k {
		case "sunAzimuth":
			s.Env.SunAzimuth = f
		case "sunElevation":
			s.Env.SunElevation = f
		case "sunIntensity":
			s.Env.SunIntensity = f
		case "skyIntensity":
			s.Env.SkyIntensity = f
		case "exposure":
			s.Env.Exposure = f
		case "bloom":
			s.Env.Bloom = f
		case "fog":
			s.Env.Fog = f
		case "bounce":
			s.Env.Bounce = f
		case "sunColor":
			s.Env.SunColor = v
		case "skyColor":
			s.Env.SkyColor = v
		default:
			return fmt.Errorf("unknown env key %q", k)
		}
	}
	return s.Save(path)
}

func cmdPick(args []string) error {
	fs := flag.NewFlagSet("pick", flag.ExitOnError)
	w := fs.Int("w", 1280, "")
	h := fs.Int("h", 800, "")
	pos := parse(fs, args)
	s, _, err := load(pos)
	if err != nil {
		return err
	}
	if len(pos) < 3 {
		return fmt.Errorf("usage: pick scene.json px py")
	}
	c, err := ints(pos[1:3])
	if err != nil {
		return err
	}
	L := s.Lighter(engine.QualityDraft)
	fr := engine.Render(L.W, L.Bake(), s.Env, s.Camera, engine.RenderOpts{W: *w, H: *h, SSAA: 1})
	f, ok := fr.Pick(c[0], c[1])
	if !ok {
		p := fr.View.OnPlane(float64(c[0]), float64(c[1]), 0)
		fmt.Printf("empty; ground plane z=0 at %.2f,%.2f\n", p.X, p.Y)
		return nil
	}
	fmt.Printf("block %d,%d,%d (%s) face %d\n", f.X, f.Y, f.Z, L.W.Palette[L.W.Get(int(f.X), int(f.Y), int(f.Z))].Name, f.F)
	return nil
}

func cmdBench(args []string) error {
	s, _, err := load(args)
	if err != nil {
		return err
	}
	for _, q := range []string{"draft", "high"} {
		t := time.Now()
		L := s.Lighter(quality(q))
		lm := L.Bake()
		fmt.Printf("bake %-5s %v  (%d faces)\n", q, time.Since(t).Round(time.Millisecond), len(lm.Faces))
		for _, ss := range []int{1, 2} {
			t = time.Now()
			fr := engine.Render(L.W, lm, s.Env, s.Camera, engine.RenderOpts{W: 1280, H: 800, SSAA: ss, Outline: 0.35})
			rt := time.Since(t)
			sprites, _ := s.Sprites()
			img := image.NewRGBA(fr.Img.Bounds())
			t = time.Now()
			copy(img.Pix, fr.Img.Pix)
			engine.Composite(img, fr, L, s.Entities, sprites, 0)
			fmt.Printf("  render 1280×800 ssaa%d %v  composite %v\n", ss, rt.Round(time.Millisecond), time.Since(t).Round(time.Microsecond))
		}
	}
	return nil
}

func cmdAssets(args []string) error {
	fs := flag.NewFlagSet("assets", flag.ExitOnError)
	out := fs.String("o", "assets", "directory")
	parse(fs, args)
	os.MkdirAll(*out, 0o755)
	for name, file := range engine.BuiltinNames {
		b, err := engine.BuiltinAsset(name)
		if err != nil {
			return err
		}
		p := filepath.Join(*out, file)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			return err
		}
		fmt.Println("wrote", p)
	}
	return nil
}
