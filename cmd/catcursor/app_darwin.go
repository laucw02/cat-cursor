package main

import (
	"fmt"
	"image"
	"math"
	"os"
	"runtime"
	"structs"
	"time"
	"unsafe"

	"catcursor/internal/cat"
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// Cocoa owns the original process thread, including every menu callback.
func init()        { runtime.LockOSThread() }
func alert(string) {} // startup diagnostics also go to stderr

type nsPoint struct {
	_    structs.HostLayout
	X, Y float64
}
type nsRect struct {
	_          structs.HostLayout
	X, Y, W, H float64
}
type screen struct {
	rect  nsRect
	scale float64
}
type macOverlay struct {
	editor                           macPanel
	app, panel, view, status, target objc.ID
	items                            map[int]objc.ID
	running, shown                   bool
	scale                            float64
	screens                          []screen
	updated                          time.Time
	scrolled                         float64 // since the last sample
	monitor                          objc.ID
	onScroll                         objc.Block
	prefs                            *app
	layer                            objc.ID // shows stamps
	pictures                         map[*image.RGBA]picture
	framed                           nsRect
	stamped                          bool    // the layer is what shows
	content                          objc.ID // and this is on it
}

// picture is a bitmap made once and shown many times.
type picture struct{ rep, cg objc.ID }

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

var selectors = map[string]objc.SEL{}

func sel(name string) objc.SEL {
	s, ok := selectors[name]
	if !ok {
		s = objc.RegisterName(name)
		selectors[name] = s
	}
	return s
}
func send(to objc.ID, name string, args ...any) objc.ID { return to.Send(sel(name), args...) }
func str(s string) objc.ID                              { return send(class("NSString"), "stringWithUTF8String:", s+"\x00") }
func alloc(name string) objc.ID                         { return send(class(name), "alloc") }

// NSBitmapImageRep allocates its own storage. Nothing in AppKit retains a
// pointer to the mutable Go surface when the next frame starts.
func bitmap(img *image.RGBA) objc.ID {
	rep := send(alloc("NSBitmapImageRep"),
		"initWithBitmapDataPlanes:pixelsWide:pixelsHigh:bitsPerSample:samplesPerPixel:hasAlpha:isPlanar:colorSpaceName:bytesPerRow:bitsPerPixel:",
		uintptr(0), img.Rect.Dx(), img.Rect.Dy(), 8, 4, true, false, str("NSDeviceRGBColorSpace"), img.Stride, 32)
	if rep == 0 {
		return 0
	}
	data := objc.Send[*byte](rep, sel("bitmapData"))
	if data == nil {
		send(rep, "release")
		return 0
	}
	copy(unsafe.Slice(data, len(img.Pix)), img.Pix)
	return rep
}

func nativeImage(img *image.RGBA, points float64) objc.ID {
	rep := bitmap(img)
	if rep == 0 {
		return 0
	}
	defer send(rep, "release")
	size := nsPoint{X: points, Y: points * float64(img.Rect.Dy()) / float64(img.Rect.Dx())}
	send(rep, "setSize:", size)
	im := send(alloc("NSImage"), "initWithSize:", size)
	send(im, "addRepresentation:", rep)
	return im
}

// watchScroll listens for copies of the scroll events other apps receive. A
// global monitor cannot change or hold them, and unlike keys they need no
// Accessibility or Input Monitoring permission.
func (w *macOverlay) watchScroll() {
	const scrollWheel = 1 << 22 // NSEventMaskScrollWheel
	w.onScroll = objc.NewBlock(func(_ objc.Block, ev objc.ID) {
		w.scrolled += scrollDistance(objc.Send[float64](ev, sel("scrollingDeltaY")),
			objc.Send[bool](ev, sel("hasPreciseScrollingDeltas")))
	})
	w.monitor = send(class("NSEvent"), "addGlobalMonitorForEventsMatchingMask:handler:", uint64(scrollWheel), w.onScroll)
}

func (w *macOverlay) updateMenu() {
	state := func(id int, yes bool) {
		value := 0
		if yes {
			value = 1
		}
		send(w.items[id], "setState:", value)
	}
	a := w.prefs
	send(w.items[toggle], "setTitle:", str(a.pauseTitle()))
	for _, g := range a.groups() {
		for i := range g.labels {
			state(g.base+i, i == g.selected)
		}
	}
	for _, o := range a.options() {
		state(o.id, o.checked)
	}
	icon := nativeImage(cat.Icon(a.settings.Coat, 64), 19)
	if icon != 0 {
		send(send(w.status, "button"), "setImage:", icon)
		send(icon, "release")
	} else {
		send(send(w.status, "button"), "setTitle:", str(title))
	}
}

func (w *macOverlay) menu() error {
	w.items = make(map[int]objc.ID)
	action := sel("catMenuAction:")
	controller, err := objc.RegisterClass("CatCursorTrayDelegate", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: action, Fn: func(_ objc.ID, _ objc.SEL, sender objc.ID) {
			id := int(send(sender, "tag"))
			if w.prefs.choose(id) {
				w.running = false
				return
			}
			if id == toggle {
				w.updateMenu()
			}
		}},
	})
	if err != nil {
		return err
	}
	w.target = send(objc.ID(controller), "new")
	w.status = send(send(class("NSStatusBar"), "systemStatusBar"), "statusItemWithLength:", -1.0)
	send(w.status, "retain")
	send(send(w.status, "button"), "setToolTip:", str(title))
	menu := send(alloc("NSMenu"), "initWithTitle:", str(title))
	defer send(menu, "release")
	add := func(parent objc.ID, id int, name string) objc.ID {
		item := send(alloc("NSMenuItem"), "initWithTitle:action:keyEquivalent:", str(name), action, str(""))
		send(item, "setTarget:", w.target)
		send(item, "setTag:", id)
		send(parent, "addItem:", item)
		send(item, "release")
		if id != 0 {
			w.items[id] = item
		}
		return item
	}
	sep := func() { send(menu, "addItem:", send(class("NSMenuItem"), "separatorItem")) }
	add(menu, settingsWindow, "Settings…")
	add(menu, toggle, w.prefs.pauseTitle())
	sep()
	for _, g := range w.prefs.groups() {
		row := add(menu, 0, g.title)
		sub := send(alloc("NSMenu"), "initWithTitle:", str(g.title))
		for i, label := range g.labels {
			add(sub, g.base+i, label)
		}
		send(row, "setSubmenu:", sub)
		send(sub, "release")
	}
	for _, o := range w.prefs.options() {
		add(menu, o.id, o.label)
	}
	sep()
	add(menu, reset, "Reset preferences")
	send(add(menu, quit, "Quit "+title), "setKeyEquivalent:", str("q"))
	w.updateMenu()
	send(w.status, "setMenu:", menu)
	return nil
}

