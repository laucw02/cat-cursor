package cat

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"

	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

// The happy cat can be shown with transparent pictures the user supplies, in
// place of the drawn kitten: a folder of clip frames in name order (cmd/sprite),
// none of which ship with this project. It always faces the viewer. A stretch
// of the clip is its bounce, which never stops, and the whole clip is the dance
// of Option and three clicks.

const (
	spriteFPS    = 30.
	spriteHeight = 1.15 // standing height of the cat per unit of companion height
	spriteSleep  = .25  // playback rate while asleep
	beatTime     = .76  // seconds a bounce of a named loop takes
	// The tallest a cat is kept: its height at the largest Size on a screen of
	// two pixels per point. Sharper screens than that scale it up.
	spriteTallest = spriteHeight * 2 * MaxSize
	// How high the hop of a click goes, per unit of companion height.
	hopTap, hopJump = .05, .08
)

type spriteImage struct {
	img *image.RGBA
	at  image.Point // top left, from the ground below the cat
}

type Sprite struct {
	frames []spriteImage
	height float64         // median height of the cat in source pixels
	box    image.Rectangle // every frame, from the ground
	near   image.Rectangle // the frames of the bounce: what it is placed by
	reach  float64         // the furthest any of it is from the middle of the body
	loop   loop            // the bounce
	rate   float64         // frames of it per second
	after  int             // where the bounce takes over from the whole clip
}

// loop is a stretch of a clip that ends as it began, as loop.json in the folder
// of the frames may name it. Without that file it is the whole clip.
type loop struct {
	Start  int `json:"start"`  // first frame
	Frames int `json:"frames"` // how many
	Beats  int `json:"beats"`  // bounces they hold
}

