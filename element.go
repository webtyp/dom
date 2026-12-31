package dom

import (
	"webtyp.com/fmt"
)

// Element represents a DOM element in the fluent Element API.
type Element struct {
	tag       string
	id        string
	key       string
	classes   []string
	attrs     []fmt.KeyValue
	styles    []fmt.KeyValue
	events    []eventHandler
	bindings  []binding
	children  []any
	void      bool
	autofocus bool

	// attached reports that this element is already somebody's child. An
	// element has exactly one parent: ids are minted per element, so the same
	// pointer under two parents renders twice with ONE id, and every handler
	// and binding wires to whichever copy the runtime resolved — the other is
	// inert. A consumer that needs the same thing in two places has to build
	// two, usually through a factory.
	attached bool
}

type binding struct {
	kind     string // "text", "attr", "class", "attrbool", "state", "value", "children"
	name     string // attr name or class name
	state    StateAttr
	signal   subscribable
	fnString func() string
	fnBool   func() bool
}

// StateAttr is anything that names a data-state attribute and the value the
// stylesheet selects on. widget.State satisfies it; nothing else needs to.
//
// Declared here rather than imported so that dom keeps no dependency on the widget
// vocabulary — the same seam Class.AsAttr already uses in the other direction.
type StateAttr interface {
	Key() string
	Value() string
}

// NewElement creates an Element with the given HTML tag.
// Used by webtyp/html, webtyp/svg, webtyp/image to build elements.
func NewElement(tag string) *Element { return &Element{tag: tag} }

// NoCloseTag marks the element as self-closing (no closing tag rendered).
// Use for void HTML elements: br, hr, img, input, link, meta, etc.
func (b *Element) NoCloseTag() *Element {
	b.void = true
	return b
}

// ID sets the ID of the element.
func (b *Element) ID(id string) *Element {
	b.id = id
	return b
}

// For sets the for= attribute pointing to other's ID, auto-generating
// other's ID if it has none. Use for label/input pairing and aria-* references.
func (b *Element) For(other *Element) *Element {
	if other == nil {
		return b
	}
	return b.Attr("for", other.GetID())
}

// DescribedBy sets aria-describedby to the IDs of others (space-separated, in
// order), auto-generating each one's ID if it has none — the same minted-ID
// contract as For. Use it to tie a control to its help text and error message.
// nil entries are skipped; with no non-nil element the attribute is not set.
func (b *Element) DescribedBy(others ...*Element) *Element {
	ids := ""
	for _, o := range others {
		if o == nil {
			continue
		}
		if ids != "" {
			ids += " "
		}
		ids += o.GetID()
	}
	if ids == "" {
		return b
	}
	return b.Attr("aria-describedby", ids)
}

// Key sets a stable identity for keyed reconciliation in BindChildren.
func (b *Element) Key(key string) *Element {
	b.key = key
	return b
}

// Autofocus marks the element to be focused when it first appears.
func (b *Element) Autofocus() *Element {
	b.autofocus = true
	return b
}

// Class adds a class to the element.
func (b *Element) Class(class ...string) *Element {
	b.classes = append(b.classes, class...)
	return b
}

const errInlineStyleAttr = "dom: inline style attribute is forbidden under strict CSP; use CSS classes or Element.StyleProp / BindStyleProp"

func isStyleAttr(key string) bool {
	if len(key) != 5 {
		return false
	}
	return (key[0] == 's' || key[0] == 'S') &&
		(key[1] == 't' || key[1] == 'T') &&
		(key[2] == 'y' || key[2] == 'Y') &&
		(key[3] == 'l' || key[3] == 'L') &&
		(key[4] == 'e' || key[4] == 'E')
}

// Attr sets an attribute on the element. "id" is the element's own ID (same as ID): written as a plain attribute it
// would replace the one dom looks the live node up by, and the element's events and bindings would silently do nothing.
// Inline "style" attributes are forbidden under strict CSP (style-src 'self'):
// use CSS classes or StyleProp / BindStyleProp instead.
func (b *Element) Attr(key, val string) *Element {
	if isStyleAttr(key) {
		panic(errInlineStyleAttr)
	}
	if key == "id" {
		return b.ID(val)
	}
	for i, attr := range b.attrs {
		if attr.Key == key {
			b.attrs[i].Value = val
			return b
		}
	}
	b.attrs = append(b.attrs, fmt.KeyValue{Key: key, Value: val})
	return b
}

