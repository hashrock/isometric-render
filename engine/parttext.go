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
//	frame 1              # an animated part: more frames, each its layers
//	layer 0
//	...
//
// Layers go from the bottom (0) up; in a layer the rows go from north
// (y = 0) to south, the characters from west (x = 0) to east. The front
// of a part is its south side, facing the viewer. '.' is empty.

// PartDef is a part parsed from text.
type PartDef struct {
	Name, Tags string
	Turn       bool
	Sub        []uint8   // the first frame
	More       [][]uint8 // further frames of an animated part
	FPS        float64
}

// frames returns every frame's sub-voxels.
func (d PartDef) frames() [][]uint8 { return append([][]uint8{d.Sub}, d.More...) }

// entries lays the part out as palette entries: frame after frame, each
// with its turned variants.
func (d PartDef) entries(pal []BlockType) []BlockType {
	frames := d.frames()
	stride := 1
	if d.Turn {
		stride = 4
	}
	color := "#999999"
	for _, v := range d.Sub {
		if v != 0 && int(v) < len(pal) {
			color = pal[v].Color
			break
		}
	}
	var out []BlockType
	for k, v := range frames {
		for r := range stride {
			name := d.Name + turns[r]
			if k > 0 {
				name += fmt.Sprintf("#%d", k)
			}
			b := BlockType{Name: name, Color: color, Part: append([]uint8(nil), v...), Tags: d.Tags}
			if len(frames) > 1 {
				b.Frames, b.FPS, b.Stride, b.Frame = len(frames), d.FPS, stride, k
			}
			out = append(out, b)
			v = TurnPart(v)
		}
	}
	return out
}

// ParsePart reads a part from text, with materials named in pal.
func ParsePart(pal []BlockType, text string) (PartDef, error) {
	d := PartDef{Sub: make([]uint8, Sub*Sub*Sub)}
	legend := map[rune]uint8{'.': 0, ' ': 0}
	layer, row := -1, 0
	res := 0 // characters per row: Sub, or 4 for parts drawn coarser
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
		case kv && key == "fps":
			fmt.Sscanf(strings.TrimSpace(val), "%g", &d.FPS)
		case strings.HasPrefix(line, "frame"):
			d.More = append(d.More, make([]uint8, Sub*Sub*Sub))
			layer = -1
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
					for i := 1; i < min(len(pal), 256); i++ {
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
			if res == 0 && (len(r) == Sub || len(r) == 4) {
				res = len(r)
			}
			if len(r) != res || row >= res || layer >= res {
				return d, fmt.Errorf("line %d: a layer is %d rows of %d characters (or 4 of 4, layers 0 to 3)", n+1, Sub, Sub)
			}
			k := Sub / res
			for x, c := range r {
				id, ok := legend[c]
				if !ok {
					return d, fmt.Errorf("line %d: %q is not in the legend", n+1, c)
				}
				cur := d.Sub
				if len(d.More) > 0 {
					cur = d.More[len(d.More)-1]
				}
				for i := range k * k * k {
					cur[SubIndex(x*k+i%k, row*k+i/k%k, layer*k+i/(k*k))] = id
				}
			}
			row++
		}
	}
	if d.Name == "" {
		return d, fmt.Errorf("the part has no name")
	}
	return d, nil
}

// AddPart adds a part (all its frames and turned variants) to the
// palette, or, when one of that name exists with the same layout, changes
// it in place: every placed copy follows.
func (w *World) AddPart(d PartDef) error {
	es := d.entries(w.Palette)
	for i := range es {
		es[i].build(len(w.Palette) + i)
		es[i].prepPart()
	}
	if id := w.Named(d.Name); id != 0 {
		old := &w.Palette[id]
		n := max(old.Frames, 1) * max(old.Stride, 1)
		if old.Frames <= 1 && w.Named(d.Name+turns[1]) == 0 {
			n = 1
		} else if old.Frames <= 1 {
			n = 4
		}
		if n != len(es) || int(id)+n > len(w.Palette) {
			return fmt.Errorf("part %s exists with %d entries (frames × turns), not %d: give the new one another name", d.Name, n, len(es))
		}
		for i, b := range es {
			w.Palette[int(id)+i] = b
		}
		return nil
	}
	if len(w.Palette)+len(es) > MaxPalette {
		return fmt.Errorf("the palette is full")
	}
	w.Palette = append(w.Palette, es...)
	return nil
}

// PartText writes part id of the palette as text, its legend made of the
// first letters of its materials, with every frame of an animated part.
func (w *World) PartText(id ID) string {
	b := w.Block(id)
	if b == nil || !b.IsPart() {
		return ""
	}
	base, _ := SplitTurn(b.Name)
	id = w.Named(base)
	b = &w.Palette[id]
	var frames [][]uint8
	for k := range max(b.Frames, 1) {
		frames = append(frames, w.Palette[w.FrameOf(id, k)].Part)
	}
	chars := map[uint8]rune{0: '.'}
	used := map[rune]bool{'.': true}
	var legend []string
	for _, f := range frames {
		for _, m := range f {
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
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "name: %s\n", base)
	if b.Tags != "" {
		fmt.Fprintf(&sb, "tags: %s\n", b.Tags)
	}
	if w.Named(base+turns[1]) != 0 {
		sb.WriteString("turn: yes\n")
	}
	if b.Frames > 1 {
		fmt.Fprintf(&sb, "fps: %g\n", b.FPS)
	}
	fmt.Fprintf(&sb, "legend: %s\n", strings.Join(legend, " "))
	for k, f := range frames {
		if k > 0 {
			fmt.Fprintf(&sb, "frame %d\n", k)
		}
		for z := range Sub {
			fmt.Fprintf(&sb, "layer %d\n", z)
			for y := range Sub {
				for x := range Sub {
					sb.WriteRune(chars[f[SubIndex(x, y, z)]])
				}
				sb.WriteByte('\n')
			}
		}
	}
	return sb.String()
}
