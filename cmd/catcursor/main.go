// Cat Cursor is a local, click-through pointer companion. Platform files own
// their windows; input samples, preferences and the animation are shared.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"catcursor/internal/cat"
	"catcursor/internal/panel"
)

const title = "Cat Cursor"
const version = "1.2.0"

type overlay interface {
	sample() (cat.Sample, bool, error)
	paint(*image.RGBA, image.Point, bool) error
	hide()
	close()
}

// A stamper can show a placed picture, which costs far less than a new frame.
type stamper interface {
	stamp(cat.Stamp, image.Point) error
}

type app struct {
	settings              cat.Settings
	config                string
	paused, smoke, noTray bool
	start, last           time.Time
	follower              cat.Follower
	renderer              cat.Renderer
	lastScene             cat.Scene
	shown                 bool
	frames                int
	actions               chan int
	editor                panel.Model
	openPanel             bool
	refresh               func()
}

func preferences() (cat.Settings, string) {
	s := cat.Defaults()
	root, err := os.UserConfigDir()
	if err != nil {
		return s, ""
	}
	path := filepath.Join(root, "cat-cursor-desktop", "preferences.json")
	data, err := os.ReadFile(path)
	if err == nil && (json.Unmarshal(data, &s) != nil || !s.Valid()) {
		s = cat.Defaults()
	}
	return s, path
}

func save(s cat.Settings, path string) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	bytes, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "prefs-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(append(bytes, '\n'))
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// loadSprite looks for pictures for the happy cat: in the folder named by
// CAT_CURSOR_SPRITE, then a pose set and then clip frames, each inside a local
// app bundle, beside the program or in local/ under the working directory.
// Without any the cat is drawn.
func loadSprite() {
	dirs := []string{os.Getenv("CAT_CURSOR_SPRITE")}
	for _, set := range [][2]string{{"happy-cat-poses", filepath.Join("local", "360", "poses")}, {"happy-cat", filepath.Join("local", "happy-cat")}} {
		if exe, err := os.Executable(); err == nil {
			dirs = append(dirs, filepath.Join(filepath.Dir(exe), "..", "Resources", set[0]), filepath.Join(filepath.Dir(exe), set[0]))
		}
		dirs = append(dirs, set[1])
	}
	for _, dir := range dirs {
		if _, err := os.Stat(dir); dir == "" || err != nil {
			continue
		}
		s, err := cat.LoadSprite(dir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Skipping", dir+":", err)
			continue
		}
		cat.UseSprite(s)
		return
	}
}

func main() {
	loadSprite()
	s, path := preferences()
	a := &app{settings: s, config: path, actions: make(chan int, 16)}
	flag.BoolVar(&a.smoke, "smoke", false, "run briefly and exit without saving changes")
	if runtime.GOOS == "linux" {
		flag.BoolVar(&a.noTray, "no-tray", false, "run from a Linux terminal without a tray icon")
	}
	flag.BoolVar(&a.openPanel, "settings", false, "open the settings window at launch")
	showVersion := flag.Bool("version", false, "show the version and exit")
	animal := flag.String("animal", "", "black, orange, dog, fox or any other animal in the settings, such as red-panda")
	flag.StringVar(animal, "coat", "", "same as --animal")
	size := flag.String("size", "", "small, medium, large or extra")
	gap := flag.String("gap", "", "close, normal or wide")
	speed := flag.String("speed", "", "slow, quick or instant")
	flag.BoolVar(&a.settings.NoSleep, "no-sleep", s.NoSleep, "stay awake when idle")
	flag.BoolVar(&a.settings.Still, "still", s.Still, "disable animation and follow without delay")
	flag.Parse()
	if *showVersion {
		fmt.Println(title, version)
		return
	}
	pick := func(name, value string, options []string, d int) int {
		if value == "" {
			return d
		}
		for i, v := range options {
			if v == strings.ToLower(value) {
				return i
			}
		}
		fmt.Fprintf(os.Stderr, "Invalid --%s. Choose %s.\n", name, strings.Join(options, ", "))
		os.Exit(2)
		return d
	}
	animals := []string{"black", "orange"}
	for i := len(animals); i < cat.Coats; i++ {
		animals = append(animals, strings.ReplaceAll(strings.ToLower(cat.Coat(i).Name()), " ", "-"))
	}
	a.settings.Coat = cat.Coat(pick("animal", *animal, animals, int(s.Coat)))
	if *size != "" {
		a.settings.Size = cat.Heights[pick("size", *size, []string{"small", "medium", "large", "extra"}, 1)]
	}
	if *gap != "" {
		a.settings.Gap = cat.Gaps[pick("gap", *gap, []string{"close", "normal", "wide"}, 1)]
	}
	if *speed != "" {
		a.settings.Speed = cat.Speeds[pick("speed", *speed, []string{"slow", "quick", "instant"}, 1)]
	}
	if a.smoke {
		a.config = ""
	}
	if err := a.run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		if !a.smoke {
			alert(err.Error())
		}
		os.Exit(1)
	}
	if a.smoke {
		if a.frames == 0 {
			fmt.Fprintln(os.Stderr, "No visible frames were drawn")
			os.Exit(1)
		}
		fmt.Printf("Rendered %d frames and closed.\n", a.frames)
	}
}

var end = errors.New("finished")

// scrollDistance turns a scroll delta from the system into how far the page
// moved down, in points. A trackpad reports points, momentum included. A mouse
// wheel reports lines, sometimes a small part of one for a single notch.
func scrollDistance(delta float64, precise bool) float64 {
	if !precise && delta != 0 {
		delta = math.Copysign(10*math.Max(math.Abs(delta), 1), delta)
	}
	return -delta
}

// tick must run on the thread that owns the native overlay. Hidden cursors,
// locked sessions and pauses must never leave a stray cat on screen.
func (a *app) tick(o overlay, now time.Time) (time.Duration, error) {
	if a.start.IsZero() {
		a.start = now
	}
	if a.smoke && now.Sub(a.start) > 2*time.Second {
		return 0, end
	}
	sample, visible, err := o.sample()
	if err != nil {
		return 0, err
	}
	if !visible || a.paused {
		if a.shown {
			o.hide()
			a.shown = false
		}
		a.follower = cat.Follower{}
		if a.editor.Visible {
			return time.Second / 60, nil
		}
		return 110 * time.Millisecond, nil
	}
	dt := now.Sub(a.last).Seconds()
	a.last = now
	sc := a.follower.Advance(dt, sample, a.settings)
	if !a.shown || sc != a.lastScene {
		redraw := !a.shown || sc.Height != a.lastScene.Height || sc.Pose != a.lastScene.Pose
		if err := a.show(o, sc, sample.Screen, redraw); err != nil {
			return 0, err
		}
		a.frames++
		a.lastScene = sc
		a.shown = true
	}
	if sc.Pose.Action == cat.Sleep {
		return 42 * time.Millisecond, nil
	}
	if cat.Smooth(sc.Pose.Coat) && !a.settings.Still {
		return time.Second / 60, nil
	}
	if sc.Pose.Action == cat.Idle {
		return 22 * time.Millisecond, nil
	}
	return time.Second / 60, nil
}

func (a *app) show(o overlay, sc cat.Scene, screen image.Rectangle, redraw bool) error {
	if st, ok := o.(stamper); ok {
		if s, ok := a.renderer.Stamp(sc.Pose, sc.Height); ok {
			return st.stamp(s, sc.Position(s.Frame, screen))
		}
	}
	fr := a.renderer.Render(sc.Pose, sc.Height)
	return o.paint(fr.Image, sc.Position(fr, screen), redraw)
}
