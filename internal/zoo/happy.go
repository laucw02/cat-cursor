package zoo

import "math"

// The happy cat is the grey and white kitten of the "happy happy happy" meme:
// it stands on its hind legs and bounces, flinging its arms wide and back in.

// A tap on the pointer while standing reaches this far ahead of the feet and
// this high above them, in rig units.
const joyToe, joyToeZ = 20., 30.

// JoyTouch is Touch for a cat that taps while standing.
func JoyTouch() (ahead, up float64) { return joyToe, joyToeZ * rise }

var joyWhite, joyGrey = rgb(0xfbf7f1), rgb(0x8d8784)

func happy() *Animal {
	stripes, pink := rgb(0x6c6665), rgb(0xf2a7a6)
	return &Animal{Name: "Happy cat", Cat: true, Fur: joyGrey, Build: Build{Joy: true, Len: .86, Fat: .90, LegW: .92, HeadR: 1.01, Above: 27},
		Eyes: Eyes{Ring: 0x7a5a3a, Pupil: 0x120d0c, Size: 1.16, Gap: 1.04},
		Coat: func(q vec) rgb {
			switch {
			case q.z < -5.5 || q.x > 8 && q.z < 1:
				return joyWhite
			case q.z > 3 && stripe(q.x+1.4*math.Sin(q.z*.4), 6.4, .8):
				return stripes
			}
			return joyGrey
		},
		Leg: func(front bool, z float64) rgb {
			if z < 4.5 {
				return joyWhite
			}
			return joyGrey
		},
		Face: func(f, s, u float64) rgb {
			d := math.Abs(s)
			switch {
			case nose(f, s, u):
				return 0xe8868c
			case smile(f, s, u):
				return 0x6a5450
			// A white muzzle and chin, and a blaze that narrows up the forehead.
			case f > .2 && (sq(s/.56)+sq((u+.50)/.34) < 1 || u < -.60 || d < .07+.17*math.Max(0, .45-u) && u < .92):
				return joyWhite
			}
			return joyGrey
		},
		Head: func(h head) { h.ears(1.08, h.paint(joyGrey), h.paint(pink)) },
		Tail: plainTail(3.1, joyGrey)}
}

// standing reports whether the happy cat is up on its hind legs. It lies down,
// stretches, chases its tail and holds on to a drag like any other cat.
func standing(a Action) bool {
	switch a {
	case Idle, Walk, Run, Tap, Purr, Look, Groom, Jump, Dance:
		return true
	}
	return false
}

