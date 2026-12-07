package main

import (
	"flag"
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/hashrock/isometric-render/editor"
)

// cmdUI renders the editor window headlessly (CPU) to a PNG.
func cmdUI(args []string) error {
	fs := flag.NewFlagSet("ui", flag.ExitOnError)
	out := fs.String("o", "out/ui.png", "output png")
	w := fs.Int("w", 1440, "window width (DIPs)")
	h := fs.Int("h", 900, "window height (DIPs)")
	scale := fs.Float64("scale", 1, "device pixels per DIP")
	pos := parse(fs, args)
	s, path, err := load(pos)
	if err != nil {
		return err
	}
	ed := editor.New(s, path)
	ed.Sync = true
	img := ui.Render(ed.View, *w, *h, float32(*scale))
	fmt.Println("wrote", *out)
	return writePNG(*out, img)
}
