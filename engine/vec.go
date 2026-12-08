// Package engine is a CPU isometric voxel renderer: block worlds lit by a
// baked, soft lightmap (sky occlusion, soft sun shadows, point lights and a
// cheap bounce), drawn in 2:1 dimetric projection, with a voxel cat traced into the
// picture with depth.
package engine

import "math"

// Vec3 is a point or direction in world space: X east, Y south, Z up.
type Vec3 struct{ X, Y, Z float64 }

func V(x, y, z float64) Vec3 { return Vec3{x, y, z} }

func (a Vec3) Add(b Vec3) Vec3      { return Vec3{a.X + b.X, a.Y + b.Y, a.Z + b.Z} }
func (a Vec3) Sub(b Vec3) Vec3      { return Vec3{a.X - b.X, a.Y - b.Y, a.Z - b.Z} }
func (a Vec3) Mul(s float64) Vec3   { return Vec3{a.X * s, a.Y * s, a.Z * s} }
func (a Vec3) Hadamard(b Vec3) Vec3 { return Vec3{a.X * b.X, a.Y * b.Y, a.Z * b.Z} }
func (a Vec3) Dot(b Vec3) float64   { return a.X*b.X + a.Y*b.Y + a.Z*b.Z }
func (a Vec3) Len() float64         { return math.Sqrt(a.Dot(a)) }
func (a Vec3) Cross(b Vec3) Vec3 {
	return Vec3{a.Y*b.Z - a.Z*b.Y, a.Z*b.X - a.X*b.Z, a.X*b.Y - a.Y*b.X}
}
func (a Vec3) Norm() Vec3 {
	l := a.Len()
	if l == 0 {
		return a
	}
	return a.Mul(1 / l)
}
func (a Vec3) Lerp(b Vec3, t float64) Vec3 { return a.Add(b.Sub(a).Mul(t)) }
func (a Vec3) MaxComp() float64            { return max(a.X, a.Y, a.Z) }

// basis returns two unit vectors perpendicular to n and to each other.
func basis(n Vec3) (t, b Vec3) {
	if math.Abs(n.Z) < 0.9 {
		t = Vec3{0, 0, 1}.Cross(n).Norm()
	} else {
		t = Vec3{1, 0, 0}.Cross(n).Norm()
	}
	return t, n.Cross(t)
}

func clamp01(x float64) float64 { return min(max(x, 0), 1) }

func smoothstep(a, b, x float64) float64 {
	t := clamp01((x - a) / (b - a))
	return t * t * (3 - 2*t)
}

// hash is a small integer hash for procedural variation.
func hash(a, b, c int) uint32 {
	h := uint32(a)*0x8da6b343 ^ uint32(b)*0xd8163841 ^ uint32(c)*0xcb1ab31f
	h ^= h >> 13
	h *= 0x5bd1e995
	h ^= h >> 15
	return h
}

func hashf(a, b, c int) float64 { return float64(hash(a, b, c)&0xffff) / 65535 }

// srgbToLinear and linearToSRGB convert a channel in [0,1].
func srgbToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func linearToSRGB(c float64) float64 {
	if c <= 0.0031308 {
		return c * 12.92
	}
	return 1.055*math.Pow(c, 1/2.4) - 0.055
}

var srgbLUT = func() (t [256]float64) {
	for i := range t {
		t[i] = srgbToLinear(float64(i) / 255)
	}
	return
}()

// toSRGB8 maps linear [0,1] to an 8-bit sRGB value through a table.
var toSRGBTable = func() (t [4097]uint8) {
	for i := range t {
		t[i] = uint8(math.Round(linearToSRGB(float64(i)/4096) * 255))
	}
	return
}()

func toSRGB8(c float64) uint8 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 255
	}
	return toSRGBTable[int(c*4096+0.5)]
}

// Hex parses "#rrggbb" into a linear color.
func Hex(s string) Vec3 {
	if len(s) > 0 && s[0] == '#' {
		s = s[1:]
	}
	var v [3]float64
	for i := 0; i < 3 && 2*i+1 < len(s); i++ {
		v[i] = srgbLUT[hexByte(s[2*i])<<4|hexByte(s[2*i+1])]
	}
	return Vec3{v[0], v[1], v[2]}
}

func hexByte(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return 0
}

// ToHex formats a linear color as "#rrggbb".
func ToHex(c Vec3) string {
	const digits = "0123456789abcdef"
	b := []byte{'#', 0, 0, 0, 0, 0, 0}
	for i, x := range []float64{c.X, c.Y, c.Z} {
		v := toSRGB8(x)
		b[1+2*i], b[2+2*i] = digits[v>>4], digits[v&15]
	}
	return string(b)
}
