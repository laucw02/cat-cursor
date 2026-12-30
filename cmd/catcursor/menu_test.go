package main

import (
	"catcursor/internal/cat"
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestMenuSavesPreferences(t *testing.T) {
	a := app{settings: cat.Defaults(), config: filepath.Join(t.TempDir(), "prefs", "preferences.json")}
	for _, item := range []int{coatFirst + 1, sizeFirst + 3, gapFirst, speedFirst + 2, nap, still, music, toggle} {
		if a.choose(item) {
			t.Error("early exit")
		}
	}
	data, err := os.ReadFile(a.config)
	if err != nil {
		t.Fatal(err)
	}
	var saved cat.Settings
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if saved != a.settings || saved.Coat != cat.Ginger || saved.Size != 104 || saved.Gap != 1 || saved.Speed != 100 || !saved.NoSleep || !saved.Still || !saved.Muted || !a.paused {
		t.Error("menu did not round trip")
	}
	a.choose(reset)
	if a.settings != cat.Defaults() || !a.choose(quit) {
		t.Error("reset or quit failed")
	}
}

func TestMenuListsEveryAnimal(t *testing.T) {
	a := app{settings: cat.Defaults(), config: ""}
	used := map[int]bool{music: true, toggle: true, nap: true, still: true, reset: true, quit: true, settingsWindow: true}
	for _, g := range a.groups() {
		for i := range g.labels {
			if used[g.base+i] {
				t.Errorf("menu id %d is used twice", g.base+i)
			}
			used[g.base+i] = true
		}
	}
	names := a.groups()[0].labels
	if len(names) != cat.Coats || len(names) != 41 {
		t.Fatalf("menu lists %d animals", len(names))
	}
	for i, name := range names {
		a.choose(coatFirst + i)
		if int(a.settings.Coat) != i || !a.settings.Valid() || a.settings.Coat.Name() != name {
			t.Errorf("menu cannot choose %s", name)
		}
	}
	for coat, want := range map[string]string{"Turtle": "Pause turtle", "Bengal cat": "Pause cat"} {
		a.settings.Coat = cat.Coat(slices.Index(names, coat))
		if a.pauseTitle() != want {
			t.Errorf("%s: %q, want %q", coat, a.pauseTitle(), want)
		}
	}
}

type dummy struct {
	visible      bool
	draws, hides int
}

func (d *dummy) sample() (cat.Sample, bool, error) {
	return cat.Sample{Pointer: image.Pt(400, 400), Scale: 1}, d.visible, nil
}
func (d *dummy) paint(*image.RGBA, image.Point, bool) error { d.draws++; return nil }
func (d *dummy) hide()                                      { d.hides++ }
func (d *dummy) close()                                     {}
func TestVisibility(t *testing.T) {
	a := app{settings: cat.Defaults()}
	o := &dummy{visible: true}
	now := time.Now()
	tick := func() {
		now = now.Add(time.Second / 60)
		if _, err := a.tick(o, now); err != nil {
			t.Fatal(err)
		}
	}
	tick()
	tick()
	a.choose(toggle)
	tick()
	tick()
	a.choose(toggle)
	tick()
	o.visible = false
	tick()
	tick()
	if o.draws != 2 || o.hides != 2 || a.shown {
		t.Fatalf("unexpected visibility: %+v", o)
	}
}

func TestScrollDistance(t *testing.T) {
	for _, c := range []struct {
		delta   float64
		precise bool
		want    float64
	}{{-3, true, 3}, {.5, true, -.5}, {-.1, false, 10}, {2, false, -20}, {0, false, 0}} {
		if got := scrollDistance(c.delta, c.precise); got != c.want {
			t.Errorf("%v %v gave %v, want %v", c.delta, c.precise, got, c.want)
		}
	}
}

// macOS signs a delta by the way the content goes, natural scrolling on or off:
// the setting only decides which way the fingers have to move for that.
func TestScrollFollowsThePage(t *testing.T) {
	for _, natural := range []bool{true, false} {
		for _, fingers := range []float64{-4, 4} { // towards the top of the trackpad, then the bottom
			delta := -fingers // natural: fingers up is negative, and the content goes up
			if !natural {
				delta = fingers
			}
			contentUp := delta < 0
			if got := scrollDistance(delta, true); (got > 0) != contentUp {
				t.Errorf("natural %v fingers %v gave %v", natural, fingers, got)
			}
		}
	}
}

func TestMusicTiming(t *testing.T) {
	if got := (timing{}).performance(2); got != 2 {
		t.Error("no sync file gave", got)
	}
	if got := (timing{Offset: .5, Speed: 2}).performance(4.5); got != 2 {
		t.Error("gave", got)
	}
}

type deck struct{ starts, stops int }

func (d *deck) start()                    { d.starts++ }
func (d *deck) stop()                     { d.stops++ }
func (d *deck) position() (float64, bool) { return 0, false }

func TestMusicGoesWithTheDance(t *testing.T) {
	d := &deck{}
	a := app{settings: cat.Defaults(), music: d}
	for _, song := range []int{0, 1, 1, 0, 2} {
		a.conduct(cat.Scene{Song: song})
	}
	if d.starts != 2 || d.stops != 1 {
		t.Errorf("%d starts and %d stops", d.starts, d.stops)
	}
	a.settings.Muted = true
	a.conduct(cat.Scene{Song: 2})
	a.conduct(cat.Scene{Song: 3})
	if d.starts != 2 || d.stops != 2 {
		t.Errorf("muted: %d starts and %d stops", d.starts, d.stops)
	}
}
