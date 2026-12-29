package cat

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// fakeSprite is a bouncing block on a camera that drifts.
func fakeSprite(t *testing.T) *Sprite {
	dir := t.TempDir()
	for i := range 90 {
		img := image.NewRGBA(image.Rect(0, 0, 200, 340))
		lift := int(30 * math.Abs(math.Sin(float64(i)*math.Pi/10)))
		for y := range 160 {
			for x := range 70 {
				img.SetRGBA(40+x+i%3, 100+i+y-lift, color.RGBA{uint8(i), 120, 120, 255})
			}
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%04d.png", i)), PNG(img), 0644); err != nil {
			t.Fatal(err)
		}
	}
	s, err := LoadSprite(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSpriteFallsBackToTheDrawing(t *testing.T) {
	if _, err := LoadSprite(t.TempDir()); err == nil {
		t.Fatal("loaded an empty folder")
	}
	var r Renderer
	if f := r.Render(Pose{Coat: HappyCat}, 56); f.Ink.Empty() {
		t.Fatal("no drawn cat")
	}
}

func TestSprite(t *testing.T) {
	s := fakeSprite(t)
	// The bounce stays and most of the 90 pixels of drift goes.
	if h := s.box.Dy(); h < 185 || h > 225 {
		t.Errorf("box is %d high", h)
	}
	UseSprite(s)
	defer UseSprite(nil)

	screen := image.Rect(0, 0, 1200, 800)
	settings := Defaults()
	var r Renderer
	for _, at := range []image.Point{{600, 400}, {3, 3}, {1197, 3}, {3, 797}, {1197, 797}, {600, 2}, {600, 798}, {2, 400}} {
		for i := range 8 {
			var f Follower
			sn, cs := math.Sincos(float64(i) * tau / 8)
			m := Sample{Screen: screen, Scale: 2}
			for j := range 90 {
				d := float64(min(j-40, 0)) * 6
				m.Pointer = image.Pt(at.X+int(cs*d), at.Y+int(sn*d))
				sc := f.Advance(dt, m, settings)
				frame := r.Render(sc.Pose, sc.Height)
				if !frame.Ink.In(frame.Image.Rect) {
					t.Fatalf("clipped at %v", frame.Ink)
				}
				p := m.Pointer.Sub(frame.Place(sc.Origin, screen))
				if j > 80 && frame.Image.RGBAAt(p.X, p.Y).A > 0 {
					t.Fatalf("covers the pointer at %v heading %d", m.Pointer, i)
				}
			}
		}
	}

	count := func(s Settings, m Sample, warm, frames int) int {
		var f Follower
		for range warm {
			f.Advance(dt, m, s)
		}
		seen := map[float64]bool{}
		for range frames {
			seen[f.Advance(dt, m, s).Pose.Phase] = true
		}
		return len(seen)
	}
	m := middle()
	awake := count(settings, m, 1, 60)
	if awake < 29 || awake > 31 {
		t.Errorf("%d frames in a second", awake)
	}
	if asleep := count(settings, m, 500, 60); asleep < 7 || asleep > 9 {
		t.Errorf("%d frames in a second asleep", asleep)
	}
	m.Buttons = Primary
	if n := count(settings, m, 1, 60); n != awake {
		t.Errorf("%d frames in a second while pressed", n)
	}
	// Three clicks make it dance: the picture changes even on a repeated frame.
	var f Follower
	click := middle()
	f.Advance(dt, click, settings)
	for range 3 {
		click.Buttons = Primary
		f.Advance(dt, click, settings)
		click.Buttons = 0
		f.Advance(dt, click, settings)
	}
	moved := 0
	var plain Renderer
	for range 100 {
		sc := f.Advance(dt, click, settings)
		if sc.Pose.Action != Dance {
			continue
		}
		still := sc.Pose
		still.Action, still.Move = Idle, Motion{}
		if string(r.Render(sc.Pose, sc.Height).Image.Pix) != string(plain.Render(still, sc.Height).Image.Pix) {
			moved++
		}
	}
	if moved < 80 {
		t.Errorf("danced for %d frames", moved)
	}
	settings.Still = true
	if n := count(settings, middle(), 1, 60); n != 1 {
		t.Errorf("reduced motion showed %d frames", n)
	}
	if icon := Icon(HappyCat, 64); icon.RGBAAt(32, 40).A != 255 {
		t.Error("no portrait")
	}
}
