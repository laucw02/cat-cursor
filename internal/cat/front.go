package cat

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"math"
	"os"
	"path/filepath"
)

// A pose set only approximates the cat. Where a clip of the real one faces the
// viewer, a stretch of it that ends as it began can stand in for every picture
// seen from the front, leaving the poses for the sides and back.

// loop is that stretch, as loop.json in the folder of the clip names it.
type loop struct {
	Start  int `json:"start"`  // first frame
	Frames int `json:"frames"` // how many
	Beats  int `json:"beats"`  // bounces they hold
}

func readLoop(dir string, count int) (l loop, err error) {
	data, err := os.ReadFile(filepath.Join(dir, "loop.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return l, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &l)
	}
	if err == nil && (l.Start < 0 || l.Frames < 1 || l.Beats < 1 || l.Start+l.Frames > count) {
		err = fmt.Errorf("loop.json names frames outside the %d there are", count)
	}
	return l, err
}

// front is where the pictures of a loop sit in a pose set.
type front struct {
	first, n            int
	wide, tall, resting int // within the loop
	beats               float64
}

// UseFront makes a pose set show the loop of a clip when it faces the viewer,
// at the size and on the ground of its own pictures and of the clip played
// whole. It does nothing without a loop. Call before drawing.
func (s *Sprite) UseFront(clip *Sprite) {
	if !s.views || s.front.n > 0 || clip == nil || clip.loop.Frames == 0 {
		return
	}
	k := s.height / clip.height
	s.front = front{first: len(s.frames), n: clip.loop.Frames, beats: float64(clip.loop.Beats)}
	wide, tall := 0, 0
	for i, f := range clip.frames[clip.loop.Start:][:clip.loop.Frames] {
		f.scale = k
		s.frames = append(s.frames, f)
		if w := f.img.Rect.Dx(); w > wide {
			wide, s.front.wide = w, i
		}
		if h := f.img.Rect.Dy(); h > tall {
			tall, s.front.tall = h, i
		}
		at := image.Rectangle{scalePoint(f.at, k), scalePoint(f.at.Add(f.img.Rect.Max), k)}
		// Room for a hop on top of the bounce.
		at.Min.Y -= int(math.Ceil(highest * s.height / standing))
		s.box = s.box.Union(at)
	}
}

// ahead chooses the picture of a pose facing the viewer, with how far to lift
// it, in the units of the bounce table, and how much to stretch it. The bounce
// itself is in the frames. stretch is what the pose set would use.
func (s *Sprite) ahead(p Pose, hop, stretch float64) (frame int, lift, stretched float64) {
	i := s.front.resting
	switch p.Action {
	case Sleep:
	case Jump:
		i, lift = s.front.tall, 28*hop
	case Tap, Reach:
		i, lift = s.front.wide, 16*hop
	case Grab:
		i = s.front.wide
	case Stretch:
		i, lift = s.front.tall, 12*hop
	case Groom:
	default:
		u := p.Phase / s.front.beats
		i, stretch = int((u-math.Floor(u))*float64(s.front.n)), 0
	}
	return s.front.first + i, lift, stretch
}
