package main

import "testing"

func TestComputeMagneticSnap(t *testing.T) {
	workArea := RectI{X: 0, Y: 0, W: 1920, H: 1040}
	sibling := RectI{X: 100, Y: 100, W: 360, H: 169}

	// Snap to sibling's 12px horizontal gutter and top-edge alignment
	moving := RectI{X: 100 + 360 + 17, Y: 105, W: 360, H: 169}
	x, y := computeMagneticSnap(moving, []RectI{sibling}, workArea, 0, true, 12)
	if x != 100+360+12 || y != 100 {
		t.Fatalf("expected snap to (472, 100), got (%d, %d)", x, y)
	}

	// Snap to monitor work-area 16px margin
	nearMargin := RectI{X: 11, Y: 22, W: 200, H: 200}
	mx, my := computeMagneticSnap(nearMargin, nil, workArea, 0, true, 12)
	if mx != 16 || my != 16 {
		t.Fatalf("expected snap to 16px screen margin, got (%d, %d)", mx, my)
	}

	// When magnetic is disabled (or out of threshold), falls back to grid rounding
	far := RectI{X: 603, Y: 509, W: 200, H: 200}
	gx, gy := computeMagneticSnap(far, []RectI{sibling}, workArea, 16, true, 12)
	if gx != 608 || gy != 512 {
		t.Fatalf("expected 16px grid fallback (608, 512), got (%d, %d)", gx, gy)
	}

	ox, oy := computeMagneticSnap(moving, []RectI{sibling}, workArea, 0, false, 12)
	if ox != moving.X || oy != moving.Y {
		t.Fatalf("expected no snap when magnetic=false and grid=0, got (%d, %d)", ox, oy)
	}

	// Detailed reporting + 18px threshold + non-zero multi-monitor workArea
	secondMonitor := RectI{X: 1920, Y: 0, W: 2560, H: 1400}
	sib2 := RectI{X: 2000, Y: 200, W: 360, H: 169}
	moving2 := RectI{X: 2000 + 14, Y: 200 + 169 + 12 + 16, W: 360, H: 169} // within 18px of left align & 12px gutter
	sx, sy, magX, magY := computeMagneticSnapDetailed(moving2, []RectI{sib2}, secondMonitor, 0, true, 18)
	if sx != 2000 || sy != 200+169+12 || !magX || !magY {
		t.Fatalf("expected snap to (2000, 381) with magX=true magY=true, got (%d, %d) mag=(%v, %v)", sx, sy, magX, magY)
	}
}

func TestClampRectToMonitors(t *testing.T) {
	primary := RectI{X: 0, Y: 0, W: 1920, H: 1040}
	secondary := RectI{X: -1920, Y: 0, W: 1920, H: 1040}

	// Already visible on primary -> untouched
	x, y, changed := clampRectToMonitors(RectI{X: 100, Y: 100, W: 360, H: 169}, []RectI{primary})
	if changed || x != 100 || y != 100 {
		t.Fatalf("expected visible widget untouched, got (%d,%d) changed=%v", x, y, changed)
	}

	// Stranded far to the right after monitor unplug -> clamped onto primary right margin
	ox, oy, changed2 := clampRectToMonitors(RectI{X: 2500, Y: 200, W: 360, H: 169}, []RectI{primary})
	if !changed2 || ox != 1920-360-12 || oy != 200 {
		t.Fatalf("expected clamp to (1548, 200), got (%d,%d) changed=%v", ox, oy, changed2)
	}

	// Multi-monitor negative coordinates: visible on secondary -> untouched
	nx, ny, changed3 := clampRectToMonitors(RectI{X: -1500, Y: 120, W: 360, H: 169}, []RectI{primary, secondary})
	if changed3 || nx != -1500 || ny != 120 {
		t.Fatalf("expected secondary monitor widget untouched, got (%d,%d) changed=%v", nx, ny, changed3)
	}

	// Stranded far left of secondary -> clamped onto secondary left margin
	lx, ly, changed4 := clampRectToMonitors(RectI{X: -2600, Y: 120, W: 360, H: 169}, []RectI{primary, secondary})
	if !changed4 || lx != -1920+12 || ly != 120 {
		t.Fatalf("expected clamp to (-1908, 120), got (%d,%d) changed=%v", lx, ly, changed4)
	}
}
