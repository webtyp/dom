//go:build !wasm

package dom

// FileURL outside the browser holds no file: it gives "".
func FileURL([]byte, string) string { return "" }

// ReleaseFileURL outside the browser has nothing to free.
func ReleaseFileURL(string) {}
