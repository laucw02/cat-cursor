package main

import (
	"errors"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	musicVolume = .5
	musicFade   = .35 // seconds
)

// macPlayer is an AVAudioPlayer. It follows the system volume and output.
type macPlayer struct {
	av   objc.ID
	lead float64 // where in the file the dance starts
	on   bool
}

func newPlayer(file string, lead float64) (*macPlayer, error) {
	if _, err := purego.Dlopen("/System/Library/Frameworks/AVFoundation.framework/AVFoundation", purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
		return nil, err
	}
	url := send(class("NSURL"), "fileURLWithPath:", str(file))
	av := send(alloc("AVAudioPlayer"), "initWithContentsOfURL:error:", url, objc.ID(0))
	if av == 0 {
		return nil, errors.New("cannot play " + file)
	}
	send(av, "prepareToPlay")
	return &macPlayer{av: av, lead: lead}, nil
}

// cancel forgets a pause still waiting on an earlier fade.
func (p *macPlayer) cancel() {
	send(class("NSObject"), "cancelPreviousPerformRequestsWithTarget:", p.av)
}

func (p *macPlayer) start() {
	p.cancel()
	send(p.av, "stop")
	send(p.av, "setCurrentTime:", p.lead)
	send(p.av, "setVolume:", float32(musicVolume))
	send(p.av, "play")
	p.on = true
}

func (p *macPlayer) position() (float64, bool) {
	if !p.on || !objc.Send[bool](p.av, sel("isPlaying")) {
		return 0, false
	}
	return objc.Send[float64](p.av, sel("currentTime")), true
}

// stop fades the sound away and pauses once it is silent.
func (p *macPlayer) stop() {
	if !p.on {
		return
	}
	p.on = false
	send(p.av, "setVolume:fadeDuration:", float32(0), float64(musicFade))
	send(p.av, "performSelector:withObject:afterDelay:", sel("pause"), objc.ID(0), float64(musicFade))
}

func (p *macPlayer) close() {
	p.cancel()
	send(p.av, "stop")
	send(p.av, "release")
}
