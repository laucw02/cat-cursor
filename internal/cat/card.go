package cat

import (
	"image"
	"math"

	"golang.org/x/image/math/f64"
)

const (
	cardEye  = 4.  // distance of the eye, in reaches of the card: a light perspective
	cardEdge = .18 // how much of the card still shows edge on
)

// card is a flat picture turned about a line through pivot. From behind it is
// the same picture: mirrored after a spin, upside down after a flip.
type card struct {
	pivot  f64.Vec2 // on the destination
	sn, cs float64
	flip   bool // about the horizontal axis, else the vertical one
	eye    float64
}

func newCard(m Motion, pivot f64.Vec2, reach float64) card {
	turns, flip := m.Spin, false
	if m.Flip != 0 {
		turns, flip = m.Flip, true
	}
	sn, cs := math.Sincos(tau * turns)
	cs = math.Copysign(math.Max(math.Abs(cs), cardEdge), cs)
	return card{pivot: pivot, sn: sn, cs: cs, flip: flip, eye: cardEye * reach}
}

// show is where a point of the flat picture appears. Both are from the pivot.
func (c card) show(x, y float64) (float64, float64) {
	along, across := x, y
	if c.flip {
		along, across = y, x
	}
	k := c.eye / (c.eye - along*c.sn)
	along, across = along*c.cs*k, across*k
	if c.flip {
		return across, along
	}
	return along, across
}

// back is the point of the flat picture that appears at (x, y).
func (c card) back(x, y float64) (float64, float64, bool) {
	along, across := x, y
	if c.flip {
		along, across = y, x
	}
	den := c.cs*c.eye + along*c.sn
	if den*c.cs <= 0 {
		return 0, 0, false
	}
	along = along * c.eye / den
	across *= (c.eye - along*c.sn) / c.eye
	if c.flip {
		return across, along, true
	}
	return along, across, true
}

// draw puts src, placed by the affine map a, into a clear dst as the card.
func (c card) draw(dst, src *image.RGBA, a f64.Aff3) {
	det := a[0]*a[4] - a[1]*a[3]
	if src.Rect.Empty() || math.Abs(det) < 1e-9 {
		return
	}
	lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, x := range []float64{float64(src.Rect.Min.X), float64(src.Rect.Max.X)} {
		for _, y := range []float64{float64(src.Rect.Min.Y), float64(src.Rect.Max.Y)} {
			px, py := c.show(a[0]*x+a[1]*y+a[2]-c.pivot[0], a[3]*x+a[4]*y+a[5]-c.pivot[1])
			for i, v := range [2]float64{px + c.pivot[0], py + c.pivot[1]} {
				lo[i], hi[i] = math.Min(lo[i], v), math.Max(hi[i], v)
			}
		}
	}
	area := image.Rect(int(math.Floor(lo[0])), int(math.Floor(lo[1])), int(math.Ceil(hi[0])), int(math.Ceil(hi[1]))).Intersect(dst.Rect)
	// Several samples across the squashed way keep the edges clean.
	n := min(int(math.Ceil(1/math.Abs(c.cs)-.05)), 4)
	n = max(n, 1)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		out := dst.PixOffset(area.Min.X, y)
		for x := area.Min.X; x < area.Max.X; x, out = x+1, out+4 {
			var sum [4]int
			for i := range n {
				px, py := float64(x)+.5-c.pivot[0], float64(y)+.5-c.pivot[1]
				if off := (float64(i)+.5)/float64(n) - .5; c.flip {
					py += off
				} else {
					px += off
				}
				px, py, ok := c.back(px, py)
				if !ok {
					continue
				}
				px, py = px+c.pivot[0]-a[2], py+c.pivot[1]-a[5]
				sample(&sum, src, (a[4]*px-a[1]*py)/det-.5, (a[0]*py-a[3]*px)/det-.5)
			}
			for i, v := range sum {
				dst.Pix[out+i] = byte((v + n<<15) / (n << 16))
			}
		}
	}
}

// sample adds the colour of src between pixels at (u, v), in 1/65536ths.
func sample(sum *[4]int, src *image.RGBA, u, v float64) {
	b := src.Rect
	if u < float64(b.Min.X) || u >= float64(b.Max.X-1) || v < float64(b.Min.Y) || v >= float64(b.Max.Y-1) {
		return
	}
	i, j := int(u), int(v)
	at := src.PixOffset(i, j)
	p, q := src.Pix[at:at+8:at+8], src.Pix[at+src.Stride:at+src.Stride+8:at+src.Stride+8]
	if p[3]|p[7]|q[3]|q[7] == 0 {
		return
	}
	fx, fy := int((u-float64(i))*256), int((v-float64(j))*256)
	w0, w1, w2, w3 := (256-fx)*(256-fy), fx*(256-fy), (256-fx)*fy, fx*fy
	for c := range 4 {
		sum[c] += int(p[c])*w0 + int(p[c+4])*w1 + int(q[c])*w2 + int(q[c+4])*w3
	}
}
