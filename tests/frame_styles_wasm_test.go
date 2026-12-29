//go:build wasm

package dom_test

import (
	"testing"
	"webtyp.com/js"

	. "webtyp.com/dom"
)

// The document's CSS is applied through one adopted stylesheet, the way a strict
// CSP lets it through; applying again replaces it instead of adding a second one.
func TestFitFrame_AdoptsTheFrameStyleOnce(t *testing.T) {
	frame := NewElement("iframe").ID("fr-styles")
	if err := Render(mountPoint("fr-mount"), frame); err != nil {
		t.Fatalf("Render: %v", err)
	}
	ref, ok := frame.Ref()
	if !ok {
		t.Fatal("the frame is on the page")
	}
	node := js.Global().Get("document").Call("getElementById", "fr-styles")
	doc := node.Get("contentDocument")
	ref.FitFrame("body{color:rgb(1, 2, 3)}")
	ref.FitFrame("body{color:rgb(1, 2, 3)}")

	sheets := doc.Get("adoptedStyleSheets")
	if sheets.Length() != 1 {
		t.Fatalf("want 1 adopted stylesheet, got %d", sheets.Length())
	}
	if got := sheets.Index(0).Get("cssRules").Index(0).Get("selectorText").String(); got != "body" {
		t.Fatalf("adopted rule selector = %q, want body", got)
	}
}

func TestFitFrame_MakesTheFrameAsTallAsItsDocument(t *testing.T) {
	frame := NewElement("iframe").ID("fr-tall")
	if err := Render(mountPoint("fr-tall-mount"), frame); err != nil {
		t.Fatalf("Render: %v", err)
	}
	ref, _ := frame.Ref()
	node := js.Global().Get("document").Call("getElementById", "fr-tall")
	ref.FitFrame("html,body{margin:0}body{height:640px}")

	if got := node.Get("style").Get("height").String(); got != "640px" {
		t.Fatalf("frame height = %q, want 640px: the whole document shows, the container scrolls", got)
	}
}

// PrintFrame asks the frame's own window to print, once.
func TestPrintFrame_PrintsTheFrameOnce(t *testing.T) {
	frame := NewElement("iframe").ID("fr-print")
	if err := Render(mountPoint("fr-print-mount"), frame); err != nil {
		t.Fatalf("Render: %v", err)
	}
	ref, _ := frame.Ref()
	node := js.Global().Get("document").Call("getElementById", "fr-print")
	printed := 0
	node.Get("contentWindow").Set("print", js.FuncOf(func(js.Value, []js.Value) any { printed++; return nil }))

	ref.PrintFrame()

	if printed != 1 {
		t.Fatalf("print called %d times, want 1", printed)
	}
}

// On an element that is not a frame both calls do nothing.
func TestFitFrame_IgnoresAnElementThatIsNotAFrame(t *testing.T) {
	box := NewElement("div").ID("fr-not")
	if err := Render(mountPoint("fr-not-mount"), box); err != nil {
		t.Fatalf("Render: %v", err)
	}
	ref, _ := box.Ref()
	ref.FitFrame("p{margin:0}")
	ref.PrintFrame()
}
