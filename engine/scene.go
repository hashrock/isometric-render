package engine

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
)

// Scene is everything a file holds: blocks, lights, characters and the view.
type Scene struct {
	World     *World
	Lights    []PointLight
	Env       Env
	Camera    Camera
	Defs      []SpriteDef
	Entities  []Entity
	Prefabs   []*Prefab
	Instances []Instance
	Weather   Weather
	Look      Look

	crowns []crown // leaves to grow when upgraded (samples in the old scale)
}

type sceneFile struct {
	Version   int          `json:"version"`
	Size      [3]int       `json:"size"`
	Palette   []BlockType  `json:"palette"`
	Voxels    string       `json:"voxels"` // run-length (count, value) pairs, base64
	Lights    []PointLight `json:"lights"`
	Env       Env          `json:"env"`
	Camera    Camera       `json:"camera"`
	Sprites   []SpriteDef  `json:"sprites"`
	Entities  []Entity     `json:"entities"`
	Prefabs   []*Prefab    `json:"prefabs,omitempty"`
	Instances []Instance   `json:"instances,omitempty"`
	Weather   Weather      `json:"weather,omitempty"`
	Look      *Look        `json:"look,omitempty"`
}

// NewScene makes an empty scene of the given size with a floor-less world.
func NewScene(w, d, h int) *Scene {
	return &Scene{World: NewWorld(w, d, h), Env: EnvPreset("day"), Prefabs: LibraryPieces(),
		Camera: Camera{Focus: Vec3{float64(w) / 2, float64(d) / 2, 0}, Zoom: 16}, Look: DefaultLook}
}

// DefaultLook is a new scene's look: a light tilt-shift, near and far a
// little soft, as a miniature.
var DefaultLook = Look{Tilt: 0.5}

// decodeRLE reads the voxels of a version 1 file: (count, value) byte
// pairs, base64.
func decodeRLE(s string, n int) ([]ID, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	out := make([]ID, 0, n)
	for i := 0; i+1 < len(b); i += 2 {
		for range int(b[i]) {
			out = append(out, ID(b[i+1]))
		}
	}
	if len(out) != n {
		return nil, fmt.Errorf("voxels: got %d cells, want %d", len(out), n)
	}
	return out, nil
}

// Marshal encodes the scene as JSON.
func (s *Scene) Marshal() ([]byte, error) {
	w := s.World
	f := sceneFile{Version: 2, Size: [3]int{w.W, w.D, w.H}, Palette: w.Palette, Voxels: encodeCells(w.Vox),
		Lights: s.Lights, Env: s.Env, Camera: s.Camera, Sprites: s.Defs, Entities: s.Entities,
		Prefabs: s.Prefabs, Instances: s.Instances, Weather: s.Weather}
	if s.Look.Name != "" || s.Look.Tilt > 0 {
		l := s.Look
		f.Look = &l
	}
	return json.MarshalIndent(f, "", "  ")
}

// Save writes the scene to path.
func (s *Scene) Save(path string) error {
	b, err := s.Marshal()
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// Load reads a scene file.
func Load(path string) (*Scene, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f sceneFile
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	n := f.Size[0] * f.Size[1] * f.Size[2]
	var vox []ID
	if f.Version >= 2 {
		vox, err = decodeCells(f.Voxels, n)
	} else {
		vox, err = decodeRLE(f.Voxels, n)
	}
	if err != nil {
		return nil, err
	}
	pal := f.Palette
	legacy := f.Version < 2
	if len(pal) == 0 {
		if legacy {
			pal = legacyPalette()
		} else {
			pal = DefaultPalette()
		}
	}
	if !legacy {
		PrepPalette(pal)
	}
	s := &Scene{World: &World{W: f.Size[0], D: f.Size[1], H: f.Size[2], Vox: vox, Palette: pal},
		Lights: f.Lights, Env: f.Env, Camera: f.Camera,
		Prefabs: f.Prefabs, Instances: f.Instances, Weather: f.Weather}
	s.Defs, s.Entities = keepCats(f.Sprites, f.Entities)
	if f.Look != nil {
		s.Look = *f.Look
		if s.Look.Name == "miniature" { // a look no more: its blur stays
			s.Look = Look{Tilt: s.Look.Amount}
		}
	}
	if legacy {
		s.Upgrade() // blocks were twice as large
	}
	return s, nil
}

// Sprites returns the scene's characters' defs by name: the voxel
// models among Defs.
func (s *Scene) Sprites() map[string]*SpriteDef {
	m := map[string]*SpriteDef{}
	for i := range s.Defs {
		if d := &s.Defs[i]; d.Voxel == "cat" {
			m[d.Name] = d
		}
	}
	return m
}

// AddCat adds the cat's def to the scene unless there is one, and returns
// its name.
func (s *Scene) AddCat() string {
	for _, d := range s.Defs {
		if d.Voxel == "cat" {
			return d.Name
		}
	}
	d := catDef()
	d.PPU = catPPU
	s.Defs = append(s.Defs, d)
	return d.Name
}

// Lighter prepares the scene's lighting at quality q.
// The lighter's world is the built one (instances stamped).
func (s *Scene) Lighter(q Quality) *Lighter {
	w, _ := s.Build()
	return NewLighter(w, s.Env, s.Lights, q)
}
