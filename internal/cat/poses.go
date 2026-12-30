package cat

import (
	"errors"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"

	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

// A pose set is the happy cat as stills seen from eight sides, five poses each,
// named like 2-left-crouch.png. View 0 faces the viewer and each next one is an
// eighth of a turn further, the head going to screen left first. All share one
// canvas, one scale and one ground line. No pictures ship with this project.

const views = 8

const (
	poseOpen = iota
	poseMid
	poseClosed
	poseCrouch
	poseUp
	poses
)

var viewNames = [views]string{"front", "front-left", "left", "back-left", "back", "back-right", "right", "front-right"}
var poseNames = [poses]string{"open", "mid", "closed", "crouch", "up"}

const (
	// tempo sets how fast a pose set bounces and dances; 1 is the clip's own
	// speed. Following and scrolling do not depend on it.
	tempo    = .5
	beatTime = beatMillis / 1000. / tempo // seconds for the bounce, two arm swings
	stretchy = 1.5                        // of the body, so that a slow beat keeps moving
	standing = 398.                       // height of the cat in the pictures the numbers below fit
	restPose = poseClosed                 // for reduced motion and the portrait
	highest  = 40.                        // lift of the feet, the most any pose uses
)

const beatMillis = 380 // length of the table below, at the clip's speed

// The bounce in slices: when each ends, which pose it shows, and at its middle
// how far the feet are off the ground, in picture pixels, and how stretched the
// body is.
var beat = [...]struct {
	end, pose     int // end in milliseconds
	lift, stretch float64
}{
	{40, poseClosed, 1, 0}, {70, poseCrouch, 1, -.04}, {90, poseOpen, 5, .02}, {120, poseOpen, 9, .03},
	{150, poseMid, 15, .02}, {190, poseMid, 19, .01}, {230, poseClosed, 21, 0}, {260, poseMid, 21, 0},
	{280, poseUp, 13, .03}, {310, poseUp, 9, .01}, {340, poseMid, 10, 0}, {380, poseMid, 4, -.03},
}

// bounce samples the loop at u, from 0 to 1. The pose changes in steps; height
// and stretch run smoothly through the changes. It and the table above are a
// stand-in: a motion track taken from a clip can take their place here.
func bounce(u float64) (pose int, lift, stretch float64) {
	ms := (u - math.Floor(u)) * beatMillis
	i, start := 0, 0.
	for ms >= float64(beat[i].end) && i < len(beat)-1 {
		start = float64(beat[i].end)
		i++
	}
	pose = beat[i].pose
	// Blend with the slice on whichever side of this one's middle ms falls.
	middle := func(n int) float64 {
		turns, k := 0., (n+len(beat))%len(beat)
		if n < 0 {
			turns = -beatMillis
		} else if n >= len(beat) {
			turns = beatMillis
		}
		from := 0
		if k > 0 {
			from = beat[k-1].end
		}
		return float64(from+beat[k].end)/2 + turns
	}
	a := i
	if ms < (start+float64(beat[i].end))/2 {
		a = i - 1
	}
	t := (ms - middle(a)) / (middle(a+1) - middle(a))
	p, q := beat[(a+len(beat))%len(beat)], beat[(a+1)%len(beat)]
	return pose, mix(p.lift, q.lift, t), stretchy * mix(p.stretch, q.stretch, t)
}

// loadPoses reads a full set from dir.
func loadPoses(dir string) (*Sprite, error) {
	s := &Sprite{views: true, rest: restPose}
	var ground image.Point
	var cuts []*image.RGBA
	var inks []image.Rectangle
	for v := range views {
		for p := range poses {
			name := filepath.Join(dir, string(rune('0'+v))+"-"+viewNames[v]+"-"+poseNames[p]+".png")
			f, err := os.Open(name)
			if err != nil {
				return nil, err
			}
			src, err := png.Decode(f)
			f.Close()
			if err != nil {
				return nil, err
			}
			img := image.NewRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()))
			draw.Draw(img, img.Rect, src, src.Bounds().Min, draw.Src)
			r := inkOf(img)
			if r.Empty() {
				return nil, errors.New("empty picture " + name)
			}
			cut := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
			draw.Draw(cut, cut.Rect, img, r.Min, draw.Src)
			cuts, inks = append(cuts, cut), append(inks, r)
			if v == 0 && p != poseUp {
				ground = image.Pt(img.Rect.Dx()/2, max(ground.Y, r.Max.Y))
			}
		}
	}
	for i, cut := range cuts {
		at := inks[i].Min.Sub(ground)
		s.frames = append(s.frames, spriteImage{img: cut, at: at})
		s.box = s.box.Union(cut.Rect.Add(at))
	}
	s.height = float64(inks[restPose].Dy())
	// Room for the top of a hop.
	s.box.Min.Y -= int(math.Ceil(highest * s.height / standing))
	return s, nil
}

