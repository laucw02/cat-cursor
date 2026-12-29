package cat

import (
	"image"
	"math"
)

// While the owner scrolls, a pose set walks in a circle round the pointer,
// clockwise down the page, and returns to its usual place afterwards.

const (
	circlePoints = 900. // points of scrolling per lap
	circleSlow   = .35  // laps per second
	circleFast   = 1.5
	circleEase   = 3.  // how quickly it slows once the scrolling stops
	circleBack   = .55 // seconds to get back to its place
)

type orbit struct {
	scroll
	speed    float64 // laps per second, clockwise on screen
	angle    float64 // of the cat from the pointer, radians clockwise from right
	radius   float64
	away     bool    // off its usual place
	homeward float64 // how far through the way back, 0 to 1
}

func (o *orbit) turning() bool { return o.speed != 0 }

func (o *orbit) stop() { o.speed, o.held, o.idle = 0, 0, 1 }

func (o *orbit) advance(dt, points float64) {
	if o.scroll.advance(dt, points, o.turning()) {
		way := math.Copysign(1, o.rate)
		want := way * clamp(math.Abs(o.rate)/circlePoints, circleSlow, circleFast)
		o.speed += (want - o.speed) * (1 - math.Exp(-dt*7))
		return
	}
	if o.speed *= math.Exp(-dt * circleEase); math.Abs(o.speed) < .08 {
		o.speed = 0
	}
}

// facing is the direction of travel, while there is enough of it to show.
func (o *orbit) facing() (float64, bool) {
	if !o.away || math.Abs(o.speed) < .15 {
		return 0, false
	}
	return o.angle + math.Copysign(math.Pi/2, o.speed), true
}

// place says where the frames of a pose set go: beside the pointer as usual,
// or on the circle, or on the way back from it. free is set while the circle
// may carry the cat past the edge of the screen: keeping it on screen there
// would drag it over the pointer.
func (f *Follower) place(dt float64, s *Sprite, m Sample, height int, gap float64) (origin image.Point, free bool) {
	o := &f.circle
	usual := s.origin(f.x, f.y, f.heading, m.Screen, height, gap)
	if !o.turning() && !o.away {
		return usual, false
	}
	k := spriteHeight * float64(height) / s.height
	halfW, halfH := float64(s.box.Dx())*k/2, float64(s.box.Dy())*k/2
	midX, midY := float64(s.box.Min.X+s.box.Max.X)*k/2, float64(s.box.Min.Y+s.box.Max.Y)*k/2
	px, py := float64(m.Pointer.X), float64(m.Pointer.Y)
	// The usual place as it is shown, which is on screen.
	hx, hy := float64(usual.X)+midX, float64(usual.Y)+midY
	if !m.Screen.Empty() {
		hx = math.Max(float64(m.Screen.Min.X)+halfW, math.Min(hx, float64(m.Screen.Max.X)-halfW))
		hy = math.Max(float64(m.Screen.Min.Y)+halfH, math.Min(hy, float64(m.Screen.Max.Y)-halfH))
	}
	home, far := math.Atan2(hy-py, hx-px), math.Hypot(hx-px, hy-py)
	if !o.away {
		o.away, o.angle, o.radius, o.homeward = true, home, far, 0
	}
	// Wide enough that no corner of the cat reaches the pointer.
	wide := math.Hypot(halfW, halfH) + gap
	angle, radius := o.angle, o.radius
	if o.turning() {
		if o.homeward > 0 {
			// Scrolled again on the way back: carry on from here.
			t := smooth(o.homeward)
			o.angle += math.Remainder(home-o.angle, tau) * t
			o.radius, o.homeward = mix(o.radius, far, t), 0
		}
		o.angle = math.Mod(o.angle+o.speed*tau*dt, tau)
		o.radius += (wide - o.radius) * (1 - math.Exp(-dt*7))
		angle, radius = o.angle, o.radius
	} else {
		o.homeward += dt / circleBack
		if o.homeward >= 1 {
			o.away, o.homeward = false, 0
			return usual, false
		}
		t := smooth(o.homeward)
		angle = o.angle + math.Remainder(home-o.angle, tau)*t
		// Not cutting across the pointer on the way.
		sn, cs := math.Sincos(angle)
		clear := math.Min(halfW/math.Max(math.Abs(cs), 1e-6), halfH/math.Max(math.Abs(sn), 1e-6))
		radius = math.Max(mix(o.radius, far, t), math.Min(clear, far+(1-t)*wide))
	}
	sn, cs := math.Sincos(angle)
	cx, cy := px+cs*radius, py+sn*radius
	return image.Pt(int(math.Round(cx-midX)), int(math.Round(cy-midY))), true
}
