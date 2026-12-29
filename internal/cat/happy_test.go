package cat

import (
	"encoding/json"
	"testing"
)

func TestHappyCatIsTheDefault(t *testing.T) {
	s := Defaults()
	if s.Coat != HappyCat || s.Coat.Name() != "Happy cat" || !s.Coat.IsCat() || !s.Valid() {
		t.Fatalf("default is %v", s.Coat)
	}
	// Preferences written by earlier versions keep their companion.
	for _, c := range []Coat{Black, Ginger, firstAnimal, HappyCat - 1} {
		saved := Defaults()
		data, _ := json.Marshal(map[string]Coat{"Coat": c})
		if err := json.Unmarshal(data, &saved); err != nil || saved.Coat != c || !saved.Valid() {
			t.Errorf("saved coat %d became %d: %v", c, saved.Coat, err)
		}
	}
}

// The happy cat bounces at rest and after a click, and holds still on request.
func TestHappyCatBounces(t *testing.T) {
	run := func(s Settings, buttons uint8, frames int) (distinct int) {
		var f Follower
		var r Renderer
		m := middle()
		f.Advance(dt, m, s)
		m.Buttons = buttons
		seen := map[string]bool{}
		for range frames {
			sc := f.Advance(dt, m, s)
			seen[string(r.Render(sc.Pose, sc.Height).Image.Pix)] = true
		}
		return len(seen)
	}
	s := Defaults()
	if n := run(s, 0, 60); n < 20 {
		t.Errorf("only %d frames in a second at rest", n)
	}
	if n := run(s, Primary, 30); n < 15 {
		t.Errorf("only %d frames after a click", n)
	}
	s.Still = true
	if n := run(s, 0, 60); n != 1 {
		t.Errorf("reduced motion drew %d frames", n)
	}
	var f Follower
	for range 500 {
		f.Advance(dt, middle(), Defaults())
	}
	if f.act != Sleep {
		t.Errorf("did not sleep, got %v", f.act)
	}
}