func (a *app) run() error {
	_, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return err
	}
	pool := send(class("NSAutoreleasePool"), "new")
	defer send(pool, "drain")
	w := &macOverlay{app: send(class("NSApplication"), "sharedApplication"), running: true, prefs: a}
	send(w.app, "setActivationPolicy:", 1) // NSApplicationActivationPolicyAccessory
	send(w.app, "finishLaunching")
	frame := nsRect{W: 1, H: 1}
	w.panel = send(alloc("NSPanel"), "initWithContentRect:styleMask:backing:defer:", frame, 1<<7, 2, false)
	if w.panel == 0 {
		return fmt.Errorf("cannot create the non-activating panel")
	}
	defer w.close()
	send(w.panel, "setReleasedWhenClosed:", false)
	send(w.panel, "setOpaque:", false)
	send(w.panel, "setBackgroundColor:", send(class("NSColor"), "clearColor"))
	send(w.panel, "setHasShadow:", false)
	send(w.panel, "setIgnoresMouseEvents:", true)
	send(w.panel, "setHidesOnDeactivate:", false)
	send(w.panel, "setLevel:", 25)
	// All Spaces, stationary, omitted from cycling, full-screen auxiliary.
	send(w.panel, "setCollectionBehavior:", 1|16|64|256)
	w.view = send(alloc("NSImageView"), "initWithFrame:", frame)
	send(w.view, "setImageScaling:", 1)
	send(w.view, "setWantsLayer:", true)
	send(w.panel, "setContentView:", w.view)
	send(w.view, "release")
	w.layer = send(class("CALayer"), "layer")
	send(send(w.view, "layer"), "addSublayer:", w.layer)
	if err := w.menu(); err != nil {
		return err
	}
	a.refresh = w.updateMenu
	if file, sync := findMusic(); file != "" {
		// A file that begins before the clip is played from the clip's start.
		if p, err := newPlayer(file, max(0, sync.Offset)); err != nil {
			fmt.Fprintln(os.Stderr, "Dancing in silence:", err)
		} else {
			a.music, a.timing = p, sync
			defer p.close()
		}
	}
	w.watchScroll()

	// Drive AppKit on its main thread. Each frame gets a short-lived pool.
	mode := str("kCFRunLoopDefaultMode")
	for w.running {
		local := send(class("NSAutoreleasePool"), "new")
		start := time.Now()
		delay, err := a.tick(w, start)
		if err != nil {
			send(local, "drain")
			if err == end {
				return nil
			}
			return err
		}
		send(w.app, "updateWindows")
		until := send(class("NSDate"), "dateWithTimeIntervalSinceNow:", max(.001, (delay-time.Since(start)).Seconds()))
		for w.running && time.Since(start) < delay {
			ev := send(w.app, "nextEventMatchingMask:untilDate:inMode:dequeue:", ^uintptr(0), until, mode, true)
			if ev == 0 {
				break
			}
			if !w.editor.event(w, ev) {
				send(w.app, "sendEvent:", ev)
			}
		}
		send(local, "drain")
	}
	return nil
}

