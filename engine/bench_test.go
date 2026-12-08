package engine

import "testing"

// BenchmarkWeather renders the town at 1200×800 on the CPU, clear, in rain
// and in snow.
func BenchmarkWeather(b *testing.B) {
	sc := TownScene()
	L := sc.Lighter(QualityDraft)
	lm := L.Bake()
	for _, kind := range []string{"", "rain", "snow"} {
		name := kind
		if name == "" {
			name = "clear"
		}
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				Render(L.W, lm, sc.Env, sc.Camera, RenderOpts{W: 1200, H: 800, SSAA: 1, Time: 1.3, Weather: Weather{Kind: kind}, Lights: L.Sources()})
			}
		})
	}
}