// StyleProp sets a single CSSOM style property (applied via element.style.setProperty
// in the browser, never emitted as an inline HTML style="..." attribute, so it works
// under strict Content-Security-Policy style-src 'self').
func (b *Element) StyleProp(property, value string) *Element {
	if property == "" {
		return b
	}
	for i, s := range b.styles {
		if s.Key == property {
			b.styles[i].Value = value
			return b
		}
	}
	b.styles = append(b.styles, fmt.KeyValue{Key: property, Value: value})
	return b
}

// on registers a handler for the literal event type t. Unexported: the type
// is never a free string at a call site — each On* method below carries its
// own literal, so a mistyped type string cannot compile into a handler that
// never fires and reports nothing. The registration machinery is unchanged;
// only the door is typed.
func (b *Element) on(t string, h func(Event)) *Element {
	b.events = append(b.events, eventHandler{Name: t, Handler: h})
	return b
}

// OnClick registers a click handler.
func (b *Element) OnClick(h func(Event)) *Element {
	return b.on("click", h)
}

// OnChange registers a change handler.
func (b *Element) OnChange(h func(Event)) *Element {
	return b.on("change", h)
}

// OnInput registers an input handler.
func (b *Element) OnInput(h func(Event)) *Element {
	return b.on("input", h)
}

// OnBlur registers a blur handler.
func (b *Element) OnBlur(h func(Event)) *Element {
	return b.on("blur", h)
}

// OnSubmit registers a submit handler.
func (b *Element) OnSubmit(h func(Event)) *Element {
	return b.on("submit", h)
}

// OnToggle registers a toggle handler.
func (b *Element) OnToggle(h func(Event)) *Element {
	return b.on("toggle", h)
}

// OnMouseEnter registers a mouseenter handler.
func (b *Element) OnMouseEnter(h func(Event)) *Element {
	return b.on("mouseenter", h)
}

// OnMouseLeave registers a mouseleave handler.
func (b *Element) OnMouseLeave(h func(Event)) *Element {
	return b.on("mouseleave", h)
}

// OnMouseDown registers a mousedown handler.
func (b *Element) OnMouseDown(h func(Event)) *Element {
	return b.on("mousedown", h)
}

// OnMouseUp registers a mouseup handler.
func (b *Element) OnMouseUp(h func(Event)) *Element {
	return b.on("mouseup", h)
}

// pressOutside is the name OnPressOutside stores its handler under. It is not a DOM event: the live node turns it
// into a pointerdown listener on the document that ignores presses inside the element.
const pressOutside = "press-outside"

// OnPressOutside registers a handler for a press (mouse, finger or pen going down) anywhere in the page except
// inside this element. A dropdown or popover closes with it: the press that closes it is not swallowed by an overlay,
// so it still reaches what the user pressed, and one click does the job of two.
func (b *Element) OnPressOutside(h func(Event)) *Element {
	return b.on(pressOutside, h)
}

// OnPointerDown registers a pointerdown handler.
func (b *Element) OnPointerDown(h func(Event)) *Element {
	return b.on("pointerdown", h)
}

// OnPointerUp registers a pointerup handler.
func (b *Element) OnPointerUp(h func(Event)) *Element {
	return b.on("pointerup", h)
}

// OnPointerEnter registers a pointerenter handler.
func (b *Element) OnPointerEnter(h func(Event)) *Element {
	return b.on("pointerenter", h)
}

// OnPointerLeave registers a pointerleave handler.
func (b *Element) OnPointerLeave(h func(Event)) *Element {
	return b.on("pointerleave", h)
}

// OnPointerMove registers a pointermove handler.
func (b *Element) OnPointerMove(h func(Event)) *Element {
	return b.on("pointermove", h)
}

// OnTouchStart registers a touchstart handler.
func (b *Element) OnTouchStart(h func(Event)) *Element {
	return b.on("touchstart", h)
}

// OnTouchMove registers a touchmove handler.
func (b *Element) OnTouchMove(h func(Event)) *Element {
	return b.on("touchmove", h)
}

