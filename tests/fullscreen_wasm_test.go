//go:build wasm

package dom_test

import (
	"testing"
	"webtyp.com/js"

	. "webtyp.com/dom"
)

// Fullscreen(true) asks the browser to fill the screen with the element and Fullscreen(false) gives the screen back;
// OnFullscreen hears every change, also the browser's own exit (Esc), saying whether the element fills the screen.
func TestFullscreen_AsksTheBrowserAndHearsItsAnswer(t *testing.T) {
	var heard []bool
	box := NewElement("div").ID("fs-box").OnFullscreen(func(on bool) { heard = append(heard, on) })
	if err := Render(mountPoint("fs-mount"), box); err != nil {
		t.Fatalf("Render: %v", err)
	}
	ref, ok := box.Ref()
	if !ok {
		t.Fatal("the box is on the page")
	}

	var asked, gaveBack int
	node := js.Global().Get("document").Call("getElementById", "fs-box")
	node.Set("requestFullscreen", js.FuncOf(func(js.Value, []js.Value) any { asked++; return nil }))
	doc := js.Global().Get("document")
	original := doc.Get("exitFullscreen")
	doc.Set("exitFullscreen", js.FuncOf(func(js.Value, []js.Value) any { gaveBack++; return nil }))
	defer doc.Set("exitFullscreen", original)

	ref.Fullscreen(true)
	if asked != 1 {
		t.Fatalf("Fullscreen(true) asks the browser for the element, asked %d times", asked)
	}
	ref.Fullscreen(false)
	if gaveBack != 0 {
		t.Error("Fullscreen(false) with nothing in full screen asks nothing")
	}

	node.Call("dispatchEvent", js.Global().Get("Event").New("fullscreenchange", map[string]any{"bubbles": true}))
	if len(heard) != 1 || heard[0] {
		t.Fatalf("a change with nothing in full screen is heard as off, got %v", heard)
	}
}
