// IsoForge: an isometric voxel scene editor on MyGo.
//
//	go tool mygo dev            # run with live reload
//	go run . [scene.json]       # run, opening a scene
//	go run . room|town|city     # run, opening a sample
package main

import (
	"log"
	"os"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hashrock/isometric-render/editor"
	"github.com/hashrock/isometric-render/engine"
)

func main() {
	sc, path := engine.DemoScene(32), ""
	if len(os.Args) > 1 && engine.Sample(os.Args[1]) != nil {
		sc = engine.Sample(os.Args[1])
	} else if len(os.Args) > 1 {
		s, err := engine.Load(os.Args[1])
		if err != nil {
			log.Fatal(err)
		}
		sc, path = s, os.Args[1]
	}
	ed := editor.New(sc, path)
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:     ed.Title(),
			Width:     1440,
			Height:    900,
			MinWidth:  900,
			MinHeight: 600,
			StateKey:  "main",
			Content:   ui.View(ed.View),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