// OnTouchEnd registers a touchend handler.
func (b *Element) OnTouchEnd(h func(Event)) *Element {
	return b.on("touchend", h)
}

// OnFocusIn registers a focusin handler.
func (b *Element) OnFocusIn(h func(Event)) *Element {
	return b.on("focusin", h)
}

// OnFocusOut registers a focusout handler.
func (b *Element) OnFocusOut(h func(Event)) *Element {
	return b.on("focusout", h)
}

// OnFilesChosen registers one handler for the files a person gives the element: dropped on it, or picked in the
// dialog of an <input type=file> inside it (its change event bubbles up to the element). Dragging over the element
// is accepted, so the browser does not open the dropped file in the tab instead.
//
//	zone.OnFilesChosen(func(e dom.FilesEvent) {
//		for _, f := range e.Files() {
//			f.Read(func(data []byte, err error) { /* validate and send */ })
//		}
//	})
func (b *Element) OnFilesChosen(h func(FilesEvent)) *Element {
	b.on("dragover", func(e Event) { e.PreventDefault() })
	b.on("drop", func(e Event) {
		e.PreventDefault()
		h(e.(FilesEvent))
	})
	return b.on("change", func(e Event) { h(e.(FilesEvent)) })
}

// OnFilesDraggedOver tells over when files carried by the pointer come over the element (true) and when they leave
// it or are dropped (false), so a drop zone can show it is ready to take them. Moving onto one of its children is
// still over it: the browser reports that as a leave of the element and an enter of the child.
//
//	zone.OnFilesDraggedOver(ready.Set).BindState(widget.Open, ready)
func (b *Element) OnFilesDraggedOver(over func(bool)) *Element {
	depth := 0 // enters not yet left: each child entered counts one
	b.on("dragenter", func(Event) {
		depth++
		if depth == 1 {
			over(true)
		}
	})
	b.on("dragleave", func(Event) {
		if depth == 0 {
			return
		}
		depth--
		if depth == 0 {
			over(false)
		}
	})
	return b.on("drop", func(Event) {
		if depth == 0 {
			return
		}
		depth = 0
		over(false)
	})
}

// OnLoad registers a handler for when the element finished loading: an <iframe> its document, an <img> its picture.
//
//	frame := NewElement("iframe").Attr("src", url).OnLoad(func(Event) {
//		if ref, ok := frame.Ref(); ok { ref.FitFrame() }
//	})
func (b *Element) OnLoad(h func(Event)) *Element {
	return b.on("load", h)
}

// OnFullscreen tells on whether the element fills the screen each time that changes: after Ref.Fullscreen, and when
// the browser leaves full screen by itself (Esc).
//
//	viewer.OnFullscreen(full.Set).BindState(widget.Open, full)
func (b *Element) OnFullscreen(on func(bool)) *Element {
	return b.on("fullscreenchange", func(e Event) {
		if f, ok := e.(fullscreenEvent); ok {
			on(f.targetIsFullscreen())
		}
	})
}

// OnModalClosed tells when the <dialog> shown with Ref.Modal closes: after Ref.Modal(false), and when the browser
// closes it by itself (Esc).
//
//	dialog.OnModalClosed(func() { visible.Set(false) })
func (b *Element) OnModalClosed(closed func()) *Element {
	return b.on("close", func(Event) { closed() })
}

// fullscreenEvent is a fullscreenchange as the browser delivers it (event_wasm.go).
type fullscreenEvent interface {
	targetIsFullscreen() bool
}

// OnKeyDown registers a keydown handler. The handler receives a KeyEvent —
// narrowed by the event — so the pressed key reads as a typed dom.Key:
//
//	el.OnKeyDown(func(e dom.KeyEvent) {
//		if e.Key() == dom.KeyArrowLeft { ... }
//	})
func (b *Element) OnKeyDown(h func(KeyEvent)) *Element {
	return b.on("keydown", func(e Event) {
		h(e.(KeyEvent))
	})
}

// OnWheel registers a non-passive wheel handler. The handler receives a
// WheelEvent with DeltaY() and may call PreventDefault() to consume the scroll.
func (b *Element) OnWheel(h func(WheelEvent)) *Element {
	return b.on("wheel", func(e Event) {
		h(e.(WheelEvent))
	})
}

