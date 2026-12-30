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
	click.Option = true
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

// fakePoses is a set of blocks, told apart by their colour.
func fakePoses(t *testing.T) *Sprite {
	dir := t.TempDir()
	for v := range views {
		for p := range poses {
			img := image.NewRGBA(image.Rect(0, 0, 448, 448))
			top, bottom := 24, 422
			if p == poseUp {
				top, bottom = 4, 410
			}
			for y := top; y < bottom; y++ {
				for x := 150; x < 300; x++ {
					img.SetRGBA(x, y, color.RGBA{uint8(30 * v), uint8(40 * p), 90, 255})
				}
			}
			name := fmt.Sprintf("%d-%s-%s.png", v, viewNames[v], poseNames[p])
			if err := os.WriteFile(filepath.Join(dir, name), PNG(img), 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
	s, err := LoadSprite(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func viewOf(p Pose) int {
	return (int(math.Round((p.Heading-math.Pi/2)/(math.Pi/4)))%views + views) % views
}

func TestPoses(t *testing.T) {
	UseSprite(fakePoses(t))
	defer UseSprite(nil)
	var r Renderer
	settings := Defaults()
	// Following in each direction turns to that side, one side at a time.
	for i := range views {
		var f Follower
		m := middle()
		f.Advance(dt, m, settings)
		want := (i + 6) % views // moving right, i = 0, shows view 6
		sn, cs := math.Sincos(float64(i) * tau / views)
		last, changes := 0, 0
		for n := range 60 {
			m.Screen = image.Rect(-2000, -2000, 4000, 4000)
			if n > 0 {
				m.Pointer = m.Pointer.Add(image.Pt(int(math.Round(cs*14)), int(math.Round(sn*14))))
			}
			sc := f.Advance(dt, m, settings)
			r.Render(sc.Pose, sc.Height)
			v := viewOf(sc.Pose)
			if d := int(math.Abs(math.Remainder(float64(v-last), views))); d > 1 {
				t.Fatalf("heading %d skipped from view %d to %d", i, last, v)
			}
			if v != last {
				changes++
			}
			last = v
		}
		if last != want || changes > 4 {
			t.Errorf("heading %d shows view %d after %d changes, want %d", i, last, changes, want)
		}
		for range 90 {
			last = viewOf(f.Advance(dt, m, settings).Pose)
		}
		if last != 0 {
			t.Errorf("heading %d did not come back to the front: %d", i, last)
		}
	}
	// A shaky direction on the line between two sides does not flicker.
	var f Follower
	m := middle()
	f.Advance(dt, m, settings)
	var seen []int
	for n := range 120 {
		a := tau/16 + .12*math.Sin(float64(n))
		sn, cs := math.Sincos(a)
		m.Pointer = m.Pointer.Add(image.Pt(int(cs*14), int(sn*14)))
		m.Screen = image.Rect(0, 0, 9000, 9000)
		v := viewOf(f.Advance(dt, m, settings).Pose)
		if n > 40 {
			seen = append(seen, v)
		}
	}
	for _, v := range seen {
		if v != seen[0] {
			t.Fatalf("flickered between %d and %d", seen[0], v)
		}
	}
	// The dance of three clicks shows every side.
	sides := map[int]bool{}
	for i := range 100 {
		m := swayDance(float64(i) / 100)
		sides[int(math.Round(m.Turn*views))%views] = true
	}
	if len(sides) != views {
		t.Errorf("a full turn shows %d sides", len(sides))
	}
	settings.Still = true
	f = Follower{}
	first := string(r.Render(f.Advance(dt, middle(), settings).Pose, 112).Image.Pix)
	for range 60 {
		if string(r.Render(f.Advance(dt, middle(), settings).Pose, 112).Image.Pix) != first {
			t.Fatal("moved with reduced motion")
		}
	}
	for _, pose := range []Action{Idle, Sleep, Jump, Tap, Grab, Stretch, Groom} {
		for i := range 20 {
			f := r.Render(Pose{Action: pose, Coat: HappyCat, Phase: float64(i) / 20, Heading: math.Pi / 2}, 232)
			if !inkOf(f.Image).In(f.Image.Rect.Inset(1)) {
				t.Fatalf("action %d touches the edge", pose)
			}
		}
	}
	if Icon(HappyCat, 64).RGBAAt(32, 40).A != 255 {
		t.Error("no portrait")
	}
	standing := Pose{Coat: HappyCat, Heading: math.Pi / 2}
	a, ok := r.Stamp(standing, 112)
	b, _ := r.Stamp(standing, 112)
	if !ok || a.Image != b.Image || a.W <= 0 || a.H <= 0 {
		t.Error("no stamp of a standing cat")
	}
	rolling := standing
	rolling.Move.Roll = .3
	if _, ok := r.Stamp(rolling, 112); ok {
		t.Error("a roll is not a stamp")
	}
}

// A pose set dances at its own tempo; the drawings keep theirs.
func TestTempo(t *testing.T) {
	defer UseSprite(nil)
	for _, c := range []struct {
		sprite *Sprite
		want   float64
	}{{fakePoses(t), danceTime / tempo}, {nil, danceTime}} {
		UseSprite(c.sprite)
		var f Follower
		m := middle()
		m.Option = true
		f.Advance(dt, m, Defaults())
		for range 3 {
			m.Buttons = Primary
			f.Advance(dt, m, Defaults())
			m.Buttons = 0
			f.Advance(dt, m, Defaults())
		}
		if f.duration != c.want {
			t.Errorf("danced for %v seconds, want %v", f.duration, c.want)
		}
	}
}

// Three clicks play the clip through at its own speed, even over a pose set.
func TestPerformance(t *testing.T) {
	stills := fakePoses(t)
	clip := fakeSprite(t)
	UseSprite(stills)
	UsePerformance(clip)
	defer UseSprite(nil)
	defer UsePerformance(nil)
	var f Follower
	var r Renderer
	s := Defaults()
	m := middle()
	m.Option = true
	f.Advance(dt, m, s)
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
	if !sc.Pose.Perform || sc.Song != 1 || sc.Pose.Move != (Motion{}) || r.Render(sc.Pose, sc.Height).Ink.Empty() {
		t.Fatalf("no performance: %+v", sc)
	}
	// Moving, scrolling and more clicks leave it playing.
	m.Pointer = m.Pointer.Add(image.Pt(200, 50))
	m.Scroll = 30
	f.Advance(dt, m, s)
	m.Scroll = 0
	before := f.elapsed
	if sc = click(2); !sc.Pose.Perform || sc.Song != 1 || f.elapsed <= before {
		t.Fatalf("interrupted: %+v", sc)
	}
	// The music's clock drives it.
	m.Played, m.Heard = 1.5, true
	sc = f.Advance(dt, m, s)
	if want := (45.5) / float64(len(clip.frames)); sc.Pose.Phase != want {
		t.Errorf("frame at %v, want %v", sc.Pose.Phase, want)
	}
	m.Heard = false
	for range int(clip.length()/dt) + 5 {
		sc = f.Advance(dt, m, s)
	}
	if sc.Pose.Perform || sc.Song != 0 {
		t.Fatalf("still performing: %+v", sc)
	}
	f.tapped = 1
	if sc = click(3); sc.Song != 2 {
		t.Errorf("a fresh triple click gave song %d", sc.Song)
	}
	s.Still = true
	if sc = f.Advance(dt, m, s); sc.Song != 0 || sc.Pose.Perform {
		t.Error("reduced motion performed")
	}
}
