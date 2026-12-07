package engine

import "math"

// perlin is 3D gradient noise (Perlin's, with gradients from hash) at p,
// in about [-1, 1], varying over a unit of p; seed picks the pattern.
func perlin(p Vec3, seed int) float64 {
	x0, y0, z0 := math.Floor(p.X), math.Floor(p.Y), math.Floor(p.Z)
	fx, fy, fz := p.X-x0, p.Y-y0, p.Z-z0
	ix, iy, iz := int(x0), int(y0), int(z0)
	fade := func(t float64) float64 { return t * t * t * (t*(t*6-15) + 10) }
	u, v, w := fade(fx), fade(fy), fade(fz)
	grad := func(i, j, k int, dx, dy, dz float64) float64 {
		h := hash(i+seed*131, j, k)
		// 12 edge directions of a cube
		switch h % 12 {
		case 0:
			return dx + dy
		case 1:
			return -dx + dy
		case 2:
			return dx - dy
		case 3:
			return -dx - dy
		case 4:
			return dx + dz
		case 5:
			return -dx + dz
		case 6:
			return dx - dz
		case 7:
			return -dx - dz
		case 8:
			return dy + dz
		case 9:
			return -dy + dz
		case 10:
			return dy - dz
		}
		return -dy - dz
	}
	lerp := func(a, b, t float64) float64 { return a + (b-a)*t }
	var c [2][2][2]float64
	for k := range 2 {
		for j := range 2 {
			for i := range 2 {
				c[k][j][i] = grad(ix+i, iy+j, iz+k, fx-float64(i), fy-float64(j), fz-float64(k))
			}
		}
	}
	x00 := lerp(c[0][0][0], c[0][0][1], u)
	x10 := lerp(c[0][1][0], c[0][1][1], u)
	x01 := lerp(c[1][0][0], c[1][0][1], u)
	x11 := lerp(c[1][1][0], c[1][1][1], u)
	return lerp(lerp(x00, x10, v), lerp(x01, x11, v), w)
}

// fbm is a few octaves of perlin, each twice as fine and half as strong.
func fbm(p Vec3, seed, octaves int) float64 {
	sum, amp, norm := 0.0, 1.0, 0.0
	for o := range octaves {
		sum += amp * perlin(p, seed+o*7)
		norm += amp
		amp *= 0.5
		p = p.Mul(2.03)
	}
	return sum / norm
}
