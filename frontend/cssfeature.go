// Package frontend is the browser-only side of webtyp.com/dom: questions only a page can answer.
package frontend

import "syscall/js"

// supportsLightDarkCache memoizes SupportsLightDark: the probe is a real DOM
// read, not a syntax query, so it is worth paying once per page load and
// never again — see the function's own doc comment for why it cannot be a
// cheaper CSS.supports()/@supports check instead.
var supportsLightDarkCache *bool

// SupportsLightDark reports whether the browser can actually RESOLVE the CSS
// light-dark() color function — not merely parse it.
//
// This is deliberately a BEHAVIORAL probe: it applies
// "light-dark(rgb(1,2,3), rgb(4,5,6))" to a real, briefly-attached element
// and reads the resolved backgroundColor back, rather than asking
// CSS.supports('color', 'light-dark(red, blue)') (the JS equivalent of
// @supports). Both of those report whether the browser recognizes the
// SYNTAX; Safari 17.4 is a confirmed case of a browser that recognizes
// light-dark() but does not correctly resolve it — a syntax-only check
// would report "supported" on exactly the browser this function exists to
// catch. See webtyp.com/css's Token.EnhancedVar doc comment for
// the wider legacy-fallback investigation this came out of; a browser this
// reports false for is the same population that relies on that fallback,
// which is why this exists — a component whose only effect is toggling
// light-dark()-driven color (webtyp.com/components/themetoggle)
// has nothing to do on such a browser and should not render a control that
// looks broken when pressed.
//
// color-mix() needs no equivalent probe: every engine shipped it before
// light-dark() (Safari 16.2 vs 17.5; Chrome 111 vs 123; Firefox 113 vs
// 120), so a browser this reports true for already has it.
func SupportsLightDark() bool {
	if supportsLightDarkCache != nil {
		return *supportsLightDarkCache
	}

	computed := resolveLightDarkProbe()
	supported := computed == lightProbe || computed == darkProbe
	supportsLightDarkCache = &supported
	return supported
}

// DarkSchemeActive reports whether the page is painting its dark scheme right
// now — the scheme the browser RESOLVED, not the OS preference: a stylesheet
// can pin it (css.DefaultLight), and a toggle can flip it with data-theme.
// Not cached, because that toggle changes the answer.
//
// A browser that cannot resolve light-dark() is permanently light (the css
// fallback), so it reports false.
func DarkSchemeActive() bool {
	if !SupportsLightDark() {
		return false
	}
	return resolveLightDarkProbe() == darkProbe
}

// lightProbe and darkProbe are the two halves of the probe's light-dark():
// arbitrary colors no stylesheet would use, so the read-back is unambiguous.
const (
	lightProbe = "rgb(1, 2, 3)"
	darkProbe  = "rgb(4, 5, 6)"
)

// resolveLightDarkProbe applies light-dark(lightProbe, darkProbe) to a
// briefly attached element and returns the color the browser resolved.
func resolveLightDarkProbe() string {
	document := js.Global().Get("document")
	probe := document.Call("createElement", "div")
	probe.Get("style").Set("cssText", "position:absolute;left:-9999px;background-color:light-dark("+lightProbe+", "+darkProbe+");")

	body := document.Get("body")
	body.Call("appendChild", probe)
	computed := js.Global().Call("getComputedStyle", probe).Get("backgroundColor").String()
	body.Call("removeChild", probe)
	return computed
}
