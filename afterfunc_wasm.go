//go:build wasm

package dom

import "webtyp.com/time"

// AfterFunc runs fn on the interface's thread after ms milliseconds, so fn may read and set signals: the browser's
// event loop runs it between two events, never beside a render. The second result reports whether fn will ever run
// — always true in the browser. Stop the Timer to cancel it.
//
// A timer that touches signals is always this one, never webtyp.com/time.AfterFunc: on the server that one runs fn
// on another goroutine, beside the code drawing with the same signals.
//
//	d.timer, _ = dom.AfterFunc(250, func() { d.leaving.Set("") })
func AfterFunc(ms int, fn func()) (timer time.Timer, willRun bool) {
	return time.AfterFunc(ms, fn), true
}
