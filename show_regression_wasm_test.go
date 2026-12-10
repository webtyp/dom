//go:build wasm

package dom

import (
	"testing"
)

func TestShowSecondToggleSharedContent(t *testing.T) {
	cond := NewBool(false)
	msg := NewString("Delete laptop?")

	s := Show(cond, func() *Element {
		return NewElement("div").ID("shared-body").
			Child(NewElement("span").ID("shared-msg").BindText(msg))
	})
	Render("app", s)

	// Hidden at start: unmounted.
	if _, ok := Get("shared-msg"); ok {
		t.Fatal("content must NOT be mounted while false")
	}

	// Two full open/close cycles — must not panic and must mount/unmount cleanly.
	for i := 0; i < 2; i++ {
		cond.Set(true)
		if _, ok := Get("shared-msg"); !ok {
			t.Fatalf("cycle %d: expected mounted after Set(true)", i)
		}
		cond.Set(false)
		if _, ok := Get("shared-msg"); ok {
			t.Fatalf("cycle %d: expected unmounted after Set(false)", i)
		}
	}
	cond.Set(true)
	msgRef, ok := Get("shared-msg")
	if !ok {
		t.Fatal("expected mounted on final show")
	}

	msg.Set("Delete desktop?")
	if got := msgRef.(*elementWasm).val.Get("textContent").String(); got != "Delete desktop?" {
		t.Errorf("binding stale after update: %q", got)
	}
}

// liveCamera stands for a component that holds something until it leaves the screen (a camera, a timer): Init takes
// it, the cleanup gives it back.
type liveCamera struct {
	Element
	inits, cleanups int
}

func (c *liveCamera) Init(ctx Ctx) {
	c.inits++
	ctx.OnCleanup(func() { c.cleanups++ })
}
func (c *liveCamera) Render() *Element { return NewElement("video") }

// A component nested inside what Show hides leaves the screen with it: its cleanup runs (the camera light turns
// off), and shown again it is initialised again (the camera is asked for again).
func TestShow_HidingANestedComponentRunsItsCleanupAndShowingItInitsItAgain(t *testing.T) {
	cond := NewBool(true)
	cam := &liveCamera{}
	Render("app", NewElement("div").Child(Show(cond, func() *Element {
		return NewElement("div").Child(cam)
	})))
	if cam.inits != 1 {
		t.Fatalf("inits after the first show = %d, want 1", cam.inits)
	}
	cond.Set(false)
	if cam.cleanups != 1 {
		t.Fatalf("cleanups after hiding = %d, want 1: the component never learns it left the screen", cam.cleanups)
	}
	cond.Set(true)
	if cam.inits != 2 {
		t.Fatalf("inits after showing again = %d, want 2", cam.inits)
	}
}

// The same when the component first appears by a change, not in the first render: the camera opens on a tap.
func TestShow_ANestedComponentShownLaterCleansUpWhenHidden(t *testing.T) {
	cond := NewBool(false)
	cam := &liveCamera{}
	Render("app", NewElement("div").Child(Show(cond, func() *Element {
		return NewElement("div").Child(cam)
	})))
	cond.Set(true)
	if cam.inits != 1 {
		t.Fatalf("inits after showing = %d, want 1", cam.inits)
	}
	cond.Set(false)
	if cam.cleanups != 1 {
		t.Fatalf("cleanups after hiding = %d, want 1", cam.cleanups)
	}
	cond.Set(true)
	if cam.inits != 2 {
		t.Fatalf("inits after showing again = %d, want 2", cam.inits)
	}
}
