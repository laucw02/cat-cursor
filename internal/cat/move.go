package cat

import (
	"image"
	"image/color"
	"math"

	"catcursor/internal/zoo"
	"golang.org/x/image/math/f64"
)

// mover applies a Motion to a finished flat frame.
type mover struct {
	img *image.RGBA
}

// apply keeps the canvas, origin and ink of the frame, so that the window it is
// painted in does not shift about while the companion moves inside it.
func (mv *mover) apply(in Frame, m Motion, height int) Frame {
	if mv.img == nil || mv.img.Rect != in.Image.Rect {
		mv.img = image.NewRGBA(in.Image.Rect)
	}
	clear(mv.img.Pix)
	h := float64(height)
	ox, oy := float64(in.Origin.X), float64(in.Origin.Y)
	ix, iy := float64(in.Ink.Min.X+in.Ink.Max.X)/2, float64(in.Ink.Min.Y+in.Ink.Max.Y)/2

	// A full turn is the width passing through its mirror image and back.
	wide := math.Cos(tau * (m.Turn + .5*smooth(-m.Face)))
	wide = math.Copysign(math.Max(math.Abs(wide), .08), wide)
	sx, sy := wide*(1-.6*m.Squash), 1+m.Squash
	sn, cs := math.Sincos(m.Tilt)
	// First about the feet: stretch, tilt, then move.
	a := f64.Aff3{cs * sx, -sn * sy, 0, sn * sx, cs * sy, 0}
	a[2] = ox + m.Shift*h - a[0]*ox - a[1]*oy
	a[5] = oy - m.Lift*h - a[3]*ox - a[4]*oy

	// Then the roll about the middle of the body, drawn in far enough that a
	// corner of it stays on the canvas.
	if m.Roll != 0 || m.Curl != 0 {
		reach := .42 * math.Hypot(float64(in.Ink.Dx()), float64(in.Ink.Dy()))
		b := in.Image.Rect
		room := min(ix-float64(b.Min.X), float64(b.Max.X)-ix, iy-float64(b.Min.Y), float64(b.Max.Y)-iy)
		k := 1 - m.Curl*(1-math.Min(.82, room/math.Max(reach, 1)))
		rs, rc := math.Sincos(tau * m.Roll)
		rs, rc = rs*k, rc*k
		r := f64.Aff3{rc, -rs, ix - rc*ix + rs*iy, rs, rc, iy - rs*ix - rc*iy}
		a = f64.Aff3{
			r[0]*a[0] + r[1]*a[3], r[0]*a[1] + r[1]*a[4], r[0]*a[2] + r[1]*a[5] + r[2],
			r[3]*a[0] + r[4]*a[3], r[3]*a[1] + r[4]*a[4], r[3]*a[2] + r[4]*a[5] + r[5],
		}
	}
	// The rim and shadow of a drawing reach a little beyond its ink.
	warp(mv.img, in.Image, a, in.Ink.Inset(-height/8))

	unit := h / UnitHeight
	switch m.Effect {
	case musicNotes:
		// Kept on the canvas: a note reaches this far above its place.
		top := math.Max(float64(in.Ink.Min.Y)-m.Lift*h, 19*unit)
		// A pale edge first, so the notes show on a dark desktop.
		for _, pass := range []struct {
			grow float64
			ink  color.RGBA
		}{{1.1, color.RGBA{250, 250, 250, 255}}, {0, color.RGBA{70, 70, 70, 255}}} {
			zoo.Notes(m.Beat, func(dx, dy, r float64) {
				dot(mv.img, ox+dx*unit, top+dy*unit, r*unit+pass.grow*unit, pass.ink)
			})
		}
	case confetti:
		throwConfetti(mv.img, m.Beat, ox, oy, h)
	}
	return Frame{Image: mv.img, Origin: in.Origin, Ink: in.Ink}
}

