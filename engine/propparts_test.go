package engine

import (
	"bytes"
	"testing"
)

func TestPropParts(t *testing.T) {
	pal := DefaultPalette()
	_, pieces := defaultConverted()
	w := &World{Palette: pal}
	if len(propParts) < 40 {
		t.Fatalf("only %d props", len(propParts))
	}
	prefab := map[string]bool{}
	for _, p := range pieces {
		prefab[p.Name] = true
	}
	// Every animated entry (all frames, all turns) comes before the props.
	lastAnim := 0
	for i, b := range pal {
		if b.Frames > 1 {
			lastAnim = i
		}
	}
	seen := map[string]bool{}
	tags := map[string]int{}
	for _, text := range propParts {
		d, err := ParsePart(pal, text)
		if err != nil {
			t.Fatal(err)
		}
		if seen[d.Name] || prefab[d.Name] {
			t.Errorf("%s: the name is taken", d.Name)
		}
		seen[d.Name] = true
		if len(d.More) != 0 || d.FPS != 0 {
			t.Errorf("%s: a prop has no frames", d.Name)
		}
		id := w.Named(d.Name)
		if id == 0 {
			t.Errorf("%s is not in the default palette", d.Name)
			continue
		}
		if int(id) <= lastAnim {
			t.Errorf("%s comes before the animated parts", d.Name)
		}
		b := pal[id]
		if b.Tags == "" || b.Tags != d.Tags || b.Frames > 1 || !bytes.Equal(b.Part, d.Sub) {
			t.Errorf("%s: tags %q (want %q), frames %d", d.Name, b.Tags, d.Tags, b.Frames)
		}
		tags[b.Tags]++
		if bytes.Count(b.Part, []byte{0}) == len(b.Part) {
			t.Errorf("%s is empty", d.Name)
		}
		for _, r := range []string{"@e", "@n", "@w"} {
			if has := w.Named(d.Name+r) != 0; has != d.Turn {
				t.Errorf("%s%s: turned variant present %v, turn %v", d.Name, r, has, d.Turn)
			}
		}
	}
	if len(tags) < 5 || len(tags) > 8 {
		t.Errorf("%d groups: %v", len(tags), tags)
	}
	for g, n := range tags {
		if n < 4 {
			t.Errorf("group %s has only %d parts", g, n)
		}
	}
}