func readLoop(dir string, count int) (loop, float64, error) {
	l := loop{Frames: count}
	data, err := os.ReadFile(filepath.Join(dir, "loop.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return l, spriteFPS, nil
	}
	if err == nil {
		l = loop{}
		err = json.Unmarshal(data, &l)
	}
	if err == nil && (l.Start < 0 || l.Frames < 1 || l.Beats < 1 || l.Start+l.Frames > count) {
		err = fmt.Errorf("loop.json names frames outside the %d there are", count)
	}
	if err != nil {
		return l, 0, err
	}
	return l, float64(l.Frames) / (float64(l.Beats) * beatTime), nil
}

var sprite *Sprite

// UseSprite replaces the drawn happy cat. Nil restores it. Call before drawing.
func UseSprite(s *Sprite) { sprite = s }

func spriteFor(c Coat) *Sprite {
	if c == HappyCat {
		return sprite
	}
	return nil
}

// Smooth reports whether a companion moves between its pictures at the full
// frame rate, even at rest.
func Smooth(c Coat) bool { return spriteFor(c) != nil }

// length is how long the whole clip runs, in seconds.
func (s *Sprite) length() float64 { return float64(len(s.frames)) / spriteFPS }

// frameAt is the frame to show a number of seconds into the whole clip.
func (s *Sprite) frameAt(seconds float64) int {
	return min(max(int(seconds*spriteFPS), 0), len(s.frames)-1)
}

// phase names a frame in a Pose.
func (s *Sprite) phase(frame int) float64 { return (float64(frame) + .5) / float64(len(s.frames)) }

func (s *Sprite) frame(phase float64) int {
	return min(max(int(phase*float64(len(s.frames))), 0), len(s.frames)-1)
}

func inkOf(img *image.RGBA) (r image.Rectangle) {
	b := img.Rect
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.Pix[img.PixOffset(x, y)+3] > 16 {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return r
}

// trend is a quantile of the values within reach of i. The window stops at the
// ends of the clip, where the camera does not wrap around.
func trend(v []int, i, reach int, q float64) int {
	near := slices.Clone(v[max(0, i-reach):min(len(v), i+reach+1)])
	slices.Sort(near)
	return near[int(q*float64(len(near)-1))]
}

// LoadSprite reads clip frames in name order, all on one canvas size.
func LoadSprite(dir string) (*Sprite, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.png"))
	if err != nil || len(paths) == 0 {
		return nil, errors.New("no frames in " + dir)
	}
	slices.Sort(paths)
	mark, rate, err := readLoop(dir, len(paths))
	if err != nil {
		return nil, err
	}
	var cuts []*image.RGBA // trimmed as they are read, to save memory
	var inks []image.Rectangle
	var bottoms, middles, heights []int
	for _, p := range paths {
		f, err := os.Open(p)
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
			return nil, errors.New("empty frame " + p)
		}
		cut := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
		draw.Draw(cut, cut.Rect, img, r.Min, draw.Src)
		cuts, inks = append(cuts, cut), append(inks, r)
		bottoms = append(bottoms, r.Max.Y)
		middles = append(middles, (r.Min.X+r.Max.X)/2)
		heights = append(heights, r.Dy())
	}
	s := &Sprite{loop: mark, rate: rate}
	tall := slices.Clone(heights)
	slices.Sort(tall)
	s.height = float64(tall[len(tall)/2])
	// No size draws it taller than this, so the rest would only take memory.
	shrink := math.Min(1, spriteTallest/s.height)
	for i, cut := range cuts {
		// Follow the ground and the middle over about a second. That removes
		// the slow drift of a hand-held camera and keeps every bounce.
		ground := image.Pt(trend(middles, i, 18, .5), trend(bottoms, i, 18, .85))
		at := inks[i].Min.Sub(ground)
		if shrink < 1 {
			size := scalePoint(cut.Rect.Max, shrink)
			small := image.NewRGBA(image.Rect(0, 0, max(1, size.X), max(1, size.Y)))
			draw.CatmullRom.Scale(small, small.Rect, cut, cut.Rect, draw.Src, nil)
			cut, at = small, scalePoint(at, shrink)
			cuts[i] = nil
		}
		s.frames = append(s.frames, spriteImage{img: cut, at: at})
		r := cut.Rect.Add(at)
		s.box = s.box.Union(r)
		if i >= mark.Start && i < mark.Start+mark.Frames {
			s.near = s.near.Union(r)
		}
	}
	s.height *= shrink
	// Room for the hop of a click.
	s.near.Min.Y -= int(math.Ceil(hopJump / spriteHeight * s.height))
	s.box = s.box.Union(s.near)
	for _, f := range s.frames {
		s.reach = math.Max(s.reach, farthest(f, -s.height/2))
	}
	// After the whole clip, take up the bounce where it looks most alike.
	last, best := s.frames[len(s.frames)-1], math.MaxInt
	for i := range mark.Frames {
		if d := differ(s.frames[mark.Start+i], last); d < best {
			s.after, best = i, d
		}
	}
	return s, nil
}

// farthest is how far a picture reaches from the point (0, y) above the ground.
func farthest(f spriteImage, y float64) (far float64) {
	b := f.img.Rect
	for j := b.Min.Y; j < b.Max.Y; j++ {
		for i := b.Min.X; i < b.Max.X; i++ {
			if f.img.Pix[f.img.PixOffset(i, j)+3] != 0 {
				far = math.Max(far, math.Hypot(float64(f.at.X+i)+.5, float64(f.at.Y+j)+.5-y))
			}
		}
	}
	return far
}

// differ is how far apart two pictures look, standing on the same ground.
func differ(a, b spriteImage) (sum int) {
	ra, rb := a.img.Rect.Add(a.at), b.img.Rect.Add(b.at)
	all := ra.Union(rb)
	for y := all.Min.Y; y < all.Max.Y; y++ {
		for x := all.Min.X; x < all.Max.X; x++ {
			p, q := a.img.RGBAAt(x-a.at.X, y-a.at.Y), b.img.RGBAAt(x-b.at.X, y-b.at.Y)
			sum += abs(int(p.R)-int(q.R)) + abs(int(p.G)-int(q.G)) + abs(int(p.B)-int(q.B)) + abs(int(p.A)-int(q.A))
		}
	}
	return sum
}

func abs(v int) int { return max(v, -v) }

// spriteCache holds the frames scaled to one size, made as they are needed.
type spriteCache struct {
	of     *Sprite
	height int
	k      float64
	frames []spriteImage
	out    Frame
	last   int // the frame now in out
	pivot  pivot
}

// use prepares the cache for a sprite at a size, and returns the size in use.
func (c *spriteCache) use(s *Sprite, height int) int {
	height = min(max(height, 16), 384)
	if c.of != s || c.height != height {
		k := spriteHeight * float64(height) / s.height
		// Room to sway, for the notes of a dance, and for a turn, which
		// perspective makes larger by up to the eye over the eye less one.
		reach := s.reach * k
		side := max(int(math.Ceil(float64(max(s.box.Dx(), s.box.Dy()))*k*1.4))+4,
			2*int(math.Ceil(reach*cardEye/(cardEye-1)))+6)
		origin := image.Pt(side/2, side/2+int(math.Round(s.height*k/2)))
		// The bounce alone says where the cat is, so that the screen edge
		// holds it the same whether it bounces or dances.
		ink := image.Rectangle{scalePoint(s.near.Min, k), scalePoint(s.near.Max, k)}.Add(origin)
		*c = spriteCache{of: s, height: height, k: k, frames: make([]spriteImage, len(s.frames)), last: -1,
			pivot: pivot{f64.Vec2{float64(origin.X), float64(origin.Y) - s.height*k/2}, reach},
			out:   Frame{Image: image.NewRGBA(image.Rect(0, 0, side, side)), Origin: origin, Ink: ink}}
	}
	return height
}

func (c *spriteCache) render(s *Sprite, p Pose, height int) Frame {
	c.use(s, height)
	i := s.frame(p.Phase)
	if i == c.last {
		return c.out
	}
	f := c.scaled(i)
	clear(c.out.Image.Pix)
	draw.Draw(c.out.Image, f.img.Rect.Add(c.out.Origin).Add(f.at), f.img, image.Point{}, draw.Src)
	c.last = i
	return c.out
}

// Stamp is a frame as one unchanging picture and where to put it, for a window
// system that can move a picture without copying it again.
type Stamp struct {
	Image      *image.RGBA // the same pointer for the same picture
	X, Y, W, H float64     // on the canvas of Frame
	Frame      Frame       // canvas size, origin and ink; its pixels are stale
}

// Stamp returns a frame that way, if the pose is nothing but a placed picture:
// a clip that is neither swaying nor dancing on the flat.
func (r *Renderer) Stamp(p Pose, height int) (Stamp, bool) {
	s := spriteFor(p.Coat)
	moved := p.Move
	moved.Shift, moved.Lift = 0, 0
	if s == nil || moved != (Motion{}) {
		return Stamp{}, false
	}
	c := &r.sprites
	height = c.use(s, height)
	f := c.scaled(s.frame(p.Phase))
	at := c.out.Origin.Add(f.at)
	return Stamp{f.img, float64(at.X) + p.Move.Shift*float64(height), float64(at.Y) - p.Move.Lift*float64(height),
		float64(f.img.Rect.Dx()), float64(f.img.Rect.Dy()), c.out}, true
}

// scaled returns a picture at the size in use, with a clear edge one pixel
// wide so that it can be moved by parts of a pixel.
func (c *spriteCache) scaled(i int) spriteImage {
	if c.frames[i].img == nil {
		src := c.of.frames[i]
		size := scalePoint(src.img.Rect.Max, c.k)
		img := image.NewRGBA(image.Rect(0, 0, max(1, size.X)+2, max(1, size.Y)+2))
		draw.CatmullRom.Scale(img, img.Rect.Inset(1), src.img, src.img.Rect, draw.Src, nil)
		c.frames[i] = spriteImage{img: img, at: scalePoint(src.at, c.k).Sub(image.Pt(1, 1))}
	}
	return c.frames[i]
}

func scalePoint(p image.Point, k float64) image.Point {
	return image.Pt(int(math.Round(float64(p.X)*k)), int(math.Round(float64(p.Y)*k)))
}

// origin places the whole animation beside the pointer, along the heading that
// the drawn cats use, so that no frame of it covers the hotspot.
func (s *Sprite) origin(x, y, heading float64, screen image.Rectangle, height int, gap float64) image.Point {
	k := spriteHeight * float64(height) / s.height
	halfW, halfH := float64(s.near.Dx())*k/2, float64(s.near.Dy())*k/2
	sn, cs := math.Sincos(heading)
	a, b := halfW+gap, halfH+gap
	d := math.Min(a/math.Max(math.Abs(cs), 1e-6), b/math.Max(math.Abs(sn), 1e-6))
	cx, cy := x-cs*d, y-sn*d
	// Without room above or below the pointer, stand beside it.
	if !screen.Empty() && (cy-halfH < float64(screen.Min.Y) || cy+halfH > float64(screen.Max.Y)) {
		cx = x - math.Copysign(a, cs)
	}
	mid := s.near.Min.Add(s.near.Max)
	return image.Pt(int(math.Round(cx-float64(mid.X)*k/2)), int(math.Round(cy-float64(mid.Y)*k/2)))
}

// icon is the head in the first frame of the bounce.
func (s *Sprite) icon(size int) *image.RGBA {
	img := s.frames[s.loop.Start].img
	h := img.Rect.Dy()
	sum, n := 0, 0
	for y := range h / 5 {
		for x := range img.Rect.Dx() {
			if img.Pix[img.PixOffset(x, y)+3] > 128 {
				sum, n = sum+x, n+1
			}
		}
	}
	mid := img.Rect.Dx() / 2
	if n > 0 {
		mid = sum / n
	}
	side, above := h*2/5, h*2/125
	src := image.Rect(mid-side/2, -above, mid-side/2+side, side-above)
	out := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(out, out.Rect, img, src, draw.Src, nil)
	// Round it off, like the heads it sits beside.
	r := float64(size) / 2
	for y := range size {
		for x := range size {
			cover := clamp(r-math.Hypot(float64(x)+.5-r, float64(y)+.5-r), 0, 1)
			at := out.PixOffset(x, y)
			for i := at; i < at+4; i++ {
				out.Pix[i] = byte(float64(out.Pix[i]) * cover)
			}
		}
	}
	return out
}