// warp draws part of src into a clear dst under the affine map a, sampling
// between pixels. It visits only where that part lands, which keeps a move
// cheap enough for every frame.
func warp(dst, src *image.RGBA, a f64.Aff3, part image.Rectangle) {
	part = part.Intersect(src.Rect)
	det := a[0]*a[4] - a[1]*a[3]
	if part.Empty() || math.Abs(det) < 1e-9 {
		return
	}
	lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, x := range []float64{float64(part.Min.X), float64(part.Max.X)} {
		for _, y := range []float64{float64(part.Min.Y), float64(part.Max.Y)} {
			for i := range 2 {
				v := a[3*i]*x + a[3*i+1]*y + a[3*i+2]
				lo[i], hi[i] = math.Min(lo[i], v), math.Max(hi[i], v)
			}
		}
	}
	area := image.Rect(int(math.Floor(lo[0])), int(math.Floor(lo[1])), int(math.Ceil(hi[0])), int(math.Ceil(hi[1]))).Intersect(dst.Rect)
	// Back from a pixel of dst to one of src, in 16.16 fixed point.
	const one = 1 << 16
	xx, xy, yx, yy := a[4]/det, -a[1]/det, -a[3]/det, a[0]/det
	du, dv := int(math.Round(xx*one)), int(math.Round(yx*one))
	for y := area.Min.Y; y < area.Max.Y; y++ {
		px, py := float64(area.Min.X)+.5-a[2], float64(y)+.5-a[5]
		u := int(math.Round((xx*px + xy*py - .5) * one))
		v := int(math.Round((yx*px + yy*py - .5) * one))
		out := dst.PixOffset(area.Min.X, y)
		for x := area.Min.X; x < area.Max.X; x, u, v, out = x+1, u+du, v+dv, out+4 {
			i, j := u>>16, v>>16
			if i < part.Min.X || i >= part.Max.X-1 || j < part.Min.Y || j >= part.Max.Y-1 {
				continue
			}
			at := src.PixOffset(i, j)
			p, q := src.Pix[at:at+8:at+8], src.Pix[at+src.Stride:at+src.Stride+8:at+src.Stride+8]
			if p[3]|p[7]|q[3]|q[7] == 0 {
				continue
			}
			fx, fy := u>>8&255, v>>8&255
			w0, w1, w2, w3 := (256-fx)*(256-fy), fx*(256-fy), (256-fx)*fy, fx*fy
			for c := range 4 {
				dst.Pix[out+c] = byte((int(p[c])*w0 + int(p[c+4])*w1 + int(q[c])*w2 + int(q[c+4])*w3 + 1<<15) >> 16)
			}
		}
	}
}

var confettiInks = [...]color.RGBA{
	{240, 70, 90, 255}, {250, 190, 40, 255}, {60, 190, 110, 255}, {60, 140, 240, 255}, {180, 90, 220, 255},
}

// throwConfetti drops coloured flecks past both sides of the dancer.
func throwConfetti(img *image.RGBA, u, x, ground, h float64) {
	shown := smooth(u*10) * (1 - smooth(u*10-9))
	for i := range 22 {
		n := float64(i)
		fall := math.Mod(u*3+scatter(n), 1)
		px := x + (scatter(n+40)-.5)*1.3*h + math.Sin(fall*tau+n)*.04*h
		py := ground - (1.25-1.2*fall)*h
		r := .028 * h * shown * (1 - smooth(fall*5-4))
		if r < .5 {
			continue
		}
		dot(img, px, py, r, confettiInks[i%len(confettiInks)])
	}
}

// scatter is a fixed, evenly spread number from 0 to 1 for each n.
func scatter(n float64) float64 {
	v := math.Sin(n*12.9898) * 43758.5453
	return v - math.Floor(v)
}

// dot draws a disc with a soft edge.
func dot(img *image.RGBA, x, y, r float64, ink color.RGBA) {
	area := image.Rect(int(x-r)-1, int(y-r)-1, int(x+r)+2, int(y+r)+2).Intersect(img.Rect)
	for j := area.Min.Y; j < area.Max.Y; j++ {
		for i := area.Min.X; i < area.Max.X; i++ {
			a := clamp(r+.5-math.Hypot(float64(i)+.5-x, float64(j)+.5-y), 0, 1)
			if a == 0 {
				continue
			}
			at := img.PixOffset(i, j)
			for n, v := range [4]uint8{ink.R, ink.G, ink.B, ink.A} {
				img.Pix[at+n] = byte(float64(v)*a + float64(img.Pix[at+n])*(1-a))
			}
		}
	}
}
