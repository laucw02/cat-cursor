package cat

import (
	"errors"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"

	"catcursor/internal/zoo"
	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

// The happy cat can be played from a folder of transparent PNG frames that the
// user supplies, in place of the drawn kitten. No frames ship with this
// project; see cmd/sprite.

const (
	spriteFPS    = 30.
	spriteHeight = 1.15 // standing height of the cat per unit of companion height
	spriteSleep  = .25  // playback rate while asleep
	spriteDance  = 1.6  // and while dancing
)

type spriteImage struct {
	img *image.RGBA
	at  image.Point // top left, from the ground below the cat
}

type Sprite struct {
	frames []spriteImage
	height float64         // median height of the cat in source pixels
	box    image.Rectangle // every frame, from the ground
	rest   int             // the frame for reduced motion and icons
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

// LoadSprite reads the frames in name order. Frames share one canvas size.
func LoadSprite(dir string) (*Sprite, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.png"))
	if err != nil || len(paths) == 0 {
		return nil, errors.New("no frames in " + dir)
	}
	slices.Sort(paths)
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
	s := &Sprite{}
	for i, cut := range cuts {
		// Follow the ground and the middle over about a second. That removes
		// the slow drift of a hand-held camera and keeps every bounce.
		ground := image.Pt(trend(middles, i, 18, .5), trend(bottoms, i, 18, .85))
		at := inks[i].Min.Sub(ground)
		s.frames = append(s.frames, spriteImage{cut, at})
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
	step   float64
}

func (c *spriteCache) render(s *Sprite, p Pose, height int) Frame {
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
	i := min(max(int(p.Phase*float64(len(s.frames))), 0), len(s.frames)-1)
	step := 0.
	if p.Action == Dance {
		step = p.Step
	}
	if i == c.last && step == c.step {
		return c.out
	}
	if c.frames[i].img == nil {
		src := s.frames[i]
		size := scalePoint(src.img.Rect.Max, c.k)
		img := image.NewRGBA(image.Rect(0, 0, max(1, size.X), max(1, size.Y)))
		draw.CatmullRom.Scale(img, img.Rect, src.img, src.img.Rect, draw.Src, nil)
		c.frames[i] = spriteImage{img, scalePoint(src.at, c.k)}
	}
	f := c.frames[i]
	clear(c.out.Image.Pix)
	if step == 0 {
		draw.Draw(c.out.Image, f.img.Rect.Add(c.out.Origin).Add(f.at), f.img, image.Point{}, draw.Src)
	} else {
		dance(c.out, f, step, float64(height)/UnitHeight)
	}
	c.last, c.step = i, step
	return c.out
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
	side := h * 2 / 5
	src := image.Rect(mid-side/2, -side/25, mid-side/2+side, side-side/25)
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

// dance sways and hops the cat on its feet, spins it around once half way
// through and sends up the notes of the drawn cats.
func dance(out Frame, f spriteImage, step, unit float64) {
	ease := smooth(step*6) * (1 - smooth(step*6-5))
	beat := math.Sin(step * tau * 4)
	sn, cs := math.Sincos(.24 * beat * ease)
	// A full turn is the width passing through its mirror image and back.
	wide := math.Cos(tau * smooth((step-.40)/.22))
	wide = math.Copysign(math.Max(math.Abs(wide), .08), wide)
	size := float64(f.img.Rect.Dy())
	lift := .10 * size * math.Abs(beat) * ease
	x, y := float64(f.at.X), float64(f.at.Y)
	draw.BiLinear.Transform(out.Image, f64.Aff3{
		cs * wide, -sn, float64(out.Origin.X) + cs*wide*x - sn*y,
		sn * wide, cs, float64(out.Origin.Y) - lift + sn*wide*x + cs*y,
	}, f.img, f.img.Rect, draw.Over, nil)
	top := float64(out.Origin.Y) + y - lift
	// A pale edge first, so the notes show on a dark desktop.
	for _, pass := range []struct {
		grow  float64
		shade byte
	}{{1.1, 250}, {0, 70}} {
		zoo.Notes(step, func(dx, dy, r float64) {
			dot(out.Image, float64(out.Origin.X)+dx*unit, top+dy*unit, r*unit+pass.grow*unit, pass.shade)
		})
	}
}

// dot draws a grey disc with a soft edge.
func dot(img *image.RGBA, x, y, r float64, shade byte) {
	area := image.Rect(int(x-r)-1, int(y-r)-1, int(x+r)+2, int(y+r)+2).Intersect(img.Rect)
	for j := area.Min.Y; j < area.Max.Y; j++ {
		for i := area.Min.X; i < area.Max.X; i++ {
			a := clamp(r+.5-math.Hypot(float64(i)+.5-x, float64(j)+.5-y), 0, 1)
			if a == 0 {
				continue
			}
			at := img.PixOffset(i, j)
			for n, v := range [4]float64{float64(shade), float64(shade), float64(shade), 255} {
				img.Pix[at+n] = byte(v*a + float64(img.Pix[at+n])*(1-a))
			}
		}
	}
}
