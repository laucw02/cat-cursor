package cat

import (
	"image"
	"math"
	"testing"
)

func TestCircle(t *testing.T) {
	UseSprite(fakeSprite(t))
	defer UseSprite(nil)
	screen := image.Rect(0, 0, 2000, 1400)
	// In the middle and against each edge.
	for _, at := range []image.Point{{1000, 700}, {4, 700}, {1996, 700}, {1000, 3}, {1000, 1397}, {4, 3}} {
		for _, way := range []float64{1, -1} {
			var f Follower
			var r Renderer
			settings := Defaults()
			m := Sample{Pointer: at, Screen: screen, Scale: 2}
			var last image.Point
			turned, angle, started := 0., 0., false
			step := func(n int) {
				sc := f.Advance(dt, m, settings)
				fr := r.Render(sc.Pose, sc.Height)
				p := sc.Position(fr, screen)
				ink := fr.Ink.Add(p)
				mid := ink.Min.Add(ink.Max).Div(2)
				if started {
					if d := mid.Sub(last); math.Hypot(float64(d.X), float64(d.Y)) > 45 {
						t.Fatalf("%v way %v: jumped %v at step %d", at, way, d, n)
					}
					a := math.Atan2(float64(mid.Y-m.Pointer.Y), float64(mid.X-m.Pointer.X))
					if m.Scroll != 0 {
						turned += math.Remainder(a-angle, tau)
					}
					angle = a
					if sc.Free && inkOf(fr.Image).Add(p).Overlaps(image.Rectangle{m.Pointer, m.Pointer.Add(image.Pt(1, 1))}) {
						t.Fatalf("%v way %v: covers the pointer at step %d", at, way, n)
					}
				}
				last, started = mid, true
				if sc.Pose.Move.Roll != 0 {
					t.Fatal("rolled")
				}
			}
			for n := range 30 {
				step(n)
			}
			home := last
			m.Scroll = 12 * way
			for n := range 200 {
				if n == 90 { // the circle goes with the pointer, and a click is harmless
					m.Buttons = Primary
				} else {
					m.Buttons = 0
				}
				step(n)
			}
			if turned*way < tau {
				t.Errorf("%v way %v: turned %.2f", at, way, turned)
			}
			m.Scroll = 0
			for n := range 200 {
				step(n)
			}
			if d := last.Sub(home); f.circle.away || math.Hypot(float64(d.X), float64(d.Y)) > 30 {
				t.Errorf("%v way %v: ended %v from its place", at, way, d)
			}
		}
	}
}