func (a *Animal) joy(r rig, m *motion) {
	b := a.Build
	fat, lw := or(b.Fat, 1), or(b.LegW, 1)
	fid := m.fid

	// hop is the height of the bounce, from 0 to 1. spread swings each arm
	// from the chest (0) to straight out (1).
	hop, travel, step, lean := 0., 0., 0., 0.
	spread := func(d float64) float64 { return .12 }
	switch {
	case m.Action == Idle:
		// Four hops and two flings in each two-second cycle.
		hop = math.Abs(math.Sin(2 * m.t))
		spread = func(d float64) float64 { return .55 + .45*math.Sin(2*m.t+d*.5*math.Sin(m.t)) }
	case m.Action == Walk:
		hop, travel, step = .5-.5*math.Cos(m.t), 4.5, 4
		spread = func(d float64) float64 { return .55 + .35*d*m.sn }
	case m.Action == Run:
		hop, travel, step, lean = .5-.5*math.Cos(m.t), 7, 7, 1
		spread = func(d float64) float64 { return .85 + .15*math.Sin(m.t+d) }
	case m.Action == Tap:
		hop = math.Abs(math.Sin(2 * math.Pi * m.Phase))
		spread = func(d float64) float64 { return .55 + .45*hop }
	case m.Action == Purr:
		hop = .4 * math.Abs(math.Sin(3*m.t))
		spread = func(d float64) float64 { return .3 + .25*math.Sin(3*m.t) }
	case m.Action == Jump:
		spread = func(d float64) float64 { return .12 + .88*math.Max(fid.Tuck, 0) }
	case m.Action == Dance:
		envelope := fid.Rear
		spread = func(d float64) float64 { return .12 + envelope*(.55+.33*d*math.Sin(5*m.t)) }
	}
	lift := 8*hop + fid.Lift
	squash := 0.
	if m.Action == Idle || m.moving {
		squash = 1.6 * (1 - smooth(hop*3))
	}
	r.origin.z += lift

	// The meme faces its audience, so at rest the body turns to the viewer. A
	// tap turns back to put the paw on the pointer, and a dance twirls freely.
	if !m.moving && m.Action != Dance {
		toViewer := math.Remainder(math.Pi/2-m.Heading, tau)
		r = r.yaw(.85 * toViewer * (1 - m.stretch))
	}

	nod, tilt, turn := m.mood(-.12, .05*m.sn, 0)
	sway := fid.Sway
	m.rump = vec{-2, -2 * sway, 14 - squash*.5}
	m.chest = vec{-.5 + 2.5*lean, 1.5 * sway, 29 - squash}
	m.skull = vec{1.5 + 6*lean, 3 * sway, 46 - squash - lean}
	m.rump.z += fid.Rump * .4
	m.skull = m.skull.add(vec{fid.SkullX, 0, fid.SkullZ * .5})

	r.c.shadowSize, r.c.shadowLen = 1-.3*math.Max(hop, fid.Tuck), .7

	// The torso is the four-legged one stood on end, so the coat keeps its
	// place: x runs up the spine and z points out of the back.
	up := r.to(blend(m.rump, m.chest, .5)).nod(math.Pi / 2)
	coat := up.shader(1, a.Coat)
	m.coat = coat
	r.ball(m.rump, 10.4*fat, coat)
	for j := 1; j <= 10; j++ {
		r.ball(blend(m.rump, m.chest, float64(j)/10), (10.2-.22*float64(j))*fat, coat)
	}
	r.limb(m.chest, blend(m.chest, m.skull, .5), m.skull, 8.6, 8, coat)

	for side := 0; side < 2; side++ {
		d := float64(side*2 - 1)

		// Hind legs carry the weight, toes apart.
		hip := m.rump.add(vec{0, d * 5 * fat, -1})
		phase := m.t + float64(side)*math.Pi
		foot := vec{2 + travel*math.Cos(phase), d * (8 + 2.5*hop), 4 + step*math.Max(0, -math.Sin(phase)) + 3*fid.Tuck}
		if travel == 0 {
			foot.x = 2
		}
		knee := blend(hip, foot, .55).add(vec{2.5, d * .5, 0})
		leg := r.to(foot).shader(1, func(q vec) rgb { return a.Leg(false, q.z) })
		r.limb(hip, knee, foot, 5.8*lw, 3.6*lw, leg)
		r.ball(foot.add(vec{1.6, 0, -.3}), 4.3*lw, leg)

		// Front legs are arms.
		shoulder := m.chest.add(vec{1, d * 6.5 * fat, .5})
		out := spread(d)
		paw := blend(m.chest.add(vec{11, d * 5, -3}), m.chest.add(vec{3, d * 26, 4 + 3*hop}), out)
		if fid.Paw > 0 && Near(d, m.Heading) {
			paw = blend(paw, vec{m.skull.x + 14, d * 7, m.skull.z - 9 + 3*fid.Lick}, fid.Paw)
		}
		reaching := m.Action == Tap && side == 1
		if reaching {
			// The tapping paw ignores the hop, so it lands on the pointer.
			paw = blend(paw, vec{joyToe, .5, joyToeZ - lift}, m.stretch)
		}
		elbow := blend(shoulder, paw, .5).add(vec{0, d * 1.5, -2.5 * (1 - out)})
		arm := r.to(paw).shader(1, func(q vec) rgb {
			if q.dot(q) < sq(6*lw) {
				return joyWhite
			}
			return joyGrey
		})
		r.limb(shoulder, elbow, paw, 5.2*lw, 3.5*lw, arm)
		r.ball(paw, 4.4*lw, arm)
		if reaching && m.stretch > .86 {
			r.flash(r.pos(paw), m.stretch)
		}
	}

	// The tail stays low and curls out to one side.
	root := m.rump.add(vec{-7, 0, -1})
	r.tube(root, root.add(vec{-12, 3, -6}), vec{-15, 15, 4}, vec{-9, 20 + 3*m.sn, 14}, func(u float64) float64 { return 3.2 - 1.2*u }, only(r.paint(joyGrey)))
	a.face(r, m, nod, tilt, turn)
	if m.Action == Dance {
		r.notes(r.pos(m.skull), 26)
	}
}
