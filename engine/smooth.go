package engine

// Half steps: where the world was built in the old scale, every step of
// ground or roof is two cells high. SmoothSteps halves them: a column of
// the given materials that a neighbor (of the same kind) rises above by
// two cells or more gets one more cell on top, so a step of a block
// becomes two steps of half a block.

// SmoothSteps raises, by one cell, the columns whose top cell is one of
// mats (with air above) next to such a column at least two cells higher.
// top gives the cell to put on a column whose top is v, and under what v
// becomes beneath it. It returns the columns raised, as x + y*W.
func (w *World) SmoothSteps(mats []ID, top func(v ID) (put, under ID)) []int {
	is := map[ID]bool{}
	for _, m := range mats {
		is[m] = true
	}
	// the height of each column's top cell of mats with air above, or -1
	h := make([]int, w.W*w.D)
	for y := range w.D {
		for x := range w.W {
			h[x+y*w.W] = -1
			for z := w.H - 1; z >= 0; z-- {
				if v := w.Get(x, y, z); v != 0 {
					if is[v] && !w.Solid(x, y, z+1) {
						h[x+y*w.W] = z + 1
					}
					break
				}
			}
		}
	}
	var raised []int
	for y := range w.D {
		for x := range w.W {
			c := h[x+y*w.W]
			if c < 0 || c >= w.H {
				continue
			}
			up := false
			for dy := -1; dy <= 1 && !up; dy++ {
				for dx := -1; dx <= 1; dx++ {
					nx, ny := x+dx, y+dy
					if (dx != 0 || dy != 0) && nx >= 0 && ny >= 0 && nx < w.W && ny < w.D && h[nx+ny*w.W] >= c+2 {
						up = true
						break
					}
				}
			}
			if !up {
				continue
			}
			put, under := top(w.Get(x, y, c-1))
			w.Set(x, y, c-1, under)
			w.Set(x, y, c, put)
			raised = append(raised, x+y*w.W)
		}
	}
	return raised
}
