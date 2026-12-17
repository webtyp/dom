//go:build !wasm

package dom

// PrintFile outside the browser does nothing: there is no print dialog.
func PrintFile([]byte, string) {}

// PrintImage outside the browser does nothing: there is no print dialog.
func PrintImage(string) {}

// SupportsInlinePDF outside the browser reports true, so the server draws the desktop layout (an inline PDF frame).
func SupportsInlinePDF() bool { return true }
