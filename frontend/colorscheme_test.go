package frontend_test

import (
	"testing"

	"webtyp.com/dom"
	. "webtyp.com/dom/frontend"
)

// TestDarkSchemeActive_FollowsResolvedScheme drives the scheme the way a
// stylesheet would (color-scheme on <html>) and checks the effective value is
// what comes back — not the OS preference, which a page can override.
func TestDarkSchemeActive_FollowsResolvedScheme(t *testing.T) {
	if !SupportsLightDark() {
		t.Skip("browser cannot resolve light-dark(); the page is permanently light")
	}
	defer dom.SetDocumentAttr("style", "")

	dom.SetDocumentAttr("style", "color-scheme: light")
	if DarkSchemeActive() {
		t.Error("color-scheme: light must read as not dark")
	}

	dom.SetDocumentAttr("style", "color-scheme: dark")
	if !DarkSchemeActive() {
		t.Error("color-scheme: dark must read as dark")
	}
}
