package cat

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

// loopClip is a fake clip of 90 frames that names a loop in them.
func loopClip(t *testing.T, mark string) (*Sprite, error) {
	s := fakeSprite(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "loop.json"), []byte(mark), 0644); err != nil {
		t.Fatal(err)
	}
	var err error
	s.loop, err = readLoop(dir, len(s.frames))
	return s, err
}

func TestLoopFile(t *testing.T) {
	for _, mark := range []string{`{"start":80,"frames":20,"beats":2}`, `{"start":0,"frames":0,"beats":1}`, `{"start":0,"frames":9}`, `nonsense`} {
		if _, err := loopClip(t, mark); err == nil {
			t.Errorf("accepted %s", mark)
		}
	}
	if l, err := readLoop(t.TempDir(), 9); err != nil || l != (loop{}) {
		t.Errorf("no file gave %+v, %v", l, err)
	}
}

// A clip's loop takes over the front of a pose set, and nothing else.
func TestFront(t *testing.T) {
	clip, err := loopClip(t, `{"start":10,"frames":20,"beats":2}`)
	if err != nil {
		t.Fatal(err)
	}
	set := fakePoses(t)
	stills := len(set.frames)
	set.UseFront(clip)
	set.UseFront(clip) // once is enough
	if len(set.frames) != stills+20 {
		t.Fatalf("%d pictures", len(set.frames))
	}
	shown := func(a Action, phase float64, view int) int {
		return set.picture(Pose{Action: a, Phase: phase, Heading: math.Pi/2 + float64(view)*math.Pi/4}, 112).frame - stills
	}
	for a := Idle; a <= Dance; a++ {
		if i := shown(a, .3, 0); i < 0 {
			t.Errorf("action %d shows a still to the viewer", a)
		}
		if i := shown(a, .3, 2); i >= 0 {
			t.Errorf("action %d shows the clip from the side", a)
		}
	}
	// Every frame of the loop in turn over its two beats.
	for i := range 20 {
		if got := shown(Idle, (float64(i)+.5)/10, 0); got != i {
			t.Errorf("at beat %v frame %d, want %d", (float64(i)+.5)/10, got, i)
		}
	}
	UseSprite(set)
	UsePerformance(clip)
	defer UseSprite(nil)
	defer UsePerformance(nil)
	var f Follower
	var r Renderer
	s, m := Defaults(), middle()
	m.Option = true
	var before Scene
	for range 90 {
		before = f.Advance(dt, m, s)
		if fr := r.Render(before.Pose, before.Height); !fr.Ink.In(fr.Image.Rect) || fr.Ink.Empty() {
			t.Fatalf("clipped at %v", fr.Ink)
		}
	}
	if f.clip >= 2 || f.view != 0 {
		t.Fatalf("beat %v view %v", f.clip, f.view)
	}
	var sc Scene
	for range 3 {
		m.Buttons = Primary
		f.Advance(dt, m, s)
		m.Buttons = 0
		sc = f.Advance(dt, m, s)
	}
	if !sc.Pose.Perform || sc.Origin != before.Origin {
		t.Errorf("the dance starts at %v, the bounce stood at %v", sc.Origin, before.Origin)
	}
}
