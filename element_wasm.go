//go:build wasm

package dom

import (
	"strconv"
	"webtyp.com/js"
)

// elementWasm is the WASM implementation of the Reference interface.
type elementWasm struct {
	val js.Value
	dom *domWasm
	id  string
}

// GetAttr retrieves an attribute value.
func (e *elementWasm) GetAttr(key string) string {
	return e.val.Call("getAttribute", key).String()
}

// Value returns the current value of an input/textarea/select.
func (e *elementWasm) Value() string {
	return e.val.Get("value").String()
}

// SetValue sets element.value.
func (e *elementWasm) SetValue(value string) {
	e.val.Set("value", value)
}

// SetAttr calls element.setAttribute.
func (e *elementWasm) SetAttr(key, value string) {
	e.val.Call("setAttribute", key, value)
}

// RemoveAttr calls element.removeAttribute.
func (e *elementWasm) RemoveAttr(key string) {
	e.val.Call("removeAttribute", key)
}

// SetText sets element.textContent.
func (e *elementWasm) SetText(text string) {
	e.val.Set("textContent", text)
}

// Checked returns current checked state.
func (e *elementWasm) Checked() bool {
	return e.val.Get("checked").Bool()
}

// on registers a handler for the literal event type. Unexported: the engine
// dispatches stored handler names through it, and every other caller uses a
// typed On* method — the type is never a free string outside this file.
func (e *elementWasm) on(eventType string, handler func(event Event)) {
	eventKey := e.id + "::" + eventType
	target := e.val
	node := e.val
	outside := eventType == pressOutside
	if outside {
		// A press outside is heard on the document, where every press arrives; the node only decides whether it was inside.
		// The key gets its own id so it never collides with this node's own pointerdown handler.
		eventType = "pointerdown"
		eventKey = e.id + "~outside::" + eventType
		target = js.Global().Get("document")
	}
	fn := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if outside && node.Call("contains", args[0].Get("target")).Bool() {
			return nil
		}
		evt := eventWasm{Value: args[0]}
		handler(&evt)
		return nil
	})
	if eventType == "wheel" {
		opts := e.dom.objectCtor.New()
		opts.Set("passive", false)
		target.Call("addEventListener", eventType, fn, opts)
	} else {
		target.Call("addEventListener", eventType, fn)
	}

	// Append to eventFuncs
	e.dom.eventFuncs = append(e.dom.eventFuncs, struct {
		key string
		val js.Value
		fn  js.Func
	}{eventKey, target, fn})

	// Associate the event with the component currently being mounted.
	if e.dom.currentComponentID != "" {
		compID := e.dom.currentComponentID
		found := false
		for i, item := range e.dom.componentListeners {
			if item.id == compID {
				e.dom.componentListeners[i].keys = append(e.dom.componentListeners[i].keys, eventKey)
				found = true
				break
			}
		}
		if !found {
			e.dom.componentListeners = append(e.dom.componentListeners, struct {
				id   string
				keys []string
			}{compID, []string{eventKey}})
		}
	}
}

// OnClick registers a click handler on the live node.
func (e *elementWasm) OnClick(handler func(event Event)) {
	e.on("click", handler)
}

// OnChange registers a change handler on the live node.
func (e *elementWasm) OnChange(handler func(event Event)) {
	e.on("change", handler)
}

// OnInput registers an input handler on the live node.
func (e *elementWasm) OnInput(handler func(event Event)) {
	e.on("input", handler)
}

// OnBlur registers a blur handler on the live node.
func (e *elementWasm) OnBlur(handler func(event Event)) {
	e.on("blur", handler)
}

// OnSubmit registers a submit handler on the live node.
func (e *elementWasm) OnSubmit(handler func(event Event)) {
	e.on("submit", handler)
}

// OnToggle registers a toggle handler on the live node.
func (e *elementWasm) OnToggle(handler func(event Event)) {
	e.on("toggle", handler)
}

// OnMouseEnter registers a mouseenter handler on the live node.
func (e *elementWasm) OnMouseEnter(handler func(event Event)) {
	e.on("mouseenter", handler)
}

// OnMouseLeave registers a mouseleave handler on the live node.
func (e *elementWasm) OnMouseLeave(handler func(event Event)) {
	e.on("mouseleave", handler)
}

// OnMouseDown registers a mousedown handler on the live node.
func (e *elementWasm) OnMouseDown(handler func(event Event)) {
	e.on("mousedown", handler)
}

