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
	settings.Still = true
	if n := count(settings, middle(), 1, 60); n != 1 {
		t.Errorf("reduced motion showed %d frames", n)
	}
	if icon := Icon(HappyCat, 64); icon.RGBAAt(32, 40).A != 255 {
		t.Error("no portrait")
	}
}

// loopClip is a fake clip of 90 frames that names a bounce of 20 in them.
func loopClip(t *testing.T, mark string) (*Sprite, error) {
	dir := t.TempDir()
	for i := range 90 {
		img := image.NewRGBA(image.Rect(0, 0, 200, 340))
		for y := range 160 + i%20 {
			for x := range 70 {
				img.SetRGBA(40+x, 100+y, color.RGBA{uint8(i), 120, 120, 255})
			}
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%04d.png", i)), PNG(img), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "loop.json"), []byte(mark), 0644); err != nil {
		t.Fatal(err)
	}
	return LoadSprite(dir)
}

func TestLoopFile(t *testing.T) {
	for _, mark := range []string{`{"start":80,"frames":20,"beats":2}`, `{"start":0,"frames":0,"beats":1}`, `{"start":0,"frames":9}`, `nonsense`} {
		if _, err := loopClip(t, mark); err == nil {
			t.Errorf("accepted %s", mark)
		}
	}
	if s := fakeSprite(t); s.loop != (loop{Frames: 90}) || s.rate != spriteFPS {
		t.Errorf("no file gave %+v at %v", s.loop, s.rate)
	}
}

// The bounce runs on, a frame or less at a time, through everything but the
// dance of Option and three clicks.
func TestBounceRunsOn(t *testing.T) {
	s, err := loopClip(t, `{"start":10,"frames":20,"beats":2}`)
	if err != nil {
		t.Fatal(err)
	}
	UseSprite(s)
	defer UseSprite(nil)
	var f Follower
	var r Renderer
	settings := Defaults()
	m := middle()
	m.Screen = image.Rect(0, 0, 4000, 3000)
	m.Pointer = image.Pt(1500, 1500)
	f.Advance(dt, m, settings)
	at, last, turns := image.Point{}, -1, 0
	seen := map[Action]bool{}
	step := func(n int) (sc Scene) {
		for range n {
			before := f.clip
			sc = f.Advance(dt, m, settings)
			seen[sc.Pose.Action] = true
			i := s.frame(sc.Pose.Phase) - s.loop.Start
			if sc.Pose.Action == Dance && sc.Song != 0 {
				last, at = -1, image.Point{}
				continue
			}
			if i < 0 || i >= 20 {
				t.Fatalf("action %d left the bounce for frame %d", sc.Pose.Action, i+10)
			}
			// Always forward, and by one frame at most.
			if moved := math.Mod(f.clip-before+20, 20); last >= 0 && (moved <= 0 || moved > s.rate*dt+1e-9) {
				t.Fatalf("action %d moved the bounce %v frames", sc.Pose.Action, moved)
			}
			if i < last {
				turns++
			}
			last = i
			fr := r.Render(sc.Pose, sc.Height)
			p := sc.Position(fr, m.Screen).Add(fr.Origin)
			if d := p.Sub(at); at != (image.Point{}) && math.Hypot(float64(d.X), float64(d.Y)) > 45 {
				t.Fatalf("action %d jumped %v", sc.Pose.Action, d)
			}
			at = p
		}
		return sc
	}
	step(60)
	for range 40 { // follow
		m.Pointer = m.Pointer.Add(image.Pt(6, 3))
		step(1)
	}
	step(30)
	m.Buttons = Primary
	step(1)
	m.Buttons = 0
	step(30)
	m.Scroll = 12 // circle
	step(150)
	m.Scroll = 0
	step(150)
	step(600) // fidgets and sleep
	for _, a := range []Action{Idle, Walk, Tap, Roll, Sleep} {
		if !seen[a] {
			t.Errorf("never did action %d", a)
		}
	}
	if turns < 3 {
		t.Errorf("looped %d times", turns)
	}
}

// Option and three clicks play the whole clip through at its own speed, from
// where the bounce stood, and the bounce takes over afterwards.
func TestPerformance(t *testing.T) {
	clip, err := loopClip(t, `{"start":10,"frames":20,"beats":2}`)
	if err != nil {
		t.Fatal(err)
	}
	UseSprite(clip)
	defer UseSprite(nil)
	var f Follower
	var r Renderer
	s := Defaults()
	m := middle()
	m.Option = true
	var before Scene
	for range 60 {
		before = f.Advance(dt, m, s)
	}
	click := func(n int) (sc Scene) {
		for range n {
			m.Buttons = Primary
			f.Advance(dt, m, s)
			m.Buttons = 0
			sc = f.Advance(dt, m, s)
		}
		return sc
	}
	sc := click(3)
	if sc.Song != 1 || sc.Pose.Move != (Motion{}) || sc.Origin != before.Origin || r.Render(sc.Pose, sc.Height).Ink.Empty() {
		t.Fatalf("no performance: %+v from %v", sc, before.Origin)
	}
	// Moving, scrolling and more clicks leave it playing.
	m.Pointer = m.Pointer.Add(image.Pt(200, 50))
	m.Scroll = 30
	f.Advance(dt, m, s)
	m.Scroll = 0
	was := f.elapsed
	if sc = click(2); sc.Song != 1 || f.elapsed <= was {
		t.Fatalf("interrupted: %+v", sc)
	}
	// The music's clock drives it.
	m.Played, m.Heard = 1.5, true
	sc = f.Advance(dt, m, s)
	if i := clip.frame(sc.Pose.Phase); i != 45 {
		t.Errorf("frame %d, want 45", i)
	}
	m.Heard = false
	m.Screen = image.Rect(0, 0, 4000, 3000)
	for range 30 {
		sc = f.Advance(dt, m, s)
	}
	stood := sc.Origin
	for range int(clip.length()/dt) + 5 {
		sc = f.Advance(dt, m, s)
		if d := sc.Origin.Sub(stood); math.Hypot(float64(d.X), float64(d.Y)) > 3 {
			t.Fatalf("the end of the dance moved it %v", d)
		}
	}
	if i := clip.frame(sc.Pose.Phase); sc.Song != 0 || i < 10 || i >= 30 {
		t.Fatalf("still performing: %+v at %d", sc, i)
	}
	f.tapped = 1
	if sc = click(3); sc.Song != 2 {
		t.Errorf("a fresh triple click gave song %d", sc.Song)
	}
	s.Still = true
	if sc = f.Advance(dt, m, s); sc.Song != 0 || clip.frame(sc.Pose.Phase) != 10 {
		t.Error("reduced motion performed")
	}
}

// Frames no size could show in full are kept smaller.
func TestTallFramesShrink(t *testing.T) {
	dir := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 400, 800))
	for y := 100; y < 700; y++ {
		for x := 100; x < 300; x++ {
			img.SetRGBA(x, y, color.RGBA{90, 90, 90, 255})
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "0.png"), PNG(img), 0644); err != nil {
		t.Fatal(err)
	}
	s, err := LoadSprite(dir)
	if err != nil {
		t.Fatal(err)
	}
	if h := s.frames[0].img.Rect.Dy(); float64(h) > spriteTallest+1 || math.Abs(s.height-spriteTallest) > 1 {
		t.Errorf("kept %d high, standing %v", h, s.height)
	}
	UseSprite(s)
	defer UseSprite(nil)
	var r Renderer
	f := r.Render(Pose{Coat: HappyCat}, 112)
	if h := inkOf(f.Image).Dy(); h < 126 || h > 132 {
		t.Errorf("drawn %d high, want %v", h, spriteHeight*112)
	}
	if _, ok := r.Stamp(Pose{Coat: HappyCat, Move: Motion{Lift: .05}}, 112); !ok {
		t.Error("a hop is not a stamp")
	}
	if _, ok := r.Stamp(Pose{Coat: HappyCat, Move: Motion{Tilt: .1}}, 112); ok {
		t.Error("a sway is a stamp")
	}
}
