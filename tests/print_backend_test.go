//go:build !wasm

package dom_test

import (
	"testing"

	"webtyp.com/dom"
)

// Outside the browser there is no file to show and no print dialog: FileURL gives "", the rest does nothing,
// and the server draws the desktop layout (an inline PDF frame).
func TestBackend_FilesAndPrintingAreNoops(t *testing.T) {
	if got := dom.FileURL([]byte("%PDF-1.7"), "application/pdf"); got != "" {
		t.Fatalf("FileURL outside the browser = %q, want \"\"", got)
	}
	dom.ReleaseFileURL("")
	dom.PrintFile([]byte("%PDF-1.7"), "application/pdf")
	dom.PrintImage("/photo.jpg")
	if !dom.SupportsInlinePDF() {
		t.Fatal("SupportsInlinePDF outside the browser = false, want true")
	}
	if !dom.SupportsLightDark() {
		t.Fatal("SupportsLightDark outside the browser = false, want true (the server draws the theme toggle)")
	}
}