// OnMouseUp registers a mouseup handler on the live node.
func (e *elementWasm) OnMouseUp(handler func(event Event)) {
	e.on("mouseup", handler)
}

// OnPointerDown registers a pointerdown handler on the live node.
func (e *elementWasm) OnPointerDown(handler func(event Event)) {
	e.on("pointerdown", handler)
}

// OnPointerUp registers a pointerup handler on the live node.
func (e *elementWasm) OnPointerUp(handler func(event Event)) {
	e.on("pointerup", handler)
}

// OnPointerEnter registers a pointerenter handler on the live node.
func (e *elementWasm) OnPointerEnter(handler func(event Event)) {
	e.on("pointerenter", handler)
}

// OnPointerLeave registers a pointerleave handler on the live node.
func (e *elementWasm) OnPointerLeave(handler func(event Event)) {
	e.on("pointerleave", handler)
}

// OnPointerMove registers a pointermove handler on the live node.
func (e *elementWasm) OnPointerMove(handler func(event Event)) {
	e.on("pointermove", handler)
}

// OnTouchStart registers a touchstart handler on the live node.
func (e *elementWasm) OnTouchStart(handler func(event Event)) {
	e.on("touchstart", handler)
}

// OnTouchMove registers a touchmove handler on the live node.
func (e *elementWasm) OnTouchMove(handler func(event Event)) {
	e.on("touchmove", handler)
}

// OnTouchEnd registers a touchend handler on the live node.
func (e *elementWasm) OnTouchEnd(handler func(event Event)) {
	e.on("touchend", handler)
}

// OnFocusIn registers a focusin handler on the live node.
func (e *elementWasm) OnFocusIn(handler func(event Event)) {
	e.on("focusin", handler)
}

// OnFocusOut registers a focusout handler on the live node.
func (e *elementWasm) OnFocusOut(handler func(event Event)) {
	e.on("focusout", handler)
}

// OnKeyDown registers a keydown handler on the live node. The handler
// receives a KeyEvent: eventWasm implements Key(), so the assertion holds
// for every event the browser delivers here.
func (e *elementWasm) OnKeyDown(handler func(event KeyEvent)) {
	e.on("keydown", func(ev Event) {
		handler(ev.(KeyEvent))
	})
}

// OnWheel registers a non-passive wheel handler on the live node.
func (e *elementWasm) OnWheel(handler func(event WheelEvent)) {
	e.on("wheel", func(ev Event) {
		handler(ev.(WheelEvent))
	})
}

// Focus sets focus to the element.
//
// preventScroll is part of the contract, not a tweak: focus() otherwise makes
// the browser scroll EVERY scrollable ancestor to reveal the element, and here
// the layout owns scroll position, not the browser — ScrollIntoView below is
// the explicit way to move it. The two fight. On iOS Safari the browser's
// version wins and jumps a scroll-snap strip instantly, which both kills the
// smooth scroll the layout asked for and, once the keyboard is up, can leave
// the strip parked where it was with the caret on an off-screen field.
//
// Nothing depends on the suppressed behavior: every Focus() caller either
// targets an element that is already on screen (autofocus at mount, a search
// input inside a dropdown that just opened) or scrolls its own container
// itself. Keyboard opening is unaffected — that follows from focus() being
// synchronous with the user gesture, not from the scroll. Browsers without
// preventScroll ignore the options object and behave exactly as before.
func (e *elementWasm) Focus() {
	opts := e.dom.objectCtor.New()
	opts.Set("preventScroll", true)
	e.val.Call("focus", opts)
}

// SelectAll selects the entire text inside an <input> or <textarea>.
func (e *elementWasm) SelectAll() {
	if fn := e.val.Get("select"); !fn.IsUndefined() && !fn.IsNull() {
		e.val.Call("select")
	}
}

// ScrollsX reports whether the element's content overflows its box along the
// inline axis. The 1px slack absorbs sub-pixel layout rounding, which otherwise
// reports a strip as scrollable when it is exactly full.
func (e *elementWasm) ScrollsX() bool {
	return e.val.Get("scrollWidth").Float() > e.val.Get("clientWidth").Float()+1
}

