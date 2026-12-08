package editor

import (
	"fmt"
	"hash/fnv"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hashrock/isometric-render/engine"
)

// My library: parts kept on disk, one text file per part (the format of
// engine.ParsePart, frames included), to carry them from scene to scene.
// Materials are written by name, so a part loads in any scene whose
// palette has them.

// libPart is a part of the library: its file's text, as read.
type libPart struct {
	Name string // the part's name (its file's, until parsed)
	Text string
}

// defaultLibraryDir is where the library lives: $ISOFORGE_LIBRARY, else
// IsoForge/library in the user's config directory; "" in the web build.
func defaultLibraryDir() string {
	if d := os.Getenv("ISOFORGE_LIBRARY"); d != "" {
		return d
	}
	if runtime.GOOS == "js" {
		return ""
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "IsoForge", "library")
}

// loadLibrary reads the library's parts from LibraryDir, sorted by name.
func (e *Editor) loadLibrary() {
	e.library = nil
	if e.LibraryDir == "" {
		return
	}
	files, _ := filepath.Glob(filepath.Join(e.LibraryDir, "*.txt"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		name := strings.TrimSuffix(filepath.Base(f), ".txt")
		for _, l := range strings.Split(string(b), "\n") {
			if k, v, ok := strings.Cut(l, ":"); ok && strings.TrimSpace(k) == "name" {
				name = strings.TrimSpace(v)
				break
			}
		}
		e.library = append(e.library, libPart{Name: name, Text: string(b)})
	}
	slices.SortFunc(e.library, func(a, b libPart) int { return strings.Compare(a.Name, b.Name) })
	if e.paletteVer != nil {
		e.paletteVer.Set(e.paletteVer.Peek() + 1)
	}
}

// inLibrary reports whether a part of that name is in the library.
func (e *Editor) inLibrary(name string) bool {
	return slices.ContainsFunc(e.library, func(p libPart) bool { return p.Name == name })
}

// libFile is the file part name is kept in.
func (e *Editor) libFile(name string) string {
	f := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) || r < ' ' {
			return '_'
		}
		return r
	}, name)
	f = strings.TrimLeft(f, ".")
	if f == "" {
		f = "part"
	}
	return filepath.Join(e.LibraryDir, f+".txt")
}

// partDefText writes part d as text, its materials named in pal.
func partDefText(pal []engine.BlockType, d engine.PartDef) (string, error) {
	const tmp = "~library~"
	w := &engine.World{Palette: clonePalette(pal)}
	at := len(w.Palette)
	name := d.Name
	d.Name = tmp
	if err := w.AddPart(d); err != nil {
		return "", err
	}
	text := w.PartText(engine.ID(at))
	return strings.Replace(text, "name: "+tmp+"\n", "name: "+name+"\n", 1), nil
}

// stageDef is the part on the stage as it stands: every frame, the fps,
// the turn.
func (e *Editor) stageDef() (engine.PartDef, bool) {
	st := e.stage
	if st == nil || st.part == 0 || st.n > 1 {
		return engine.PartDef{}, false
	}
	e.keepFrame()
	d := st.def
	d.Sub, d.More = st.frames[0], st.frames[1:]
	d.FPS = 0
	if len(d.More) > 0 {
		d.FPS = e.frameFPS.Peek()
	}
	return d, true
}

// stagePartText is the part on the stage as text.
func (e *Editor) stagePartText() (string, string, error) {
	d, ok := e.stageDef()
	if !ok {
		return "", "", fmt.Errorf("no part on the stage")
	}
	text, err := partDefText(e.stage.main.World.Palette, d)
	return d.Name, text, err
}

// SaveToLibrary writes the part on the stage to the library, over one of
// the same name.
func (e *Editor) SaveToLibrary() error {
	if e.LibraryDir == "" {
		e.toast("No library here: export the part as a file instead")
		return fmt.Errorf("no library")
	}
	name, text, err := e.stagePartText()
	if err == nil {
		err = os.MkdirAll(e.LibraryDir, 0o755)
	}
	if err == nil {
		err = os.WriteFile(e.libFile(name), []byte(text), 0o644)
	}
	if err != nil {
		e.toast("Not saved to the library: " + err.Error())
		return err
	}
	e.loadLibrary()
	e.toast(fmt.Sprintf("Saved “%s” to My library — it is in the Parts tab of every scene", name))
	return nil
}

