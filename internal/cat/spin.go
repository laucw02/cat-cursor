package cat

import "math"

// While the owner scrolls, a clip turns in place like a card: scrolling up
// flips it head over heels, scrolling down spins it like a top. Both finish
// facing the viewer.

const (
	spinPoints = 900. // points of scrolling per turn
	spinSlow   = .5   // turns per second
	spinFast   = 2.
	spinCatch  = 3.  // turns per second, to get to the front before changing axis
	spinBrake  = 2.5 // turns per second, per second
	spinCreep  = .2  // the slowest it arrives at the front
)

type axis int

const (
	noAxis   axis = iota
	flipAxis      // horizontal, through the middle of the body
	spinAxis      // vertical
)

// spinner only ever turns forward, so angle runs from the front back to it.
type spinner struct {
	scroll
	axis, next axis    // next differs while hurrying to change over
	angle      float64 // turns from the front, 0 to 1
	speed      float64 // turns per second
	left       float64 // turns still to go once the scrolling has stopped
	settling   bool
}

func (s *spinner) turning() bool { return s.axis != noAxis }

// stop lets no more scrolling push it. It still comes round to the front.
func (s *spinner) stop() { s.held, s.rate, s.idle = 0, 0, 1 }

func (s *spinner) motion() (m Motion) {
	switch s.axis {
	case flipAxis:
		m.Flip = s.angle
	case spinAxis:
		m.Spin = s.angle
	}
	return m
}

// advance takes the points scrolled in this step, down the page positive.
func (s *spinner) advance(dt, points float64) {
	pushing := s.scroll.advance(dt, points, s.turning())
	if pushing {
		want := spinAxis
		if s.rate < 0 {
			want = flipAxis
		}
		if !s.turning() {
			s.axis = want
		}
		s.next = want
	}
	if !s.turning() {
		return
	}
	if s.next != s.axis {
		s.settling = false
		s.speed = spinCatch
		if s.angle += s.speed * dt; s.angle >= 1 {
			s.axis, s.speed = s.next, spinSlow
			s.angle = s.speed * dt
		}
		return
	}
	if pushing {
		s.settling = false
		want := clamp(math.Abs(s.rate)/spinPoints, spinSlow, spinFast)
		s.speed += (want - s.speed) * (1 - math.Exp(-dt*8))
		s.angle = math.Mod(s.angle+s.speed*dt, 1)
		return
	}
	if !s.settling {
		s.settling, s.left = true, 1-s.angle
		if s.left < s.speed*s.speed/(2*spinBrake) {
			s.left++ // too fast to stop here: once more round
		}
	}
	s.speed = math.Min(math.Max(s.speed, spinSlow), math.Max(spinCreep, math.Sqrt(2*spinBrake*s.left)))
	step := s.speed * dt
	if step >= s.left {
		*s = spinner{}
		return
	}
	s.left -= step
	s.angle = math.Mod(s.angle+step, 1)
}
