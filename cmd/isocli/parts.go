package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hashrock/isometric-render/engine"
)

// cmdParts draws every part (base variants) and prefab of a scene, or of
// the library, on one labeled sheet: a quick look at the whole kit.
func cmdParts(args []string) error {
	fs := flag.NewFlagSet("parts", flag.ExitOnError)
	out := fs.String("o", "out/parts.png", "output PNG")
	px := fs.Int("px", 96, "cell size")
	only := fs.String("only", "", "draw only this part or prefab, large")
	pos := parse(fs, args)
	var sc *engine.Scene
	if len(pos) > 0 {
		var err error
		if sc, err = engine.Load(pos[0]); err != nil {
			return err
		}
	} else {
		sc = engine.NewScene(4, 4, 4)
		sc.AddLibraryPrefabs()
	}
	type item struct {
		name string
		bmp  *ui.Bitmap
	}
	size := *px
	if *only != "" {
		size = 384
	}
	var items []item
	for i, b := range sc.World.Palette {
		if base, r := engine.SplitTurn(b.Name); b.IsPart() && !b.IsPiece() && r == 0 && b.Frame == 0 && (*only == "" || *only == base) {
			items = append(items, item{b.Name, ui.NewBitmap(engine.Thumbnail(engine.PartWorld(sc.World.Palette, engine.ID(i)), size))})
		}
	}
	for _, p := range sc.Prefabs {
		if *only == "" || *only == p.Name {
			items = append(items, item{"▣ " + p.Name, ui.NewBitmap(engine.Thumbnail(sc.PrefabWorld(p.Name), size))})
		}
	}
	if len(items) == 0 {
		return fmt.Errorf("nothing named %q", *only)
	}
	cols := min(len(items), 10)
	rows := (len(items) + cols - 1) / cols
	cw, ch := size+8, size+26
	img := ui.Render(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#1b1e27")), s.Padding(4)).Children(func() {
			for r := range rows {
				ui.Row().Children(func() {
					for c := range cols {
						i := r*cols + c
						if i >= len(items) {
							break
						}
						it := items[i]
						ui.Column().Style(s.Width(float32(cw)), s.Height(float32(ch)), s.Align(s.Center)).Children(func() {
							ui.Image(it.bmp).Style(s.Width(float32(size)), s.Height(float32(size)))
							ui.Text(it.name).Style(s.FontSize(11), s.TextColor(s.Hex("#c8ccd8")))
						})
					}
				})
			}
		})
	}, cols*cw+8, rows*ch+8, 1)
	if err := writePNG(*out, img); err != nil {
		return err
	}
	fmt.Printf("wrote %s (%d items)\n", *out, len(items))
	return nil
}

// library returns the scene at pos[0], or the library on an empty scene.
func library(pos []string) (*engine.Scene, error) {
	if len(pos) > 0 && strings.HasSuffix(pos[0], ".json") {
		return engine.Load(pos[0])
	}
	sc := engine.NewScene(4, 4, 4)
	sc.AddLibraryPrefabs()
	return sc, nil
}

func cmdPart(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: part show [scene.json] name | part add scene.json part.txt")
	}
	switch args[0] {
	case "show":
		sc, err := library(args[1:])
		if err != nil {
			return err
		}
		name := args[len(args)-1]
		id := sc.World.Named(name)
		if id == 0 || !sc.World.Palette[id].IsPart() {
			return fmt.Errorf("no part %q", name)
		}
		fmt.Print(sc.World.PartText(id))
		return nil
	case "add":
		if len(args) != 3 {
			return fmt.Errorf("usage: part add scene.json part.txt")
		}
		sc, err := engine.Load(args[1])
		if err != nil {
			return err
		}
		text, err := os.ReadFile(args[2])
		if err != nil {
			return err
		}
		d, err := engine.ParsePart(sc.World.Palette, string(text))
		if err != nil {
			return err
		}
		if err := sc.World.AddPart(d); err != nil {
			return err
		}
		fmt.Printf("part %s in %s\n", d.Name, args[1])
		return sc.Save(args[1])
	}
	return fmt.Errorf("part: show or add")
}

func cmdPlace(args []string) error {
	if len(args) < 5 {
		return fmt.Errorf("usage: place scene.json prefab x y z [s|e|n|w]")
	}
	sc, err := engine.Load(args[0])
	if err != nil {
		return err
	}
	if sc.Prefab(args[1]) == nil {
		return fmt.Errorf("no prefab %q (isocli prefabs %s)", args[1], args[0])
	}
	c, err := ints(args[2:5])
	if err != nil {
		return err
	}
	rot := 0
	if len(args) > 5 {
		switch args[5] {
		case "s":
			rot = 0
		case "e":
			rot = 3
		case "n":
			rot = 2
		case "w":
			rot = 1
		default:
			return fmt.Errorf("facing is s, e, n or w")
		}
	}
	sc.Instances = append(sc.Instances, engine.Instance{Prefab: args[1], At: [3]int{c[0], c[1], c[2]}, Rot: rot})
	fmt.Printf("placed %s at %d,%d,%d\n", args[1], c[0], c[1], c[2])
	return sc.Save(args[0])
}

func cmdPrefabs(args []string) error {
	sc, err := library(args)
	if err != nil {
		return err
	}
	for _, p := range sc.Prefabs {
		var kids []string
		for _, c := range p.Children {
			kids = append(kids, c.Prefab)
		}
		fmt.Printf("%-16s %2d×%d×%-2d %s %s\n", p.Name, p.Size[0], p.Size[1], p.Size[2], p.Tags, strings.Join(kids, " "))
	}
	return nil
}
