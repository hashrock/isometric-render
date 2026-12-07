package engine

// Every block is drawn as Sub×Sub×Sub small voxels of one color each:
// the color of a voxel comes from its material's pattern at the nearest
// face of its block, so a pattern reads the same on a block face and on
// the voxels of a part, and a groove shows the color of what it cuts.
// Materials with relief lose some voxels of their outer shell: mortar
// and plank gaps sink, edges chip, grass and leaves get ragged.

// voxTexel returns which texture (top, side, bottom) and texel color the
// voxel at fine coordinates fx, fy, fz: the pattern of the nearest of its
// block's faces that show (open, a bit per face; all if none), the top
// first, then the sides. Textures are TexSize texels across, two blocks:
// a texel is picked by the voxel's place in the world, so patterns run on
// across neighboring blocks. Grass-like materials (topRel) take side rows
// from the top of their own block, so each block has its green lip.
func voxTexel(fx, fy, fz int, open uint8, topRel bool) (kind, tx, ty int) {
	const m = Sub - 1
	const t = TexSize - 1
	if open == 0 {
		open = 0x3f
	}
	lx, ly, lz := fx&m, fy&m, fz&m
	far := 2 * Sub
	d := func(f int, v int) int {
		if open>>f&1 == 1 {
			return v
		}
		return far
	}
	dt, db := d(4, m-lz), d(5, lz)
	dx := min(d(0, m-lx), d(1, lx))
	dy := min(d(2, m-ly), d(3, ly))
	row := t - fz&t
	if topRel {
		row = m - lz
	}
	switch {
	case dt <= dx && dt <= dy && dt <= db:
		return texTop, fx & t, fy & t
	case dx <= dy && dx <= db:
		return texSide, fy & t, row
	case dy <= db:
		return texSide, fx & t, row
	}
	return texBottom, fx & t, t - fy&t
}

// vhash is a hash of a voxel's fine coordinates in [0, 1)³.
func vhash(fx, fy, fz int) (float64, float64, float64) {
	return whash(float64(fx), float64(fy), float64(fz))
}

// VoxelColor returns the color (linear) of the voxel at fine coordinates
// fx, fy, fz made of b, in a block whose faces open show.
func (b *BlockType) VoxelColor(fx, fy, fz int, open uint8) Vec3 {
	k, tx, ty := voxTexel(fx, fy, fz, open, b.TopRel())
	_, h, _ := vhash(fx, fy, fz)
	return b.tex[k][ty*TexSize+tx].Mul(1 + 0.05*(h-0.5))
}

// Relief reports whether b loses voxels of its shell.
func (b *BlockType) Relief() bool { return b.relief }

// ReliefParams returns, for the shader, how often b's shell voxels chip at
// edges, its top voxels drop and any shell voxel drops, and its sunken
// texels per texture row.
func (b *BlockType) ReliefParams() (chip, bump, fluff, round float64, recess [3][TexSize]uint8) {
	return b.chip, b.bump, b.fluff, b.round, b.recess
}

// SolidAt reports whether the voxel at fine coordinates fx, fy, fz of a
// block made of b is there, open being the block's faces that show (bit
// per face): only a voxel on a showing face can go, so no hole opens onto
// the inside of a wall.
func (b *BlockType) SolidAt(fx, fy, fz int, open uint8) bool {
	if !b.relief {
		return true
	}
	const m = Sub - 1
	lx, ly, lz := fx&m, fy&m, fz&m
	on, shell := uint8(0), 0
	for a, c := range [3]int{lx, ly, lz} {
		if c == m {
			on |= 1 << (2 * a)
		} else if c == 0 {
			on |= 2 << (2 * a)
		}
	}
	for v := on & open; v != 0; v &= v - 1 {
		shell++
	}
	if on&open == 0 {
		return true
	}
	if b.round > 0 && !b.inRound(lx, ly, lz, open) {
		return false
	}
	k, tx, ty := voxTexel(fx, fy, fz, open, b.TopRel())
	if b.recess[k][ty]>>tx&1 == 1 {
		return false
	}
	h, _, _ := vhash(fx, fy, fz)
	return !(h < b.fluff || lz == m && h < b.bump || shell >= 2 && h < b.chip)
}

// reliefOn turns material relief on. It is off: every block is a whole
// cube, the smallest step being a cell; patterns stay as voxel colors.
const reliefOn = false

// setRelief derives the relief of b from its pattern and name.
func (b *BlockType) setRelief(seed int) {
	b.recess = [3][TexSize]uint8{}
	b.chip, b.bump, b.fluff, b.round = 0, 0, 0, 0
	b.relief = false
	if !reliefOn {
		return
	}
	for kind := range 3 {
		for y := range TexSize {
			for x := range TexSize {
				if b.sunk(seed, kind, x, y) {
					b.recess[kind][y] |= 1 << x
				}
			}
		}
	}
	switch b.Pattern {
	case "grass":
		b.bump, b.chip = 0.08, 0.06
	case "stone":
		b.chip = 0.3
	case "brick":
		b.chip = 0.12
	case "log":
		b.chip = 0.08
	case "leaves":
		b.round = 2
	}
	switch b.Name {
	case "dirt":
		b.chip = 0.2
	case "sand":
		b.bump, b.chip = 0.1, 0.1
	case "snow":
		b.bump = 0.14
	}
	b.relief = b.chip > 0 || b.bump > 0 || b.fluff > 0 || b.round > 0
	for _, r := range b.recess {
		for _, row := range r {
			b.relief = b.relief || row != 0
		}
	}
}

// sunk reports whether texel x, y of texture kind is a groove: mortar,
// the gaps between planks and tiles, bark, cracks.
func (b *BlockType) sunk(seed, kind, x, y int) bool {
	switch b.Pattern {
	case "brick":
		return y%2 == 1 || (x+(y/2%2)*2)%4 == 3
	case "planks":
		return y%4 == 3
	case "shingle":
		return y%2 == 1
	case "tile":
		return x%4 == 3 || y%4 == 3
	case "log":
		return kind == texSide && x%3 == 0
	case "stone":
		return hash(seed, x/2, y/2)%5 == 0 && (x+y)%2 == 0
	}
	return false
}

// a texture spans two blocks
const _ = uint(TexSize-2*Sub) + uint(2*Sub-TexSize)

// TopRel reports whether b's side rows count from its own top.
func (b *BlockType) TopRel() bool { return b.Pattern == "grass" }

// inRound reports whether voxel lx, ly, lz lies inside the block rounded
// off at its showing corners and edges: along each axis whose face near
// the voxel shows, the voxel's depth from that face counts, and a voxel
// nearer than the radius to two or three showing faces at once must lie
// within the radius of the rounded corner's center.
func (b *BlockType) inRound(lx, ly, lz int, open uint8) bool {
	r := b.round
	sum := 0.0
	for a, c := range [3]int{lx, ly, lz} {
		d := -1.0
		if open>>(2*a)&1 == 1 && c >= Sub/2 {
			d = float64(Sub-1-c) + 0.5 // from the + face
		} else if open>>(2*a+1)&1 == 1 && c < Sub/2 {
			d = float64(c) + 0.5 // from the - face
		}
		if d >= 0 && d < r {
			sum += (r - d) * (r - d)
		}
	}
	return sum <= r*r
}
