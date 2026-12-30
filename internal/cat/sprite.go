package cat

import (
	"errors"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"

	"golang.org/x/image/draw"
)

// The happy cat can be shown with transparent pictures the user supplies, in
// place of the drawn kitten: a pose set (poses.go), or a folder of clip frames
// played in name order (cmd/sprite). Neither ships with this project.

const (
	spriteFPS    = 30.
	spriteHeight = 1.15 // standing height of the cat per unit of companion height
	spriteSleep  = .25  // playback rate while asleep
	spriteDance  = 1.6  // and while dancing
)

type spriteImage struct {
	img   *image.RGBA
	at    image.Point // top left, from the ground below the cat
	scale float64     // of these pixels to the set's; zero means one
}

type Sprite struct {
	frames []spriteImage
	height float64         // median height of the cat in source pixels
	box    image.Rectangle // every frame, from the ground
	rest   int             // the frame for reduced motion and icons
	views  bool            // a pose set rather than a clip
	loop   loop            // the bounce within a clip, if it names one
	front  front           // a clip's bounce, shown by a pose set to the viewer
}

// Smooth reports whether a companion moves between its pictures at the full
// frame rate, even at rest.
func Smooth(c Coat) bool { s := spriteFor(c); return s != nil && s.views }

var sprite *Sprite

// performance is the clip the happy cat dances through after Option and three clicks, at
// its own speed. Nil leaves the usual dance.
var performance *Sprite

// UsePerformance sets the clip for that dance. Call before drawing.
func UsePerformance(s *Sprite) { performance = s }

// length is how long a clip runs, in seconds.
func (s *Sprite) length() float64 { return float64(len(s.frames)) / spriteFPS }

// frameAt is the frame of a clip to show a number of seconds into it.
func (s *Sprite) frameAt(seconds float64) int {
	return min(max(int(seconds*spriteFPS), 0), len(s.frames)-1)
}

// UseSprite replaces the drawn happy cat. Nil restores it. Call before drawing.
func UseSprite(s *Sprite) { sprite = s }

func spriteFor(c Coat) *Sprite {
	if c == HappyCat {
		return sprite
	}
	return nil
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

// LoadSprite reads a pose set, or else clip frames in name order. Either way
// the pictures share one canvas size.
func LoadSprite(dir string) (*Sprite, error) {
	if _, err := os.Stat(filepath.Join(dir, "0-front-open.png")); err == nil {
		return loadPoses(dir)
	}
	paths, err := filepath.Glob(filepath.Join(dir, "*.png"))
	if err != nil || len(paths) == 0 {
		return nil, errors.New("no frames in " + dir)
	}
	slices.Sort(paths)
	mark, err := readLoop(dir, len(paths))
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
	s := &Sprite{loop: mark}
	for i, cut := range cuts {
		// Follow the ground and the middle over about a second. That removes
		// the slow drift of a hand-held camera and keeps every bounce.
		ground := image.Pt(trend(middles, i, 18, .5), trend(bottoms, i, 18, .85))
		at := inks[i].Min.Sub(ground)
		s.frames = append(s.frames, spriteImage{img: cut, at: at})
		s.box = s.box.Union(cut.Rect.Add(at))
		if heights[i] > heights[s.rest] {
			s.rest = i
		}
	}
	sorted := slices.Clone(heights)
	slices.Sort(sorted)
	s.height = float64(sorted[len(sorted)/2])
	return s, nil
}

// spriteCache holds the frames scaled to one size, made as they are needed.
type spriteCache struct {
	of     *Sprite
	height int
	k      float64
	frames []spriteImage
	out    Frame
	last   int
	key    poseKey // the picture of a pose set now in out
}

// use prepares the cache for a sprite at a size, and returns the size in use.
func (c *spriteCache) use(s *Sprite, height int) int {
	height = min(max(height, 16), 384)
	if c.of != s || c.height != height {
		k := spriteHeight * float64(height) / s.height
		// The margin is room to sway and for the notes of a dance.
		side := int(math.Ceil(float64(max(s.box.Dx(), s.box.Dy()))*k*1.4)) + 4
		mid := s.box.Min.Add(s.box.Max)
		origin := image.Pt(side/2-int(math.Round(float64(mid.X)*k/2)), side/2-int(math.Round(float64(mid.Y)*k/2)))
		ink := image.Rectangle{scalePoint(s.box.Min, k), scalePoint(s.box.Max, k)}.Add(origin)
		*c = spriteCache{of: s, height: height, k: k, frames: make([]spriteImage, len(s.frames)), last: -1,
			out: Frame{Image: image.NewRGBA(image.Rect(0, 0, side, side)), Origin: origin, Ink: ink}}
	}
	return height
}

func (c *spriteCache) render(s *Sprite, p Pose, height int) Frame {
	height = c.use(s, height)
	if s.views {
		key := s.picture(p, height)
		if c.last < 0 || key != c.key {
			clear(c.out.Image.Pix)
			c.draw(key)
			c.key, c.last = key, 0
		}
		return c.out
	}
	i := min(max(int(p.Phase*float64(len(s.frames))), 0), len(s.frames)-1)
	if i == c.last {
		return c.out
	}
	f := c.scaled(i)
	clear(c.out.Image.Pix)
	draw.Draw(c.out.Image, f.img.Rect.Add(c.out.Origin).Add(f.at), f.img, image.Point{}, draw.Src)
	c.last = i
	return c.out
}

// scaled returns a picture at the size in use, with a clear edge one pixel
// wide so that it can be moved by parts of a pixel.
func (c *spriteCache) scaled(i int) spriteImage {
	if c.frames[i].img == nil {
		src := c.of.frames[i]
		k := c.k
		if src.scale != 0 {
			k *= src.scale
		}
		size := scalePoint(src.img.Rect.Max, k)
		img := image.NewRGBA(image.Rect(0, 0, max(1, size.X)+2, max(1, size.Y)+2))
		draw.CatmullRom.Scale(img, img.Rect.Inset(1), src.img, src.img.Rect, draw.Src, nil)
		c.frames[i] = spriteImage{img: img, at: scalePoint(src.at, k).Sub(image.Pt(1, 1))}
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
	halfW, halfH := float64(s.box.Dx())*k/2, float64(s.box.Dy())*k/2
	sn, cs := math.Sincos(heading)
	a, b := halfW+gap, halfH+gap
	d := math.Min(a/math.Max(math.Abs(cs), 1e-6), b/math.Max(math.Abs(sn), 1e-6))
	cx, cy := x-cs*d, y-sn*d
	// Without room above or below the pointer, stand beside it.
	if !screen.Empty() && (cy-halfH < float64(screen.Min.Y) || cy+halfH > float64(screen.Max.Y)) {
		cx = x - math.Copysign(a, cs)
	}
	mid := s.box.Min.Add(s.box.Max)
	return image.Pt(int(math.Round(cx-float64(mid.X)*k/2)), int(math.Round(cy-float64(mid.Y)*k/2)))
}

// icon is the head of the resting frame.
func (s *Sprite) icon(size int) *image.RGBA {
	img := s.frames[s.rest].img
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
	if s.views {
		// Sharp pictures, with the ears well inside the circle.
		side, above = h*12/25, h/17
	}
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
