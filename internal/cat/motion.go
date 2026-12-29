package cat

import "math"

// Motion moves the whole companion, whatever draws it: flat frames today, or a
// 3-D model later. The zero value stands still. Distances are fractions of the
// companion height, turns are in whole revolutions.
type Motion struct {
	Roll        float64 // about the middle of the body, clockwise on screen
	Curl        float64 // how far it has drawn in to roll, 0 to 1
	Tilt        float64 // radians about the feet, clockwise
	Turn        float64 // about the upright axis, the head going left first
	Face        float64 // looking sideways, -1 left to 1 right
	Shift, Lift float64 // right and up
	Squash      float64 // above zero is taller and thinner
	Effect      uint8
	Beat        float64 // progress of the effect, 0 to 1
}

const (
	noEffect uint8 = iota
	musicNotes
	confetti
)

// The dance of three clicks: sway and hop on the spot, spin once half way
// through and send up the notes of the drawn cats. u runs from 0 to 1.
func swayDance(u float64) Motion {
	ease := smooth(u*6) * (1 - smooth(u*6-5))
	beat := math.Sin(u * tau * 4)
	return Motion{Tilt: .24 * beat * ease, Turn: smooth((u - .34) / .34), Lift: .115 * math.Abs(beat) * ease,
		Effect: musicNotes, Beat: u}
}

// The dance of four clicks: slide from side to side, facing the way it goes,
// stretch and squash twice a beat and throw confetti.
func discoDance(u float64) Motion {
	ease := smooth(u*8) * (1 - smooth(u*8-7))
	slide := u * tau * 3
	pump := math.Sin(u * tau * 12)
	return Motion{
		Shift: .22 * math.Sin(slide) * ease, Tilt: -.10 * math.Sin(slide) * ease,
		Face:   clamp(math.Cos(slide)*2, -1, 1) * ease,
		Squash: .16 * pump * ease, Lift: .06 * math.Max(0, pump) * ease,
		Effect: confetti, Beat: u,
	}
}

// blendMotion goes from a to b as t runs from 0 to 1, so that one move can cut
// into another without a jump.
func blendMotion(a, b Motion, t float64) Motion {
	if t >= 1 {
		return b
	}
	t = smooth(t)
	turn := func(x, y float64) float64 { return x + math.Remainder(y-x, 1)*t }
	return Motion{
		Roll: turn(a.Roll, b.Roll), Curl: mix(a.Curl, b.Curl, t), Tilt: mix(a.Tilt, b.Tilt, t),
		Turn: turn(a.Turn, b.Turn), Face: mix(a.Face, b.Face, t), Shift: mix(a.Shift, b.Shift, t), Lift: mix(a.Lift, b.Lift, t),
		Squash: mix(a.Squash, b.Squash, t), Effect: b.Effect, Beat: b.Beat,
	}
}

// roller turns scrolling into a roll. It spins with the speed of the scroll
// and, when that stops, carries on until the companion is upright again.
type roller struct {
	angle, speed, curl float64 // turns, turns per second
	scroll
}

// scroll smooths the scrolling that comes in steps.
type scroll struct {
	rate, held, idle float64 // points per second, points so far, seconds since the last scroll
}

// advance takes the points of this step and reports whether the scrolling is
// enough to move something that is, or is not, moving already.
func (s *scroll) advance(dt, points float64, moving bool) bool {
	s.idle += dt
	if points != 0 {
		if s.idle > rollHold && !moving {
			s.held, s.rate = 0, 0
		}
		s.idle = 0
		s.held += points
	}
	s.rate += (points/dt - s.rate) * (1 - math.Exp(-dt*9))
	return s.idle <= rollHold && (moving || math.Abs(s.held) >= rollStart)
}

const (
	rollStart  = 4.   // points of scrolling before it moves, so a resting finger does not
	rollHold   = .18  // seconds a mouse wheel notch or a gap in a swipe is bridged
	rollPoints = 700. // points of scrolling per turn
	rollSlow   = .7   // turns per second
	rollFast   = 3.
)

func (r *roller) rolling() bool { return r.speed != 0 }

// advance takes the points scrolled in this step, down the page positive.
func (r *roller) advance(dt, points float64) {
	if r.scroll.advance(dt, points, r.rolling()) {
		way := math.Copysign(1, r.rate)
		want := way * clamp(math.Abs(r.rate)/rollPoints, rollSlow, rollFast)
		r.speed += (want - r.speed) * (1 - math.Exp(-dt*12))
		r.angle = math.Mod(r.angle+r.speed*dt, 1)
		r.curl = math.Min(1, r.curl+dt*6)
		return
	}
	if !r.rolling() {
		return
	}
	// Settle: finish the turn, or drop back if it has only just begun one.
	way := math.Copysign(1, r.speed)
	left := math.Mod(1-way*r.angle, 1) // still to go, forwards
	if left < 0 {
		left++
	}
	if left > .85 {
		left, way = left-1, -way
	}
	d := math.Abs(left)
	step := clamp(d*5, rollSlow, math.Max(rollSlow, math.Abs(r.speed))) * dt
	if d <= step {
		*r = roller{}
		return
	}
	r.angle = math.Mod(r.angle+way*step, 1)
	r.speed = math.Copysign(step/dt, r.speed)
	r.curl = math.Min(r.curl, d*4)
}

func (r *roller) motion() Motion { return Motion{Roll: r.angle, Curl: r.curl} }
