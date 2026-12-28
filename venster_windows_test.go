package main

import "testing"

func TestEdgeHit(t *testing.T) {
	r := rect{100, 200, 500, 400}
	for _, x := range []struct {
		x, y int32
		want uintptr
	}{
		{300, 300, 1}, {100, 300, 10}, {499, 300, 11}, {300, 200, 12}, {300, 399, 15},
		{100, 200, 13}, {499, 200, 14}, {100, 399, 16}, {499, 399, 17}, {105, 300, 1},
	} {
		if got := edgeHit(x.x, x.y, r, 5); got != x.want {
			t.Errorf("(%d,%d): %d, verwacht %d", x.x, x.y, got, x.want)
		}
	}
}

func TestDefaultPlace(t *testing.T) {
	for _, work := range []rect{{0, 0, 3840, 2080}, {0, 0, 1366, 720}, {-1920, 40, 0, 1080}, {0, 0, 400, 250}} {
		for _, dpi := range []int32{96, 120, 192} {
			for _, pane := range []bool{true, false} {
				for _, size := range [][2]int32{{480, 300}, {500, 800}, {1180, 800}} {
					p := defaultPlace(work, dpi, size[0], size[1], pane)
					if p.X < work.Left || p.Y < work.Top || p.X+p.W > work.Right || p.Y+p.H > work.Bottom || p.W < 50 || p.H < 50 {
						t.Errorf("%v, %d dpi, %v, paneel %v: %+v valt buiten het scherm", work, dpi, size, pane, p)
					}
				}
			}
		}
	}
}
