package main

import "math"

// RectI represents an integer screen rectangle for alignment snapping calculations.
type RectI struct {
	X int
	Y int
	W int
	H int
}

func (r RectI) Right() int   { return r.X + r.W }
func (r RectI) Bottom() int  { return r.Y + r.H }
func (r RectI) CenterX() int { return r.X + r.W/2 }
func (r RectI) CenterY() int { return r.Y + r.H/2 }

// computeMagneticSnap aligns a moving window to sibling widget edges/gutters/centers
// and monitor work area margins within threshold, falling back to grid rounding per axis.
func computeMagneticSnap(moving RectI, others []RectI, workArea RectI, grid int, magnetic bool, threshold int) (int, int) {
	x, y, _, _ := computeMagneticSnapDetailed(moving, others, workArea, grid, magnetic, threshold)
	return x, y
}

// computeMagneticSnapDetailed works like computeMagneticSnap and also reports whether
// X and Y magnetically snapped to a sibling widget or monitor margin target.
func computeMagneticSnapDetailed(moving RectI, others []RectI, workArea RectI, grid int, magnetic bool, threshold int) (outX, outY int, magX, magY bool) {
	if threshold <= 0 {
		threshold = 18
	}
	const (
		gutter       = 12
		screenMargin = 16
	)

	outX, outY = moving.X, moving.Y

	if magnetic {
		bestDX := threshold + 1
		bestDY := threshold + 1

		considerX := func(targetX int) {
			d := targetX - moving.X
			absD := d
			if absD < 0 {
				absD = -absD
			}
			if absD <= threshold && absD < bestDX {
				bestDX = absD
				outX = targetX
				magX = true
			}
		}
		considerY := func(targetY int) {
			d := targetY - moving.Y
			absD := d
			if absD < 0 {
				absD = -absD
			}
			if absD <= threshold && absD < bestDY {
				bestDY = absD
				outY = targetY
				magY = true
			}
		}

		// Monitor work area edges and margins
		if workArea.W > 0 && workArea.H > 0 {
			considerX(workArea.X)
			considerX(workArea.X + screenMargin)
			considerX(workArea.Right() - moving.W)
			considerX(workArea.Right() - screenMargin - moving.W)
			considerX(workArea.CenterX() - moving.W/2)

			considerY(workArea.Y)
			considerY(workArea.Y + screenMargin)
			considerY(workArea.Bottom() - moving.H)
			considerY(workArea.Bottom() - screenMargin - moving.H)
			considerY(workArea.CenterY() - moving.H/2)
		}

		// Sibling widgets: flush edges, gutter spacing, and centered alignment
		for _, o := range others {
			considerX(o.X)
			considerX(o.Right() - moving.W)
			considerX(o.Right() + gutter)
			considerX(o.X - gutter - moving.W)
			considerX(o.Right())
			considerX(o.X - moving.W)
			considerX(o.CenterX() - moving.W/2)

			considerY(o.Y)
			considerY(o.Bottom() - moving.H)
			considerY(o.Bottom() + gutter)
			considerY(o.Y - gutter - moving.H)
			considerY(o.Bottom())
			considerY(o.Y - moving.H)
			considerY(o.CenterY() - moving.H/2)
		}
	}

	if grid > 0 {
		if !magX {
			outX = int(math.Round(float64(moving.X)/float64(grid))) * grid
		}
		if !magY {
			outY = int(math.Round(float64(moving.Y)/float64(grid))) * grid
		}
	}
	return outX, outY, magX, magY
}
