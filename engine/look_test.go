package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLookTilt: the tilt works alone and with a look, a new scene has
// one, and a scene saved with the old Mini look keeps its blur.
func TestLookTilt(t *testing.T) {
	if !(Look{Tilt: 0.5}).On() || (Look{Tilt: 0.5}).Graded() {
		t.Fatal("a tilt alone should be on, and not graded")
	}
	if p := (Look{Tilt: 1}).Params(); p.Tilt != TiltMax || p.TiltBand != TiltBand {
		t.Fatalf("tilt 1 gives %v, %v", p.Tilt, p.TiltBand)
	}
	if p := (Look{Name: "film", Amount: 1, Tilt: 0.5}).Params(); p.Tilt != TiltMax/2 || p.Grain == 0 {
		t.Fatalf("film with tilt gives %+v", p)
	}
	if NewScene(8, 8, 8).Look != DefaultLook {
		t.Fatal("a new scene has no default look")
	}
	sc := NewScene(8, 8, 8)
	sc.Look = Look{}
	b, _ := sc.Marshal()
	s := strings.Replace(string(b), `"version": 2,`, `"version": 2, "look": {"name": "miniature", "amount": 0.7},`, 1)
	p := filepath.Join(t.TempDir(), "old.json")
	os.WriteFile(p, []byte(s), 0o644)
	back, err := Load(p)
	if err != nil || back.Look != (Look{Tilt: 0.7}) {
		t.Fatalf("an old Mini look loads as %+v, %v", back.Look, err)
	}
}
