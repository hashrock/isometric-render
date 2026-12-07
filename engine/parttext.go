package engine

import (
	"fmt"
	"strings"
)

// Parts as text: a part's sub-voxels drawn as layers of characters, the
// way an artist (or a model) can read and write them.
//
//	name: lantern
//	tags: town
//	turn: yes            # also make the @w @n @e variants
//	legend: m=metal b=bulb k=black
//	layer 0
//	.mm.
//	.mm.
//	....
//	....
//	layer 1
//	...
//
// Layers go from the bottom (0) up; in a layer the rows go from north
// (y = 0) to south, the characters from west (x = 0) to east. The front
// of a part is its south side, facing the viewer. '.' is empty.

// PartDef is a part parsed from text.
type PartDef struct {
	Name, Tags string
	Turn       bool
	Sub        []uint8
}

// ParsePart reads a part from text, with materials named in pal.
func ParsePart(pal []BlockType, text string) (PartDef, error) {
	d := PartDef{Sub: make([]uint8, Sub*Sub*Sub)}
	legend := map[rune]uint8{'.': 0, ' ': 0}
	layer, row := -1, 0
	for n, line := range strings.Split(text, "\n") {
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		key, val, kv := strings.Cut(line, ":")
		switch {
		case kv && key == "name":
			d.Name = strings.TrimSpace(val)
		case kv && key == "tags":
			d.Tags = strings.TrimSpace(val)
		case kv && key == "turn":
			v := strings.TrimSpace(val)
			d.Turn = v == "yes" || v == "true"
		case kv && key == "legend":
			for _, f := range strings.Fields(val) {
				c, m, ok := strings.Cut(f, "=")
				if !ok || len([]rune(c)) != 1 {
					return d, fmt.Errorf("line %d: legend entries look like m=metal", n+1)
				}
				id := uint8(0)
				if m != "air" {
					for i := 1; i < len(pal); i++ {
						if pal[i].Name == m && !pal[i].IsPart() {
							id = uint8(i)
						}
					}
					if id == 0 {
						return d, fmt.Errorf("line %d: no material %q", n+1, m)
					}
				}
				legend[[]rune(c)[0]] = id
			}
		case strings.HasPrefix(line, "layer"):
			var z int
			if _, err := fmt.Sscanf(line, "layer %d", &z); err != nil || z < 0 || z >= Sub {
				return d, fmt.Errorf("line %d: layers are 0 to %d", n+1, Sub-1)
			}
			layer, row = z, 0
		default:
			if layer < 0 {
				return d, fmt.Errorf("line %d: a row before any layer", n+1)
			}
			r := []rune(line)
			if len(r) != Sub || row >= Sub {
				return d, fmt.Errorf("line %d: a layer is %d rows of %d characters", n+1, Sub, Sub)
			}
			for x, c := range r {
				id, ok := legend[c]
				if !ok {
					return d, fmt.Errorf("line %d: %q is not in the legend", n+1, c)
				}
				d.Sub[SubIndex(x, row, layer)] = id
			}
			row++
		}
	}
	if d.Name == "" {
		return d, fmt.Errorf("the part has no name")
	}
	return d, nil
}

// AddPart adds a part and its turned variants to the palette, or, when
// entries of that name exist, changes them: every placed copy follows.
func (w *World) AddPart(d PartDef) error {
	color := "#999999"
	for _, v := range d.Sub {
		if v != 0 {
			color = w.Palette[v].Color
			break
		}
	}
	v := d.Sub
	for r := range 4 {
		name := d.Name + turns[r]
		id := w.Named(name)
		if id == 0 {
			if len(w.Palette) >= MaxPalette {
				return fmt.Errorf("the palette is full")
			}
			w.Palette = append(w.Palette, BlockType{Name: name})
			id = uint8(len(w.Palette) - 1)
		}
		b := &w.Palette[id]
		b.Color, b.Tags, b.Part = color, d.Tags, append([]uint8(nil), v...)
		b.build(int(id))
		b.prepPart()
		if !d.Turn {
			break
		}
		v = TurnPart(v)
	}
	return nil
}

// PartText writes part id of the palette as text, its legend made of the
// first letters of its materials.
func (w *World) PartText(id uint8) string {
	b := w.Block(id)
	if b == nil || !b.IsPart() {
		return ""
	}
	base, _ := SplitTurn(b.Name)
	chars := map[uint8]rune{0: '.'}
	used := map[rune]bool{'.': true}
	var legend []string
	for _, m := range b.Part {
		if _, ok := chars[m]; ok {
			continue
		}
		name := w.Palette[m].Name
		c := rune(0)
		for _, r := range name + "abcdefghijklmnopqrstuvwxyz0123456789" {
			if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
				if !used[r] {
					c = r
					break
				}
			}
		}
		chars[m], used[c] = c, true
		legend = append(legend, fmt.Sprintf("%c=%s", c, name))
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "name: %s\n", base)
	if b.Tags != "" {
		fmt.Fprintf(&sb, "tags: %s\n", b.Tags)
	}
	if w.Named(base+turns[1]) != 0 {
		sb.WriteString("turn: yes\n")
	}
	fmt.Fprintf(&sb, "legend: %s\n", strings.Join(legend, " "))
	for z := range Sub {
		fmt.Fprintf(&sb, "layer %d\n", z)
		for y := range Sub {
			for x := range Sub {
				sb.WriteRune(chars[b.Part[SubIndex(x, y, z)]])
			}
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}