// Child adds one or more elements or components as children.
func (b *Element) Child(c ...Component) *Element {
	for _, child := range c {
		if child == nil {
			continue
		}
		if el, ok := child.(*Element); ok {
			if el.attached {
				panic(fmt.Err("dom: element", el.tag, el.id,
					"is already a child of another element; one element has one parent:",
					"build a second instance instead of sharing this one"))
			}
			el.attached = true
		}
		b.children = append(b.children, child)
	}
	return b
}

// Set applies multiple attributes or classes at once using KeyValue pairs.
func (b *Element) Set(kv ...fmt.KeyValue) *Element {
	for _, attr := range kv {
		switch attr.Key {
		case "class":
			b.Class(attr.Value)
		case "id":
			b.ID(attr.Value)
		default:
			b.Attr(attr.Key, attr.Value)
		}
	}
	return b
}

// Text adds a text node child.
func (b *Element) Text(text string) *Element {
	b.children = append(b.children, text)
	return b
}

// Raw agrega marcado sin escapar. Exige un TrustedHTML, así que pasar datos
// de una petición no compila — ver Trust.
func (b *Element) Raw(h TrustedHTML) *Element {
	b.children = append(b.children, h)
	return b
}

// BindText links the element's textContent to a SignalString.
func (b *Element) BindText(s *SignalString) *Element {
	b.bindings = append(b.bindings, binding{kind: "text", signal: s})
	return b
}

// BindAttr links an attribute to a SignalString.
// Inline "style" attributes are forbidden under strict CSP: use BindStyleProp.
func (b *Element) BindAttr(name string, s *SignalString) *Element {
	if isStyleAttr(name) {
		panic(errInlineStyleAttr)
	}
	b.bindings = append(b.bindings, binding{kind: "attr", name: name, signal: s})
	return b
}

// BindStyleProp links a CSSOM style property (applied via element.style.setProperty,
// allowed under strict CSP style-src 'self') to a SignalString. An empty value
// removes the property via removeProperty.
func (b *Element) BindStyleProp(property string, s *SignalString) *Element {
	if property == "" {
		return b
	}
	b.bindings = append(b.bindings, binding{kind: "styleprop", name: property, signal: s})
	return b
}

// BindClass toggles a class based on a SignalBool.
func (b *Element) BindClass(class string, on *SignalBool) *Element {
	b.bindings = append(b.bindings, binding{kind: "class", name: class, signal: on})
	return b
}

// ariaPrefix names the WAI-ARIA attributes: their states are the tokens "true"/"false", not HTML booleans.
const ariaPrefix = "aria-"

// isAriaToken reports whether name is an ARIA attribute (aria-selected, aria-expanded…).
func isAriaToken(name string) bool {
	return len(name) > len(ariaPrefix) && name[:len(ariaPrefix)] == ariaPrefix
}

// ariaValue is the ARIA token for on.
func ariaValue(on bool) string {
	if on {
		return "true"
	}
	return "false"
}

// BindAttrBool toggles a boolean attribute (disabled, checked, etc.) based on a SignalBool. An ARIA attribute
// (aria-selected, aria-expanded…) is written as "true"/"false" instead, as WAI-ARIA defines its states (React and Vue
// do the same): aria-selected="" is not "true" to a screen reader.
func (b *Element) BindAttrBool(name string, on *SignalBool) *Element {
	b.bindings = append(b.bindings, binding{kind: "attrbool", name: name, signal: on})
	return b
}

// Bind provides two-way binding for <input> and <textarea>.
func (b *Element) Bind(s *SignalString) *Element {
	b.bindings = append(b.bindings, binding{kind: "value", signal: s})
	return b
}

// BindChildren links a container's children to a SignalNodes.
func (b *Element) BindChildren(s *SignalNodes) *Element {
	b.bindings = append(b.bindings, binding{kind: "children", signal: s})
	return b
}

// BindTextFunc links the element's textContent to a computed string.
func (b *Element) BindTextFunc(fn func() string) *Element {
	b.bindings = append(b.bindings, binding{kind: "text", fnString: fn})
	return b
}