// exportPart asks where to write the part on the stage as text.
func (e *Editor) exportPart() {
	name, text, err := e.stagePartText()
	if err != nil {
		e.toast("Export failed: " + err.Error())
		return
	}
	p, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Title: "Export part", DefaultPath: name + ".txt",
		Filters: []mygo.FileFilter{{Name: "Part text", Extensions: []string{"txt"}}}})
	if err != nil || p == "" {
		return
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		e.toast("Export failed: " + err.Error())
		return
	}
	e.toast("Exported " + filepath.Base(p))
}

// addPartText adds a part written as text to the scene's palette (over
// one of the same name, as isocli part add does, when add) and puts it in
// the hotbar slot. It returns the part's entry.
func (e *Editor) addPartText(text, from string, over bool) (engine.ID, error) {
	if e.stage != nil {
		return 0, fmt.Errorf("finish the part or prefab on the stage first")
	}
	w := e.Scene.World
	d, err := engine.ParsePart(w.Palette, text)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", from, err)
	}
	if id := w.Named(d.Name); id != 0 && w.Palette[id].IsPart() && !over {
		e.choose(id)
		return id, nil
	}
	e.checkpoint()
	at := engine.ID(len(w.Palette))
	if id := w.Named(d.Name); id != 0 {
		at = id
	}
	if err := w.AddPart(d); err != nil {
		e.undo = e.undo[:len(e.undo)-1]
		return 0, fmt.Errorf("%s: %w", from, err)
	}
	e.paletteVer.Set(e.paletteVer.Peek() + 1)
	e.iconsChanged()
	e.changed()
	e.choose(at)
	return at, nil
}

// importPartFile adds the part in text file path to the scene.
func (e *Editor) importPartFile(path string) {
	b, err := os.ReadFile(path)
	if err == nil {
		var id engine.ID
		id, err = e.addPartText(string(b), filepath.Base(path), true)
		if err == nil {
			e.palTab.Set(1)
			n, _ := engine.SplitTurn(e.Scene.World.Palette[id].Name)
			e.toast(fmt.Sprintf("Imported part “%s” — it is in the hotbar", n))
			return
		}
	}
	e.toast("Import failed: " + err.Error())
}

// useLibraryPart puts library part p in the hotbar slot, adding it to the
// scene's palette first unless one of its name is there.
func (e *Editor) useLibraryPart(p libPart) (engine.ID, bool) {
	had := e.Scene.World.Named(p.Name) != 0
	id, err := e.addPartText(p.Text, p.Name, false)
	if err != nil {
		e.toast("Skipped: " + err.Error())
		return 0, false
	}
	if !had {
		e.toast(fmt.Sprintf("Added “%s” from My library to this scene", p.Name))
	}
	return id, true
}

// libPartIcon returns the icon of library part p, drawn with the scene's
// materials; nil while it is made, or if it does not parse.
func (e *Editor) libPartIcon(p libPart, el ui.Element) *ui.Bitmap {
	pal := e.Scene.World.Palette
	h := fnv.New64a()
	h.Write([]byte(p.Text))
	key := fmt.Sprintf("L%s:%x:%d", p.Name, h.Sum64(), len(pal))
	if b := e.iconDone(key); b != nil {
		return b
	}
	d, err := engine.ParsePart(pal, p.Text)
	if err != nil {
		return nil
	}
	w := &engine.World{Palette: clonePalette(pal)}
	at := engine.ID(len(w.Palette))
	d.Name = "~library~"
	if w.AddPart(d) != nil {
		return nil
	}
	pw := engine.PartWorld(w.Palette, at)
	return e.icon(key, el, func() image.Image { return engine.Thumbnail(pw, 88) })
}