func (w *macOverlay) sample() (cat.Sample, bool, error) {
	// Taken every time, so that nothing builds up while the cat is hidden.
	scrolled := w.scrolled
	w.scrolled = 0
	if time.Since(w.updated) > time.Second {
		screens := send(class("NSScreen"), "screens")
		w.screens = w.screens[:0]
		n := int(send(screens, "count"))
		for i := 0; i < n; i++ {
			screenID := send(screens, "objectAtIndex:", i)
			rect := objc.Send[nsRect](screenID, sel("frame"))
			scale := objc.Send[float64](screenID, sel("backingScaleFactor"))
			w.screens = append(w.screens, screen{rect, scale})
		}
		w.updated = time.Now()
	}
	evt := class("NSEvent")
	p := objc.Send[nsPoint](evt, sel("mouseLocation"))
	for _, s := range w.screens {
		r := s.rect
		if p.X < r.X || p.X >= r.X+r.W || p.Y <= r.Y || p.Y > r.Y+r.H {
			continue
		}
		w.scale = s.scale
		px := func(v float64) int { return int(math.Round(v * s.scale)) }
		m := cat.Sample{
			Pointer: image.Pt(px(p.X), px(-p.Y)), Scale: s.scale,
			Screen:  image.Rect(px(r.X), px(-r.Y-r.H), px(r.X+r.W), px(-r.Y)),
			Buttons: uint8(send(evt, "pressedMouseButtons")) & 7,
			Scroll:  scrolled,
			Option:  uint(send(evt, "modifierFlags"))&(1<<19) != 0,
		}
		inside, err := w.editor.update(w, m, p)
		return m, !inside, err
	}
	return cat.Sample{}, false, nil
}

// canvas is the window for a surface of the given pixels at top.
func (w *macOverlay) canvas(size, top image.Point) nsRect {
	width, height := float64(size.X)/w.scale, float64(size.Y)/w.scale
	return nsRect{X: float64(top.X) / w.scale, Y: -float64(top.Y)/w.scale - height, W: width, H: height}
}

func (w *macOverlay) move(frame nsRect) {
	switch {
	case !w.shown || frame.W != w.framed.W || frame.H != w.framed.H:
		send(w.panel, "setFrame:display:", frame, true)
	case frame != w.framed: // only moved, which is much cheaper
		send(w.panel, "setFrameOrigin:", nsPoint{X: frame.X, Y: frame.Y})
	}
	w.framed = frame
	if !w.shown {
		send(w.panel, "orderFrontRegardless")
		w.shown = true
	}
}

// layered changes the layer at once, without Core Animation easing it over.
func layered(change func()) {
	tx := class("CATransaction")
	send(tx, "begin")
	send(tx, "setDisableActions:", true)
	change()
	send(tx, "commit")
}

func (w *macOverlay) paint(img *image.RGBA, top image.Point, redraw bool) error {
	frame := w.canvas(img.Rect.Size(), top)
	if redraw {
		im := nativeImage(img, frame.W)
		if im == 0 {
			return fmt.Errorf("cannot create a cursor bitmap")
		}
		layered(func() { send(w.layer, "setHidden:", true) })
		w.stamped = false
		send(w.view, "setImage:", im)
		send(im, "release")
	}
	w.move(frame)
	return nil
}

func (w *macOverlay) stamp(s cat.Stamp, top image.Point) error {
	p, ok := w.pictures[s.Image]
	if !ok {
		// A new size or set of pictures makes all new ones; drop the old.
		if len(w.pictures) >= 256 {
			w.forget()
		}
		if p.rep = bitmap(s.Image); p.rep == 0 {
			return fmt.Errorf("cannot create a cursor bitmap")
		}
		p.cg = send(p.rep, "CGImage")
		if w.pictures == nil {
			w.pictures = map[*image.RGBA]picture{}
		}
		w.pictures[s.Image] = p
	}
	frame := w.canvas(s.Frame.Image.Rect.Size(), top)
	w.move(frame)
	if !w.stamped {
		send(w.view, "setImage:", objc.ID(0))
	}
	layered(func() {
		if !w.stamped {
			send(w.layer, "setHidden:", false)
		}
		if !w.stamped || w.content != p.cg {
			send(w.layer, "setContents:", p.cg)
			w.stamped, w.content = true, p.cg
		}
		send(w.layer, "setFrame:", nsRect{X: s.X / w.scale, Y: frame.H - (s.Y+s.H)/w.scale, W: s.W / w.scale, H: s.H / w.scale})
	})
	return nil
}

func (w *macOverlay) forget() {
	for _, p := range w.pictures {
		send(p.rep, "release")
	}
	clear(w.pictures)
	w.content = 0
}
func (w *macOverlay) hide() { send(w.panel, "orderOut:", objc.ID(0)); w.shown = false }
func (w *macOverlay) close() {
	w.editor.close()
	w.hide()
	if w.monitor != 0 {
		send(class("NSEvent"), "removeMonitor:", w.monitor)
		w.onScroll.Release()
	}
	if w.status != 0 {
		send(send(class("NSStatusBar"), "systemStatusBar"), "removeStatusItem:", w.status)
		send(w.status, "release")
	}
	w.forget()
	send(w.target, "release")
	send(w.panel, "close")
	send(w.panel, "release")
}
