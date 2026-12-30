package cat

import (
	"image"
	"math"
	"testing"
)

// turned is which way a step shows the card turned, and how far.
func turned(t *testing.T, m Motion) (axis, float64) {
	t.Helper()
	switch {
	case m.Flip != 0 && m.Spin != 0:
		t.Fatalf("mixed axes: %+v", m)
	case m.Flip != 0:
		return flipAxis, m.Flip
	case m.Spin != 0:
		return spinAxis, m.Spin
	}
	return noAxis, 0
}

type rig2 struct {
	t     *testing.T
	f     Follower
	s     Settings
	m     Sample
	axis  axis
	angle float64
	seen  []axis // each axis in the order it was taken up
}

// steps advances with a steady scroll, and checks that the card only ever
// goes forward, no faster than allowed, and changes axis or stops at the front.
func (r *rig2) steps(n int, scroll float64) (sc Scene) {
	r.t.Helper()
	for range n {
		r.m.Scroll = scroll
		sc = r.f.Advance(dt, r.m, r.s)
		a, angle := turned(r.t, sc.Pose.Move)
		switch {
		case a == r.axis && a != noAxis:
			if d := angle - r.angle; math.Mod(d+1, 1) > spinCatch*dt+1e-9 {
				r.t.Fatalf("turned %v in a step, from %v to %v", d, r.angle, angle)
			}
		case a != r.axis:
			if r.axis != noAxis && r.angle < 1-spinCatch*dt-1e-9 {
				r.t.Fatalf("left axis %d at %v", r.axis, r.angle)
			}
			if a != noAxis {
				if angle > spinCatch*dt+1e-9 {
					r.t.Fatalf("took up axis %d at %v", a, angle)
				}
				r.seen = append(r.seen, a)
			}
		}
		r.axis, r.angle = a, angle
	}
	return sc
}

func newRig(t *testing.T) *rig2 {
	r := &rig2{t: t, s: Defaults(), m: middle()}
	r.steps(90, 0)
	return r
}

func TestSpin(t *testing.T) {
	UseSprite(fakeSprite(t))
	defer UseSprite(nil)

	for scroll, want := range map[float64]axis{12: spinAxis, -12: flipAxis, 1.5: spinAxis, -1.5: flipAxis, 500: spinAxis} {
		r := newRig(t)
		home := r.steps(1, 0).Origin
		phases := map[float64]bool{}
		for range 120 {
			sc := r.steps(1, scroll)
			phases[sc.Pose.Phase] = true
			if sc.Origin != home {
				t.Fatalf("scroll %v: moved from %v to %v", scroll, home, sc.Origin)
			}
		}
		if r.axis == noAxis && len(r.seen) == 0 || r.seen[0] != want || len(r.seen) != 1 {
			t.Fatalf("scroll %v took axes %v", scroll, r.seen)
		}
		if len(phases) < 10 {
			t.Errorf("scroll %v: the bounce stopped", scroll)
		}
		// The cat still follows while it turns.
		r.m.Pointer = r.m.Pointer.Add(image.Pt(200, 100))
		if sc := r.steps(60, scroll); sc.Origin == home {
			t.Errorf("scroll %v: did not follow", scroll)
		}
		r.steps(300, 0)
		if r.axis != noAxis {
			t.Fatalf("scroll %v: did not finish", scroll)
		}
	}

	// However hard it is scrolled, no faster than the cap.
	fast := newRig(t)
	fast.steps(60, 1000)
	for range 60 {
		was := fast.angle
		fast.steps(1, 1000)
		if d := math.Mod(fast.angle-was+1, 1); d > spinFast*dt+1e-9 || d < spinFast*dt*.9 {
			t.Fatalf("%v turns in a step", d)
		}
	}

	// It finishes at the front whenever the scrolling stops.
	for n := 3; n < 100; n += 7 {
		r := newRig(t)
		r.steps(n, float64(n%5*9-18)+.5)
		r.steps(300, 0)
		if r.axis != noAxis {
			t.Fatalf("after %d steps: still turned %v", n, r.angle)
		}
	}

	// Reversing comes to the front, then takes the other axis.
	for _, n := range []int{5, 20, 33, 50} {
		r := newRig(t)
		r.steps(n, 15)
		r.steps(90, -15)
		if len(r.seen) != 2 || r.seen[0] != spinAxis || r.seen[1] != flipAxis {
			t.Fatalf("reversed after %d: axes %v", n, r.seen)
		}
		r.steps(300, 0)
		if r.axis != noAxis {
			t.Fatal("did not finish")
		}
	}

	// A short flick the other way still gets its turn.
	r := newRig(t)
	r.steps(30, 15)
	r.steps(8, -40)
	r.steps(400, 0)
	if len(r.seen) != 2 || r.axis != noAxis {
		t.Fatalf("flick: axes %v, now %d", r.seen, r.axis)
	}
}

func TestScrollLeavesTheDanceAlone(t *testing.T) {
	UseSprite(fakeSprite(t))
	defer UseSprite(nil)
	dance := func(scroll float64) (shown []Pose) {
		var f Follower
		s, m := Defaults(), middle()
		m.Option = true
		for range 60 {
			f.Advance(dt, m, s)
		}
		for range 3 {
			m.Buttons = Primary
			f.Advance(dt, m, s)
			m.Buttons = 0
			f.Advance(dt, m, s)
		}
		for range 120 {
			m.Scroll = scroll
			shown = append(shown, f.Advance(dt, m, s).Pose)
		}
		return shown
	}
	still, scrolled := dance(0), dance(20)
	for i, p := range still {
		if p.Action != Dance || scrolled[i] != p {
			t.Fatalf("step %d: %+v, scrolling %+v", i, p, scrolled[i])
		}
	}
}

func TestCard(t *testing.T) {
	s := fakeSprite(t)
	UseSprite(s)
	defer UseSprite(nil)
	var r Renderer
	for _, height := range []int{24, 56, 232} {
		pose := Pose{Coat: HappyCat}
		front := r.Render(pose, height)
		flat := append([]byte(nil), front.Image.Pix...)
		b := front.Image.Rect
		for i := range 73 {
			for _, m := range []Motion{{Flip: float64(i) / 72}, {Spin: float64(i) / 72}} {
				pose.Move = m
				img := r.Render(pose, height).Image
				ink := inkOf(img)
				if ink.Empty() || !ink.In(b.Inset(1)) {
					t.Fatalf("height %d %+v: ink %v on %v", height, m, ink, b)
				}
				// A whole turn is the flat picture again.
				if i == 72 {
					for n, v := range img.Pix {
						if d := int(v) - int(flat[n]); d < -2 || d > 2 {
							t.Fatalf("height %d %+v differs from the front", height, m)
						}
					}
				}
			}
		}
	}
	// From behind it is the same picture, mirrored or upside down.
	for _, c := range []struct {
		m    Motion
		x, y float64
	}{{Motion{Spin: .5}, -30, 20}, {Motion{Flip: .5}, 30, -20}} {
		x, y := newCard(c.m, [2]float64{}, 100).show(30, 20)
		if math.Hypot(x-c.x, y-c.y) > 1e-6 {
			t.Errorf("%+v shows (30, 20) at (%v, %v)", c.m, x, y)
		}
	}
}
