//go:build !wasm

package dom

// SupportsLightDark reports true outside a browser page: the server draws the full control, and the browser's own
// probe decides once the page runs.
func SupportsLightDark() bool { return true }

// DarkSchemeActive reports false outside a browser page.
func DarkSchemeActive() bool { return false }
