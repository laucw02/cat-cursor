// Command sprite cuts an animation out of a green screen video for the local
// Happy cat. It needs ffmpeg. The source and the frames it writes belong to
// whoever made the clip: keep them in local/, which git ignores.
//
//	go run ./cmd/sprite clip.mp4
package main

import (
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
)

const out = "local/happy-cat"

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func clamp(x float64) float64 { return math.Max(0, math.Min(1, x)) }

// key removes a green background. The result is premultiplied.
func key(src image.Image) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	rgb := make([][3]float64, w*h)
	for y := range h {
		for x := range w {
			r, g, bl, _ := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
			rgb[y*w+x] = [3]float64{float64(r >> 8), float64(g >> 8), float64(bl >> 8)}
		}
	}
	green := func(c [3]float64) float64 { return c[1] - math.Max(c[0], c[2]) }
	screen := green(rgb[0])
	if screen < 80 {
		must(fmt.Errorf("the corner of the video is not green"))
	}
	back := rgb[0]
	alpha := make([]float64, w*h)
	fur := make([][3]float64, w*h) // colour with the screen taken out
	for i, c := range rgb {
		mixed := clamp(1 - green(c)/screen)
		// Tighten the matte so that no screen colour is left around the fur.
		alpha[i] = clamp((mixed - .30) / .65)
		for j := range c {
			fur[i][j] = math.Max(0, math.Min(255, (c[j]-(1-mixed)*back[j])/math.Max(mixed, .25)))
		}
		fur[i][1] = math.Min(fur[i][1], (fur[i][0]+fur[i][2])/2+4)
	}
	keep := largest(alpha, w, h)
	// The core is well inside the outline, where the video's blurred colour
	// cannot reach.
	core := make([]bool, w*h)
	for i := range core {
		core[i] = keep[i]
		for dy := -3; dy <= 3 && core[i]; dy++ {
			for dx := -3; dx <= 3; dx++ {
				x, y := i%w+dx, i/w+dy
				if x < 0 || y < 0 || x >= w || y >= h || alpha[y*w+x] < 1 {
					core[i] = false
					break
				}
			}
		}
	}
	luma := func(c [3]float64) float64 { return .3*c[0] + .59*c[1] + .11*c[2] }
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i, a := range alpha {
		if !keep[i] || a == 0 {
			continue
		}
		c := fur[i]
		if !core[i] {
			// Edges take the tint of the fur behind them, at their own brightness.
			var sum [3]float64
			n := 0.
			for dy := -6; dy <= 6; dy++ {
				for dx := -6; dx <= 6; dx++ {
					x, y := i%w+dx, i/w+dy
					if x >= 0 && y >= 0 && x < w && y < h && core[y*w+x] {
						for j := range sum {
							sum[j] += fur[y*w+x][j]
						}
						n++
					}
				}
			}
			if n > 0 {
				for j := range sum {
					sum[j] /= n
				}
				k := math.Max(.85, math.Min(1.15, luma(c)/math.Max(1, luma(sum))))
				for j := range c {
					c[j] = math.Min(255, sum[j]*k)
				}
			}
		}
		for j := range c {
			img.Pix[i*4+j] = byte(c[j]*a + .5)
		}
		img.Pix[i*4+3] = byte(255*a + .5)
	}
	return img
}

// largest marks the biggest solid shape and the soft pixels beside it, which
// drops specks and watermarks left in the background.
func largest(alpha []float64, w, h int) []bool {
	label := make([]int, w*h)
	best, size := 0, 0
	for i, n := 0, 1; i < w*h; i++ {
		if label[i] != 0 || alpha[i] < .5 {
			continue
		}
		label[i] = n
		stack, count := []int{i}, 0
		for len(stack) > 0 {
			p := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			count++
			x, y := p%w, p/w
			for _, q := range [...][2]int{{x - 1, y}, {x + 1, y}, {x, y - 1}, {x, y + 1}} {
				if q[0] < 0 || q[1] < 0 || q[0] >= w || q[1] >= h {
					continue
				}
				if j := q[1]*w + q[0]; label[j] == 0 && alpha[j] >= .5 {
					label[j] = n
					stack = append(stack, j)
				}
			}
		}
		if count > size {
			best, size = n, count
		}
		n++
	}
	keep := make([]bool, w*h)
	for i := range keep {
		if best == 0 || label[i] != best {
			continue
		}
		for dy := -2; dy <= 2; dy++ {
			for dx := -2; dx <= 2; dx++ {
				x, y := i%w+dx, i/w+dy
				if x >= 0 && y >= 0 && x < w && y < h {
					keep[y*w+x] = true
				}
			}
		}
	}
	return keep
}

func ink(img *image.RGBA) (r image.Rectangle) {
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			if img.Pix[img.PixOffset(x, y)+3] > 16 {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return r
}

func main() {
	if len(os.Args) != 2 {
		must(fmt.Errorf("usage: go run ./cmd/sprite clip.mp4"))
	}
	tmp, err := os.MkdirTemp("", "sprite-*")
	must(err)
	defer os.RemoveAll(tmp)
	cmd := exec.Command("ffmpeg", "-v", "error", "-i", os.Args[1], "-vsync", "0", filepath.Join(tmp, "%04d.png"))
	cmd.Stderr = os.Stderr
	must(cmd.Run())
	paths, err := filepath.Glob(filepath.Join(tmp, "*.png"))
	must(err)
	slices.Sort(paths)
	var frames []*image.RGBA
	var union image.Rectangle
	for _, p := range paths {
		f, err := os.Open(p)
		must(err)
		src, err := png.Decode(f)
		f.Close()
		must(err)
		img := key(src)
		r := ink(img)
		if os.Getenv("SPRITE_STATS") != "" {
			fmt.Println(len(frames), r, r.Dx(), r.Dy())
		}
		union = union.Union(r)
		frames = append(frames, img)
	}
	must(os.RemoveAll(out))
	must(os.MkdirAll(out, 0755))
	for i, img := range frames {
		f, err := os.Create(filepath.Join(out, fmt.Sprintf("%04d.png", i)))
		must(err)
		must(png.Encode(f, img.SubImage(union)))
		must(f.Close())
	}
	fmt.Println("Wrote", len(frames), "frames of", union.Size(), "to", out)
}