// poseKey is everything that changes the picture.
type poseKey struct {
	frame         int
	lift, stretch int // hundredths of a pixel and thousandths
}

// picture chooses the still for a pose and how to place it.
func (s *Sprite) picture(p Pose, height int) poseKey {
	view := int(math.Round((p.Heading-math.Pi/2)/(math.Pi/4))) % views
	view = (view + views) % views
	u := p.Phase
	hop := math.Sin(math.Pi * clamp(u, 0, 1))
	unit := s.height / standing // picture pixels
	var pose int
	var lift, stretch float64 // of the feet above the ground, in picture pixels
	switch p.Action {
	case Sleep:
		pose, stretch = poseCrouch, .025*math.Sin(u*tau)-.03
	case Jump:
		pose, lift, stretch = poseUp, (12+28*hop)*unit, .05*hop
	case Tap, Reach:
		pose, lift, stretch = poseOpen, 16*hop*unit, .04*hop
	case Grab:
		pose, stretch = poseOpen, .06+.02*math.Sin(u*tau)
	case Stretch:
		pose, lift, stretch = poseUp, 12*unit, .09*hop
	case Groom:
		pose, stretch = poseClosed, .025*math.Sin(u*tau*4)
	default:
		var l float64
		pose, l, stretch = bounce(u)
		lift = l * unit
	}
	k := spriteHeight * float64(height) / s.height
	var offset float64 // of the picture, up
	if view == 0 && s.front.n > 0 {
		var i int
		i, offset, stretch = s.ahead(p, hop, stretch)
		return poseKey{i, int(math.Round(offset * unit * k * 100)), int(math.Round(stretch * 1000))}
	}
	i := view*poses + pose
	// The pictures of a jump are already off the ground.
	own := float64(-(s.frames[i].at.Y + s.frames[i].img.Rect.Dy()))
	offset = lift - own
	return poseKey{i, int(math.Round(offset * k * 100)), int(math.Round(stretch * 1000))}
}

// place is where a still lands on the canvas, moved and stretched about the
// feet: a map from its own pixels.
func (c *spriteCache) place(key poseKey) (spriteImage, f64.Aff3) {
	f := c.scaled(key.frame)
	lift, stretch := float64(key.lift)/100, float64(key.stretch)/1000
	sx, sy := 1-.6*stretch, 1+stretch
	// Stretch about the feet of this picture, wherever they are.
	feet := float64(f.at.Y + f.img.Rect.Dy() - 1)
	return f, f64.Aff3{
		sx, 0, float64(c.out.Origin.X) + sx*float64(f.at.X),
		0, sy, float64(c.out.Origin.Y) - lift + feet + sy*(float64(f.at.Y)-feet),
	}
}

func (c *spriteCache) draw(key poseKey) {
	f, a := c.place(key)
	warp(c.out.Image, f.img, a, f.img.Rect)
}

// Stamp is a frame as one unchanging picture and where to put it, for a window
// system that can move and stretch a picture without copying it again.
type Stamp struct {
	Image      *image.RGBA // the same pointer for the same picture
	X, Y, W, H float64     // on the canvas of Frame
	Frame      Frame       // canvas size, origin and ink; its pixels are stale
}

// Stamp returns a frame that way, if the pose is nothing but a placed picture:
// a pose set that is neither rolling nor dancing on the flat.
func (r *Renderer) Stamp(p Pose, height int) (Stamp, bool) {
	s := spriteFor(p.Coat)
	if s == nil || !s.views || p.Perform {
		return Stamp{}, false
	}
	m := p.Move
	p.Heading += m.Turn * tau
	m.Turn = 0
	if m != (Motion{}) {
		return Stamp{}, false
	}
	p.Move = m
	c := &r.sprites
	height = c.use(s, height)
	f, a := c.place(s.picture(p, height))
	return Stamp{f.img, a[2], a[5], a[0] * float64(f.img.Rect.Dx()), a[4] * float64(f.img.Rect.Dy()), c.out}, true
}
