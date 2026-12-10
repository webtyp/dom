//go:build !wasm

package dom

// SupportsLightDark reports false outside a browser page.
func SupportsLightDark() bool { return false }

// DarkSchemeActive reports false outside a browser page.
func DarkSchemeActive() bool { return false }
