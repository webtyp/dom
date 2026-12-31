package dom

// Reference represents a reference to a DOM node. It provides methods for reading and interaction.
type Reference interface {
	// --- Attributes ---

	// GetAttr retrieves an attribute value.
	GetAttr(key string) string

	// --- Forms ---

	// Value returns the current value of an input/textarea/select.
	Value() string

	// SetValue sets element.value (inputs, textarea, select).
	SetValue(value string)

	// SetAttr calls element.setAttribute(key, value).
	// Use empty string for boolean attributes (e.g., SetAttr("disabled", "")).
	SetAttr(key, value string)

	// RemoveAttr calls element.removeAttribute(key).
	RemoveAttr(key string)

	// SetText sets element.textContent.
	// Safe for plain text — does not parse HTML.
	SetText(text string)

	// --- Checkboxes ---

	// Checked returns the current checked state of a checkbox or radio button.
	Checked() bool

	// --- Events ---

	// OnClick registers a click handler on the live node.
	OnClick(handler func(event Event))

	// OnChange registers a change handler on the live node.
	OnChange(handler func(event Event))

	// OnInput registers an input handler on the live node.
	OnInput(handler func(event Event))

	// OnBlur registers a blur handler on the live node.
	OnBlur(handler func(event Event))

	// OnSubmit registers a submit handler on the live node.
	OnSubmit(handler func(event Event))

	// OnToggle registers a toggle handler on the live node.
	OnToggle(handler func(event Event))

	// OnMouseEnter registers a mouseenter handler on the live node.
	OnMouseEnter(handler func(event Event))

	// OnMouseLeave registers a mouseleave handler on the live node.
	OnMouseLeave(handler func(event Event))

	// OnMouseDown registers a mousedown handler on the live node.
	OnMouseDown(handler func(event Event))

	// OnMouseUp registers a mouseup handler on the live node.
	OnMouseUp(handler func(event Event))

	// OnPointerDown registers a pointerdown handler on the live node.
	OnPointerDown(handler func(event Event))

	// OnPointerUp registers a pointerup handler on the live node.
	OnPointerUp(handler func(event Event))

	// OnPointerEnter registers a pointerenter handler on the live node.
	OnPointerEnter(handler func(event Event))

	// OnPointerLeave registers a pointerleave handler on the live node.
	OnPointerLeave(handler func(event Event))

	// OnPointerMove registers a pointermove handler on the live node.
	OnPointerMove(handler func(event Event))

	// OnTouchStart registers a touchstart handler on the live node.
	OnTouchStart(handler func(event Event))

	// OnTouchMove registers a touchmove handler on the live node.
	OnTouchMove(handler func(event Event))

	// OnTouchEnd registers a touchend handler on the live node.
	OnTouchEnd(handler func(event Event))

	// OnFocusIn registers a focusin handler on the live node.
	OnFocusIn(handler func(event Event))

	// OnFocusOut registers a focusout handler on the live node.
	OnFocusOut(handler func(event Event))

	// OnKeyDown registers a keydown handler on the live node. The handler
	// receives a KeyEvent, narrowed by the event, so the pressed key reads
	// as a typed Key.
	OnKeyDown(handler func(event KeyEvent))

	// OnWheel registers a non-passive wheel handler on the live node so callers
	// can step controls with the mouse wheel and call PreventDefault().
	OnWheel(handler func(event WheelEvent))

	// Focus sets focus to the element.
	Focus()

	// SelectAll selects the entire text inside an <input> or <textarea>, so the
	// next keystroke replaces the current value without backspacing. No-op on
	// elements without a select() method.
	SelectAll()

	// ScrollIntoView smooth-scrolls the element into view (e.g. to jump a
	// horizontal scroll-snap container to a different panel programmatically —
	// the browser resolves the final resting position against any
	// scroll-snap-align on this element and its container).
	ScrollIntoView()

	// ScrollIntoViewInstant jumps the element into view with no animation —
	// e.g. a circular scroll-snap strip wrapping from its last panel back to
	// its first, where a smooth scroll would visibly travel across every
	// panel in between in the wrong apparent direction. Every other
	// navigation should keep using ScrollIntoView; reach for this one only
	// at the wrap boundary.
	ScrollIntoViewInstant()

	// ScrollToTop scrolls until the element starts at the top of its scroller, below any scroll-margin it declares.
	// It moves the vertical axis only. ScrollIntoView stops as soon as any edge shows, so an element taller than its
	// scroller can end with its beginning out of sight: use this one to take the person to where the element starts.
	ScrollToTop()

	// Fullscreen fills the screen with the element (true) or gives the screen
	// back (false). The browser answers later, and leaves full screen on Esc
	// by itself: Element.OnFullscreen hears both.
	Fullscreen(on bool)

	// FitFrame styles an <iframe>'s document with css through CSSOM, the only way a strict
	// Content-Security-Policy (style-src 'self') lets a blob: or srcdoc document be styled, then makes
	// the frame as tall as that document, so it shows whole and its container scrolls instead. The
	// document itself carries no <style>: the browser would report each one as a violation. Call it
	// each time the frame loads (Element.OnLoad). Calling it again replaces, never adds. It does
	// nothing on an element that is not an <iframe> or whose document is not readable.
	FitFrame(css string)

	// PrintFrame opens the browser's print dialog
	// for what the <iframe> shows. It does nothing on an element that is not an <iframe>.
	PrintFrame()

	// Modal shows the element, a <dialog>, above the whole page (true) — the
	// browser's top layer: no card, scroll fade, transform or z-index of the
	// page can clip or cover it, and the rest of the page takes no clicks or
	// focus while it is open — or closes it (false). The browser also closes
	// it on Esc: Element.OnModalClosed hears every close.
	Modal(on bool)

	// ScrollsX reports whether the element can actually scroll along the inline
	// axis — its content is wider than its box.
	//
	// It exists because ScrollIntoView walks EVERY scrollable ancestor, not just
	// the one the caller had in mind. A component that drives a horizontal strip
	// on narrow screens and lays the same panels out side by side on wide ones
	// has to know which it is looking at: on the wide layout the nearest
	// scroller is somebody else's, and scrolling it moves the whole application.
	ScrollsX() bool
}
