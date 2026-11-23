//go:build !wasm

package dom_test

import (
	"testing"
	gotime "time"

	. "webtyp.com/dom"
)

// On the server there is no live interface: a page is drawn once. An interface timer never runs there, so it can
// never set a signal from another goroutine while the page is drawn, and it says so to its caller.
func TestAfterFunc_NeverRunsOnTheServerAndSaysSo(t *testing.T) {
	ran := NewBool(false)
	timer, willRun := AfterFunc(1, func() { ran.Set(true) })
	if willRun {
		t.Error("on the server AfterFunc must report that fn will not run")
	}
	gotime.Sleep(20 * gotime.Millisecond)
	if ran.Get() {
		t.Error("an interface timer ran on the server")
	}
	if timer.Stop() {
		t.Error("a timer that never runs has nothing to stop")
	}
}