// BindAttrFunc links an attribute to a computed string.
// Inline "style" attributes are forbidden under strict CSP: use BindStylePropFunc.
func (b *Element) BindAttrFunc(name string, fn func() string) *Element {
	if isStyleAttr(name) {
		panic(errInlineStyleAttr)
	}
	b.bindings = append(b.bindings, binding{kind: "attr", name: name, fnString: fn})
	return b
}

// BindStylePropFunc links a CSSOM style property to a computed string. An empty
// value removes the property via removeProperty.
func (b *Element) BindStylePropFunc(property string, fn func() string) *Element {
	if property == "" {
		return b
	}
	b.bindings = append(b.bindings, binding{kind: "styleprop", name: property, fnString: fn})
	return b
}

// BindClassFunc toggles a class based on a computed boolean.
func (b *Element) BindClassFunc(class string, fn func() bool) *Element {
	b.bindings = append(b.bindings, binding{kind: "class", name: class, fnBool: fn})
	return b
}

// BindAttrBoolFunc toggles a boolean attribute based on a computed boolean (ARIA attributes as in BindAttrBool).
func (b *Element) BindAttrBoolFunc(name string, fn func() bool) *Element {
	b.bindings = append(b.bindings, binding{kind: "attrbool", name: name, fnBool: fn})
	return b
}

// BindState writes the state's attribute while on is true and removes it when
// false. This is the ONLY supported way to write a widget state: the value the
// stylesheet selects on comes from the state itself, so markup and CSS cannot
// disagree.
//
// Not BindAttrBool: that writes the HTML boolean form (`data-x=""`), which no
// data-state selector matches. That mistake shipped once and was invisible.
func (b *Element) BindState(s StateAttr, on *SignalBool) *Element {
	b.bindings = append(b.bindings, binding{kind: "state", state: s, signal: on})
	return b
}

// BindStateFunc is the computed form, for a state derived from more than one signal.
func (b *Element) BindStateFunc(s StateAttr, fn func() bool) *Element {
	b.bindings = append(b.bindings, binding{kind: "state", state: s, fnBool: fn})
	return b
}

// SetState writes the state unconditionally, for markup that is born in it.
func (b *Element) SetState(s StateAttr) *Element {
	return b.Attr(s.Key(), s.Value())
}

// Render renders the element to the parent.
// This is a terminal operation.
func (b *Element) Render(parentID string) error {
	return Render(parentID, b)
}

// --- Component Interface Implementation ---

// Ref returns the live DOM node this element was rendered into.
//
// It is the typed alternative to inventing a global id and calling Get on it:
// the author keeps the *Element they built and asks it for its node, so no name
// is chosen, and two instances of one component cannot collide.
//
//	func (c *Comp) Render() *Element {
//		c.row = NewElement("span").Key("row")
//		return NewElement("div").Child(c.row)
//	}
//	func (c *Comp) onSomething() {
//		if row, ok := c.row.Ref(); ok { row.SetText("hi") }
//	}
//
// ok is false before the element has been rendered, and for an element dom
// never gave an id — give it a Key to make it addressable. On the backend
// (SSR) there is no live DOM and Get's stub answer is returned unchanged.
func (b *Element) Ref() (Reference, bool) {
	if b.id == "" {
		return nil, false
	}
	return Get(b.id)
}

// GetID returns the element's ID.
func (b *Element) GetID() string {
	if b.id == "" {
		b.id = generateID()
	}
	return b.id
}

// SetID sets the element's ID.
func (b *Element) SetID(id string) {
	b.id = id
}

// String serializes the element tree to its string representation.
func (b *Element) String() string {
	return elementToHTML(b)
}

// AsElement returns the element itself. A component that embeds Element inherits it, which is how the renderer
// builds its tree as live nodes (events, bindings, lifecycle) when it declares no Render of its own.
func (b *Element) AsElement() *Element { return b }

// Children returns the component's children (components only).
func (b *Element) Children() []Component {
	var comps []Component
	for _, child := range b.children {
		if c, ok := child.(Component); ok {
			comps = append(comps, c)
		}
	}
	return comps
}

// Helper to convert Element to HTML string (recursive)
func elementToHTML(el *Element) string {
	return serializeElement(el, func(c Component) string {
		if c == nil {
			return ""
		}
		return c.String()
	})
}
