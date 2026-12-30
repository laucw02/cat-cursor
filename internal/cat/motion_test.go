package cat

import (
	"math"
	"testing"
)

func TestRoller(t *testing.T) {
	spin := func(points float64, frames int) (turned float64, r roller) {
		for range frames {
			before := r.angle
			r.advance(dt, points)
			turned += math.Remainder(r.angle-before, 1)
		}
		return turned, r
	}
	down, _ := spin(5, 60)
	up, _ := spin(-5, 60)
	fast, _ := spin(30, 60)
	if down <= 0 || up >= 0 || fast < 2*down {
		t.Errorf("turned %.2f down, %.2f up and %.2f fast", down, up, fast)
	}
	if _, r := spin(.05, 20); r.rolling() {
		t.Error("a resting finger rolls it")
	}
	// One wheel notch and a swipe cut off anywhere both end upright, without a jump.
	for _, frames := range []int{1, 7, 23, 41, 60} {
		_, r := spin(12, frames)
		last := r.angle
		for n := 0; r.rolling() || n == 0; n++ {
			r.advance(dt, 0)
			if d := math.Abs(math.Remainder(r.angle-last, 1)); d > rollFast*dt+.01 {
				t.Fatalf("jumped %.3f turns after %d frames", d, frames)
			}
			last = r.angle
			if n > 200 {
				t.Fatal("never settled")
			}
		}
		if r.motion() != (Motion{}) {
			t.Errorf("came to rest at %+v", r.motion())
		}
	}
}

// Three clicks, then every other move, for drawn and framed companions.
func TestMoves(t *testing.T) {
	defer UseSprite(nil)
	framed := fakeSprite(t)
	for _, c := range []struct {
		coat   Coat
		sprite *Sprite
	}{{HappyCat, framed}, {HappyCat, nil}, {Black, nil}, {firstAnimal + 1, nil}} {
		UseSprite(c.sprite)
		settings := Defaults()
		settings.Coat = c.coat
		var f Follower
		var r Renderer
		m := middle()
		f.Advance(dt, m, settings)
		var last Motion
		step := func() Scene {
			sc := f.Advance(dt, m, settings)
			r.Render(sc.Pose, sc.Height)
			mv := sc.Pose.Move
			if d := math.Abs(mv.Shift-last.Shift) + math.Abs(mv.Tilt-last.Tilt) + math.Abs(mv.Lift-last.Lift); d > .17 {
				t.Fatalf("jumped from %+v to %+v", last, mv)
			}
			last = mv
			return sc
		}
		m.Option = true
		click := func(n int) {
			for range n {
				m.Buttons = Primary
				step()
				m.Buttons = 0
				for range 7 {
					step()
				}
			}
		}
		click(3)
		if a := step().Pose.Action; a != Dance {
			t.Fatalf("three clicks gave %d", a)
		}
		click(1)
		if sc := step(); sc.Pose.Action != Dance || f.elapsed < .2 {
			t.Fatalf("a fourth click restarted or ended the dance: %d after %v", sc.Pose.Action, f.elapsed)
		}
		click(2)
		for range 500 {
			step()
		}
		if last != (Motion{}) {
			t.Fatalf("still moving: %+v", last)
		}
		m.Scroll = 8
		for range 30 {
			step()
		}
		// A drawing rolls; a clip turns as a card.
		card := Smooth(c.coat)
		if sc := step(); sc.Pose.Action != Roll || (sc.Pose.Move.Roll == 0) != card || (sc.Pose.Move.Spin != 0) != card {
			t.Fatalf("scrolling gave %+v", sc.Pose)
		}
		m.Scroll = 0
		for range 240 {
			step()
		}
		if a := step().Pose.Action; a == Roll || last != (Motion{}) {
			t.Fatalf("did not settle: %+v", last)
		}
		settings.Still = true
		m.Scroll = 8
		click(3)
		if sc := step(); sc.Pose.Action != Idle || sc.Pose.Move != (Motion{}) {
			t.Fatalf("reduced motion moved: %+v", sc.Pose)
		}
	}
}
