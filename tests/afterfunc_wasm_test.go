//go:build wasm

package dom_test

import (
	"testing"
	gotime "time"

	. "webtyp.com/dom"
)

// In the browser an interface timer runs on the event loop, between two events, and says so; Stop cancels it.
func TestAfterFunc_RunsInTheBrowser(t *testing.T) {
	ran := NewBool(false)
	if _, willRun := AfterFunc(1, func() { ran.Set(true) }); !willRun {
		t.Error("in the browser AfterFunc must report that fn will run")
	}
	cancelled := NewBool(false)
	stopped, _ := AfterFunc(1, func() { cancelled.Set(true) })
	stopped.Stop()
	deadline := gotime.Now().Add(2 * gotime.Second)
	for !ran.Get() && gotime.Now().Before(deadline) {
		gotime.Sleep(5 * gotime.Millisecond)
	}
	if !ran.Get() {
		t.Error("the interface timer never ran in the browser")
	}
	if cancelled.Get() {
		t.Error("a stopped timer still ran")
	}
}
