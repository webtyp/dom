//go:build !wasm

package dom

import "webtyp.com/time"

// AfterFunc runs fn on the interface's thread after ms milliseconds, so fn may read and set signals. On the server
// there is no live interface — a page is drawn once and sent — so fn never runs and the second result is false:
// whatever fn would have undone later (an animation, a message that fades out) the caller resolves at once or leaves
// as it is drawn. Stop the Timer to cancel it.
//
// A timer that touches signals is always this one, never webtyp.com/time.AfterFunc: on the server that one runs fn
// on another goroutine, beside the code drawing with the same signals.
//
//	d.timer, _ = dom.AfterFunc(250, func() { d.leaving.Set("") })
func AfterFunc(ms int, fn func()) (timer time.Timer, willRun bool) {
	return neverFires{}, false
}

// neverFires is the timer of a callback that will never run: there is nothing to stop.
type neverFires struct{}

func (neverFires) Stop() bool { return false }
