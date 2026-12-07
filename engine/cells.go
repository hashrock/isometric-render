package engine

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

// Cells is a box of palette indices. In JSON it is run-length coded and
// base64: "v2:" then (count, low byte, high byte) runs; a plain base64
// string is the older form, a byte per cell.
type Cells []ID

func (c Cells) MarshalJSON() ([]byte, error) { return json.Marshal(encodeCells(c)) }

func (c *Cells) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	v, err := decodeCells(s, -1)
	*c = v
	return err
}

func encodeCells(v []ID) string {
	var out []byte
	for i := 0; i < len(v); {
		j := i
		for j < len(v) && v[j] == v[i] && j-i < 255 {
			j++
		}
		out = append(out, byte(j-i), byte(v[i]), byte(v[i]>>8))
		i = j
	}
	return "v2:" + base64.StdEncoding.EncodeToString(out)
}

// decodeCells reads either form; n, if not negative, is how many cells
// the run-length form must give (the older prefab form is not run-length).
func decodeCells(s string, n int) ([]ID, error) {
	if rest, ok := strings.CutPrefix(s, "v2:"); ok {
		b, err := base64.StdEncoding.DecodeString(rest)
		if err != nil {
			return nil, err
		}
		var out []ID
		for i := 0; i+2 < len(b); i += 3 {
			v := ID(b[i+1]) | ID(b[i+2])<<8
			for range int(b[i]) {
				out = append(out, v)
			}
		}
		if n >= 0 && len(out) != n {
			return nil, fmt.Errorf("cells: %d, want %d", len(out), n)
		}
		return out, nil
	}
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	out := make([]ID, len(b))
	for i, x := range b {
		out[i] = ID(x)
	}
	return out, nil
}