// scrollOptions builds the options object scrollIntoView takes, off the
// singleton's cached Object constructor (domWasm.objectCtor) rather than a
// fresh js.Global() lookup — same reason document/localStorage are cached
// there. behavior is the only axis that ever varies between callers
// ("smooth" vs "instant"); ScrollToTop overrides inline/block. No map — dom/AGENTS.md,
// "Slices Over Maps": three explicit Set calls instead.
func (e *elementWasm) scrollOptions(behavior string) js.Value {
	opts := e.dom.objectCtor.New()
	opts.Set("behavior", behavior)
	opts.Set("inline", "start")
	opts.Set("block", "nearest")
	return opts
}

// ScrollIntoView scrolls the element into view: smoothly, or at once when the person asked the system for reduced
// motion (prefers-reduced-motion: reduce).
func (e *elementWasm) ScrollIntoView() {
	e.val.Call("scrollIntoView", e.scrollOptions(calmBehavior()))
}

// ScrollToTop scrolls the element's start to the top of its scroller, with the same respect for reduced motion.
func (e *elementWasm) ScrollToTop() {
	opts := e.scrollOptions(calmBehavior())
	opts.Set("block", "start")
	opts.Set("inline", "nearest")
	e.val.Call("scrollIntoView", opts)
}

// calmBehavior is the scroll behavior a person's motion preference allows.
func calmBehavior() string {
	if mq := js.Global().Call("matchMedia", "(prefers-reduced-motion: reduce)"); mq.Truthy() && mq.Get("matches").Bool() {
		return "instant"
	}
	return "smooth"
}

// Modal shows the <dialog> in the top layer (showModal) or closes it; asking
// for the state it is already in does nothing (showModal on an open dialog
// throws).
func (e *elementWasm) Modal(on bool) {
	if e.val.Get("open").Bool() == on {
		return
	}
	if on {
		e.val.Call("showModal")
		return
	}
	e.val.Call("close")
}

// Fullscreen fills the screen with the element, or gives the screen back when
// something is in full screen; a browser without the Fullscreen API does nothing.
func (e *elementWasm) Fullscreen(on bool) {
	if on {
		if fn := e.val.Get("requestFullscreen"); fn.Type() == js.TypeFunction {
			e.val.Call("requestFullscreen")
		}
		return
	}
	doc := js.Global().Get("document")
	if el := doc.Get("fullscreenElement"); el.IsNull() || el.IsUndefined() {
		return
	}
	doc.Call("exitFullscreen")
}

// FitFrame adopts css as one constructed stylesheet of the iframe's document (CSSOM is not subject
// to style-src) and sets the frame's height to the styled document's height.
func (e *elementWasm) FitFrame(css string) {
	if e.val.Get("tagName").String() != "IFRAME" {
		return
	}
	doc := e.val.Get("contentDocument")
	win := e.val.Get("contentWindow")
	if doc.IsNull() || doc.IsUndefined() || win.IsNull() || win.IsUndefined() {
		return
	}
	ctor := win.Get("CSSStyleSheet")
	if ctor.Type() != js.TypeFunction {
		return
	}
	sheet := ctor.New()
	sheet.Call("replaceSync", css)
	list := js.Global().Get("Array").New(1)
	list.SetIndex(0, sheet)
	doc.Set("adoptedStyleSheets", list)
	root := doc.Get("documentElement")
	if root.IsNull() || root.IsUndefined() {
		return
	}
	e.val.Get("style").Call("setProperty", "height", strconv.Itoa(root.Get("scrollHeight").Int())+"px")
}

// PrintFrame prints what the frame shows, with the styles FitFrame gave it.
func (e *elementWasm) PrintFrame() {
	if e.val.Get("tagName").String() != "IFRAME" {
		return
	}
	win := e.val.Get("contentWindow")
	if win.IsNull() || win.IsUndefined() {
		return
	}
	win.Call("focus")
	win.Call("print")
}

// ScrollIntoViewInstant jumps the element into view with no animation — an
// explicit "instant", not "auto": "auto" defers to the container's own
// scroll-behavior CSS, and callers use this method specifically to bypass
// that, unconditionally. e.g. a circular scroll-snap strip wrapping from its
// last panel back to its first, where a smooth scroll would visibly travel
// across every panel in between in the wrong apparent direction. Every
// other navigation should keep using ScrollIntoView; reach for this one
// only at the wrap boundary.
func (e *elementWasm) ScrollIntoViewInstant() {
	e.val.Call("scrollIntoView", e.scrollOptions("instant"))
}
