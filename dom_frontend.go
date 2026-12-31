//go:build wasm

package dom

import (
	"webtyp.com/js"

	"webtyp.com/fmt"
)

// elementNode identifies components that provide direct access to an underlying Element.
type elementNode interface {
	Component
	AsElement() *Element
}

const errOwnStringIgnored = "dom: this component defines String() but no Render(), and its Element was never built: the browser would draw nothing; declare Render() *dom.Element"

// elementOf is the tree of a component that declares no Render. One that never built its Element but writes HTML in
// a String() of its own would be drawn empty here (the server does use that String()), so it is refused. Only an
// empty Element is serialized to find out: serializing a built tree assigns ids.
func elementOf(en elementNode) *Element {
	root := en.AsElement()
	if root.tag == "" && en.String() != root.String() {
		panic(errOwnStringIgnored)
	}
	return root
}

// initable is unexported but its method Init is exported.
// The engine asserts component.(initable) while the author only writes
// func Init(ctx dom.Ctx) and never sees the interface.
type initable interface {
	Init(Ctx)
}

// mountable is unexported but its method Mounted is exported.
// The engine asserts component.(mountable) while the author only writes
// func Mounted() and never sees the interface.
type mountable interface {
	Mounted()
}

// injectComponentID sets the component ID on the root element if not already set.
func injectComponentID(el *Element, id string) {
	if el.id == "" {
		el.id = id
	}
}

// domWasm is the WASM implementation of the DOM interface.
type domWasm struct {
	*tinyDOM
	document     js.Value // Cached document object
	localStorage js.Value // Cached localStorage object
	objectCtor   js.Value // Cached global Object constructor, for options objects browser APIs take (scrollIntoView, focus)
	lsUsedBytes  int      // Current localStorage budget usage in bytes (UTF-16)

	elementCache []struct {
		id  string
		val js.Value
	}
	eventFuncs []struct {
		key string
		val js.Value // The element where listener is attached
		fn  js.Func
	}
	componentListeners []struct {
		id   string
		keys []string
	}
	currentComponentID string // Tracks the component being mounted
	pendingEvents      []struct {
		id      string
		ownerID string
		name    string
		handler func(Event)
	}

	// Lifecycle tracking (using slices to avoid map overhead)
	mountedComponents []struct {
		id   string
		comp Component
	}
	childrenMap []struct {
		parentID string
		childIDs []string
	}
	initedIDs []string
	cleanups  []struct {
		id string
		fn func()
	}
	unsubs []struct {
		id    string
		unsub func()
	}
	rootElements []struct {
		id   string
		root *Element
	}
}

// newDom returns a new instance of the domWasm.
func newDom(td *tinyDOM) DOM {
	ls := js.Global().Get("localStorage")
	used := 0
	if ls.Truthy() {
		// Initial O(n) scan — occurs once at startup to initialize budget counter.
		length := ls.Get("length").Int()
		for i := 0; i < length; i++ {
			key := ls.Call("key", i).String()
			if val := ls.Call("getItem", key); !val.IsNull() && !val.IsUndefined() {
				used += lsEntrySize(key, val.String())
			}
		}
	}
	return &domWasm{
		tinyDOM:      td,
		document:     js.Global().Get("document"),
		localStorage: ls,
		objectCtor:   js.Global().Get("Object"),
		lsUsedBytes:  used,
	}
}

// lsEntrySize estimates the UTF-16 byte size of a localStorage entry.
func lsEntrySize(key, value string) int { return (len(key) + len(value)) * 2 }

// Get retrieves an element by ID from the cache or the DOM.
func (d *domWasm) Get(id string) (Reference, bool) {
	// Linear search in cache
	for i, item := range d.elementCache {
		if item.id == id {
			// Invalidate stale cache if element was removed/replaced
			if !item.val.Get("isConnected").Bool() {
				lastIdx := len(d.elementCache) - 1
				d.elementCache[i] = d.elementCache[lastIdx]
				d.elementCache = d.elementCache[:lastIdx]
				break
			}
			return &elementWasm{
				val: item.val,
				dom: d,
				id:  id,
			}, true
		}
	}

	var val js.Value
	switch id {
	case "body":
		val = d.document.Get("body")
	case "head":
		val = d.document.Get("head")
	default:
		val = d.document.Call("getElementById", id)
	}

	if val.IsNull() || val.IsUndefined() {
		// d.Log("webtyp/dom: element with id", id, "not found")
		return nil, false
	}

	// Append to cache
	d.elementCache = append(d.elementCache, struct {
		id  string
		val js.Value
	}{id, val})

	return &elementWasm{
		val: val,
		dom: d,
		id:  id,
	}, true
}

// getElement resolves a parentID to a js.Value, handling special cases like "body" and "head".
func (d *domWasm) getElement(id string) js.Value {
	switch id {
	case "body":
		return d.document.Get("body")
	case "head":
		return d.document.Get("head")
	default:
		return d.document.Call("getElementById", id)
	}
}

type domCtx struct {
	id string
	d  *domWasm
}

func (c *domCtx) OnCleanup(fn func()) {
	c.d.cleanups = append(c.d.cleanups, struct {
		id string
		fn func()
	}{c.id, fn})
}

// Render injects the component's content into the parent element.
func (d *domWasm) Render(parentID string, component Component) error {
	if d.document.IsNull() || d.document.IsUndefined() {
		return fmt.Errf("document not found")
	}
	// Generate ID if not set
	if component.GetID() == "" {
		component.SetID(generateID())
	}

	d.initComponent(component)

	// Render via direct DOM node construction (no innerHTML for *Element trees).
	var children []Component
	var renderedRoot *Element
	var renderedNode js.Value
	var fallbackHTML string
	if vr, ok := component.(ViewRenderer); ok {
		root := vr.Render()
		injectComponentID(root, component.GetID())
		renderedNode = d.buildNode(root, &children, component.GetID(), false)
		renderedRoot = root
	} else if en, ok := component.(elementNode); ok {
		renderedRoot = elementOf(en)
		renderedNode = d.buildNode(renderedRoot, &children, component.GetID(), false)
	} else if el, ok := component.(*Element); ok {
		renderedRoot = el
		renderedNode = d.buildNode(renderedRoot, &children, component.GetID(), false)
	} else {
		fallbackHTML = component.String()
	}

	parent := d.getElement(parentID)
	if parent.IsNull() || parent.IsUndefined() {
		return fmt.Errf("parent element not found: %s", parentID)
	}

	// Clean up any existing components in this parent before wiping content.
	d.cleanupChildren(parentID)

	parent.Call("replaceChildren")
	if !renderedNode.IsUndefined() && !renderedNode.IsNull() {
		parent.Call("appendChild", renderedNode)
	} else if fallbackHTML != "" {
		d.setTrustedHTML(parent, fallbackHTML)
	}

	// Update lifecycle maps
	d.trackComponent(component)
	if renderedRoot != nil {
		d.storeRoot(component.GetID(), renderedRoot)
	}
	d.trackChildren(component.GetID(), children)
	// Register the root component as a direct child of the DOM parent so that
	// a subsequent Render("app", ...) can find and unmount it via cleanupChildren.
	d.trackChildren(parentID, []Component{component})

	// Set current component ID for event wiring
	prevID := d.currentComponentID
	d.currentComponentID = component.GetID()
	d.wirePendingEvents()
	d.wireBindings(component.GetID())
	d.currentComponentID = prevID

	for _, child := range children {
		d.mountRecursive(child)
	}

	if m, ok := component.(mountable); ok {
		m.Mounted()
	}

	return nil
}

func (d *domWasm) initComponent(c Component) {
	if c == nil {
		return
	}
	id := c.GetID()
	for _, initedID := range d.initedIDs {
		if initedID == id {
			return
		}
	}

	if initable, ok := c.(initable); ok {
		initable.Init(&domCtx{id: id, d: d})
	}
	d.initedIDs = append(d.initedIDs, id)
}

// Append injects the component's content after the last child of the parent element.
func (d *domWasm) Append(parentID string, component Component) error {
	if component.GetID() == "" {
		component.SetID(generateID())
	}

	d.initComponent(component)

	var children []Component
	var appendRoot *Element
	var appendNode js.Value
	var fallbackHTML string
	if vr, ok := component.(ViewRenderer); ok {
		root := vr.Render()
		injectComponentID(root, component.GetID())
		appendNode = d.buildNode(root, &children, component.GetID(), false)
		appendRoot = root
	} else if en, ok := component.(elementNode); ok {
		appendRoot = elementOf(en)
		appendNode = d.buildNode(appendRoot, &children, component.GetID(), false)
	} else if el, ok := component.(*Element); ok {
		appendRoot = el
		appendNode = d.buildNode(appendRoot, &children, component.GetID(), false)
	} else {
		fallbackHTML = component.String()
	}

	parent := d.getElement(parentID)
	if parent.IsNull() || parent.IsUndefined() {
		return fmt.Errf("parent element not found: %s", parentID)
	}
	if !appendNode.IsUndefined() && !appendNode.IsNull() {
		parent.Call("appendChild", appendNode)
	} else if fallbackHTML != "" {
		tpl := d.document.Call("createElement", "template")
		d.setTrustedHTML(tpl, fallbackHTML)
		parent.Call("appendChild", tpl.Get("content"))
	}

	d.trackComponent(component)
	if appendRoot != nil {
		d.storeRoot(component.GetID(), appendRoot)
	}
	d.trackChildren(component.GetID(), children)

	prevID := d.currentComponentID
	d.currentComponentID = component.GetID()
	d.wirePendingEvents()
	d.wireBindings(component.GetID())
	d.currentComponentID = prevID

	for _, child := range children {
		d.mountRecursive(child)
	}

	if m, ok := component.(mountable); ok {
		m.Mounted()
	}

	return nil
}

const (
	svgNamespace        = "http://www.w3.org/2000/svg"
	trustedPolicyName   = "webtyp-dom"
	trustedPolicyGlobal = "__webtypDomPolicy"
)

// setTrustedHTML assigns html to target.innerHTML through a single Trusted Types
// policy when the browser enforces require-trusted-types-for 'script'.
func (d *domWasm) setTrustedHTML(target js.Value, html string) {
	tt := js.Global().Get("trustedTypes")
	if !tt.IsUndefined() && !tt.IsNull() && !tt.Get("createPolicy").IsUndefined() {
		pol := js.Global().Get(trustedPolicyGlobal)
		if pol.IsUndefined() || pol.IsNull() {
			opts := d.objectCtor.New()
			opts.Set("createHTML", js.FuncOf(func(_ js.Value, args []js.Value) any {
				if len(args) > 0 {
					return args[0].String()
				}
				return ""
			}))
			pol = tt.Call("createPolicy", trustedPolicyName, opts)
			js.Global().Set(trustedPolicyGlobal, pol)
		}
		target.Set("innerHTML", pol.Call("createHTML", html))
		return
	}
	target.Set("innerHTML", html)
}

func (d *domWasm) observeElement(elem *Element, ownerID string) {
	// Persist the reconcile key on the node itself: the DOM does not
	// retain Element.key, so the next reconcileChildren could only match
	// by id — and an id is minted per render while a key is stable per
	// record, which is exactly how rows stopped matching and stale nodes
	// survived growth. The effective key (key, else id) is what the
	// reconciler matches on, so it is what gets stamped. SSR never runs
	// this observer, so String() output stays byte-identical.
	k := elem.key
	if k == "" {
		k = elem.id
	}
	if k != "" {
		stamped := false
		for _, attr := range elem.attrs {
			if attr.Key == reconcileKey {
				stamped = true
				break
			}
		}
		if !stamped {
			elem.attrs = append(elem.attrs, fmt.KeyValue{Key: reconcileKey, Value: k})
		}
	}
	for _, ev := range elem.events {
		d.pendingEvents = append(d.pendingEvents, struct {
			id      string
			ownerID string
			name    string
			handler func(Event)
		}{elem.id, ownerID, ev.Name, ev.Handler})
	}
}

func (d *domWasm) buildNode(el *Element, comps *[]Component, ownerID string, svgNS bool) js.Value {
	if el == nil {
		if d.devMode {
			d.Log("webtyp/dom: nil Element encountered during buildNode (pointer-embedded Element mistake?)")
		}
		return js.Undefined()
	}
	if el.tag == "" {
		return js.Undefined()
	}
	beginPass()
	defer endPass()

	if (len(el.events) > 0 || len(el.bindings) > 0 || el.autofocus || el.key != "") && el.id == "" {
		el.id = generateID()
	}
	d.observeElement(el, ownerID)

	isSVG := svgNS || el.tag == "svg"
	var node js.Value
	if isSVG {
		node = d.document.Call("createElementNS", svgNamespace, el.tag)
	} else {
		node = d.document.Call("createElement", el.tag)
	}

	if el.id != "" {
		claimID(el.id, el.tag)
		node.Call("setAttribute", "id", el.id)
	}

	res := evalBindings(el, true)

	if len(res.classes) > 0 {
		node.Call("setAttribute", "class", fmt.JoinSlice(res.classes, " "))
	}
	for _, attr := range res.attrs {
		node.Call("setAttribute", attr.Key, attr.Value)
	}
	if len(res.styles) > 0 {
		styleObj := node.Get("style")
		for _, s := range res.styles {
			if s.Value != "" {
				styleObj.Call("setProperty", s.Key, s.Value)
			}
		}
	}

	if el.void {
		return node
	}

	if res.hasTextContent {
		node.Set("textContent", res.textContent)
		return node
	}

	childSVGNS := isSVG && el.tag != "foreignObject"
	for _, childNode := range res.boundChildren {
		c := d.buildNode(childNode, comps, ownerID, childSVGNS)
		if !c.IsUndefined() && !c.IsNull() {
			node.Call("appendChild", c)
		}
	}

	for _, child := range el.children {
		switch v := child.(type) {
		case *Element:
			c := d.buildNode(v, comps, ownerID, childSVGNS)
			if !c.IsUndefined() && !c.IsNull() {
				node.Call("appendChild", c)
			}
		case TrustedHTML:
			tpl := d.document.Call("createElement", "template")
			d.setTrustedHTML(tpl, string(v))
			node.Call("appendChild", tpl.Get("content"))
		case string:
			node.Call("appendChild", d.document.Call("createTextNode", v))
		case Component:
			c := d.buildComponentNode(v, comps, childSVGNS)
			if !c.IsUndefined() && !c.IsNull() {
				node.Call("appendChild", c)
			}
		default:
			node.Call("appendChild", d.document.Call("createTextNode", fmt.Sprint(v)))
		}
	}
	return node
}

func (d *domWasm) buildComponentNode(v Component, comps *[]Component, svgNS bool) js.Value {
	if v == nil {
		if d.devMode {
			d.Log("webtyp/dom: nil Component encountered (pointer-embedded Element mistake?)")
		}
		return js.Undefined()
	}
	*comps = append(*comps, v)
	if v.GetID() == "" {
		v.SetID(generateID())
	}
	childID := v.GetID()
	d.initComponent(v)

	if vr, ok := v.(ViewRenderer); ok {
		root := vr.Render()
		injectComponentID(root, childID)
		n := d.buildNode(root, comps, childID, svgNS)
		d.storeRoot(childID, root)
		return n
	} else if en, ok := v.(elementNode); ok {
		root := elementOf(en)
		injectComponentID(root, childID)
		n := d.buildNode(root, comps, childID, svgNS)
		d.storeRoot(childID, root)
		return n
	} else if el, ok := v.(*Element); ok {
		injectComponentID(el, childID)
		n := d.buildNode(el, comps, childID, svgNS)
		d.storeRoot(childID, el)
		return n
	}
	tpl := d.document.Call("createElement", "template")
	d.setTrustedHTML(tpl, v.String())
	return tpl.Get("content")
}

func (d *domWasm) renderToHTML(el *Element, comps *[]Component, ownerID string) string {
	if el == nil {
		if d.devMode {
			d.Log("webtyp/dom: nil Element encountered during renderToHTML (pointer-embedded Element mistake?)")
		}
		return ""
	}

	renderChild := func(v Component) string {
		if v == nil {
			if d.devMode {
				d.Log("webtyp/dom: nil Component encountered (pointer-embedded Element mistake?)")
			}
			return ""
		}
		*comps = append(*comps, v)
		if v.GetID() == "" {
			v.SetID(generateID())
		}
		childID := v.GetID()
		d.initComponent(v)

		if vr, ok := v.(ViewRenderer); ok {
			root := vr.Render()
			injectComponentID(root, childID)
			s := d.renderToHTML(root, comps, childID)
			d.storeRoot(childID, root)
			return s
		} else if en, ok := v.(elementNode); ok {
			root := elementOf(en)
			injectComponentID(root, childID)
			s := d.renderToHTML(root, comps, childID)
			d.storeRoot(childID, root)
			return s
		} else if el, ok := v.(*Element); ok {
			injectComponentID(el, childID)
			s := d.renderToHTML(el, comps, childID)
			d.storeRoot(childID, el)
			return s
		} else {
			return v.String()
		}
	}

	observer := func(elem *Element) {
		d.observeElement(elem, ownerID)
	}

	return serializeElement(el, renderChild, observer)
}

func (d *domWasm) mountRecursive(c Component) {
	if c == nil {
		return
	}
	prevID := d.currentComponentID
	d.currentComponentID = c.GetID()
	defer func() { d.currentComponentID = prevID }()

	// Wire bindings for this child component using the stored root from renderToHTML.
	d.wireBindings(c.GetID())

	for _, child := range c.Children() {
		if child != nil {
			d.mountRecursive(child)
		}
	}

	if m, ok := c.(mountable); ok {
		m.Mounted()
	}
}

func (d *domWasm) unmountRecursive(c Component) {
	if c == nil {
		return
	}
	// Cleanup children first
	// 1. From Children() interface
	for _, child := range c.Children() {
		if child != nil {
			d.unmountRecursive(child)
		}
	}

	// 2. From tracked children map
	id := c.GetID()
	var childIDs []string
	for i, item := range d.childrenMap {
		if item.parentID == id {
			childIDs = item.childIDs
			// Remove from map
			lastIdx := len(d.childrenMap) - 1
			d.childrenMap[i] = d.childrenMap[lastIdx]
			d.childrenMap = d.childrenMap[:lastIdx]
			break
		}
	}

	for _, childID := range childIDs {
		// Find component instance
		var childComp Component
		for i, item := range d.mountedComponents {
			if item.id == childID {
				childComp = item.comp
				// Remove from mounted
				lastIdx := len(d.mountedComponents) - 1
				d.mountedComponents[i] = d.mountedComponents[lastIdx]
				d.mountedComponents = d.mountedComponents[:lastIdx]
				break
			}
		}
		if childComp != nil {
			d.unmountRecursive(childComp)
		} else {
			// If instance not found, just cleanup listeners
			d.cleanupListeners(childID)
			d.cleanupSignalSubscriptions(childID)
			d.runCleanups(childID)
		}
	}

	d.cleanupListeners(c.GetID())
	d.cleanupSignalSubscriptions(c.GetID())
	d.runCleanups(c.GetID())
	d.untrackComponent(c.GetID())
	d.clearRoot(c.GetID())

	// Remove from initedIDs so it can be re-inited if re-mounted
	for i, initedID := range d.initedIDs {
		if initedID == c.GetID() {
			d.initedIDs = append(d.initedIDs[:i], d.initedIDs[i+1:]...)
			break
		}
	}
}

// unmountComponentsInside unmounts every mounted component drawn inside node, which is about to leave the page: each
// runs its cleanups (a camera stops, a timer ends) and is initialised again if it comes back. Without it only node's
// own cleanups ran, and a component nested in a Show never learned it had left the screen.
func (d *domWasm) unmountComponentsInside(node js.Value) {
	doc := js.Global().Get("document")
	for i := 0; i < len(d.mountedComponents); {
		item := d.mountedComponents[i]
		el := doc.Call("getElementById", item.id)
		if el.IsNull() || el.IsUndefined() || !node.Call("contains", el).Bool() {
			i++
			continue
		}
		lastIdx := len(d.mountedComponents) - 1
		d.mountedComponents[i] = d.mountedComponents[lastIdx]
		d.mountedComponents = d.mountedComponents[:lastIdx]
		d.unmountRecursive(item.comp)
		i = 0 // unmounting may have taken others out of the list too: scan it again from the start
	}
}

func (d *domWasm) cleanupChildren(parentID string) {
	// Similar to unmountRecursive but only for tracked children
	var childIDs []string
	for i, item := range d.childrenMap {
		if item.parentID == parentID {
			childIDs = item.childIDs
			lastIdx := len(d.childrenMap) - 1
			d.childrenMap[i] = d.childrenMap[lastIdx]
			d.childrenMap = d.childrenMap[:lastIdx]
			break
		}
	}

	for _, childID := range childIDs {
		var childComp Component
		for i, item := range d.mountedComponents {
			if item.id == childID {
				childComp = item.comp
				lastIdx := len(d.mountedComponents) - 1
				d.mountedComponents[i] = d.mountedComponents[lastIdx]
				d.mountedComponents = d.mountedComponents[:lastIdx]
				break
			}
		}
		if childComp != nil {
			d.unmountRecursive(childComp)
		} else {
			d.cleanupListeners(childID)
		}
	}
}

// Helpers for state management

func (d *domWasm) trackComponent(c Component) {
	id := c.GetID()
	for _, item := range d.mountedComponents {
		if item.id == id {
			return // Already tracked
		}
	}
	d.mountedComponents = append(d.mountedComponents, struct {
		id   string
		comp Component
	}{id, c})
}

func (d *domWasm) storeRoot(id string, root *Element) {
	for i, item := range d.rootElements {
		if item.id == id {
			d.rootElements[i].root = root
			return
		}
	}
	d.rootElements = append(d.rootElements, struct {
		id   string
		root *Element
	}{id, root})
}

func (d *domWasm) loadRoot(id string) (*Element, bool) {
	for _, item := range d.rootElements {
		if item.id == id {
			return item.root, true
		}
	}
	return nil, false
}

func (d *domWasm) clearRoot(id string) {
	for i, item := range d.rootElements {
		if item.id == id {
			last := len(d.rootElements) - 1
			d.rootElements[i] = d.rootElements[last]
			d.rootElements = d.rootElements[:last]
			return
		}
	}
}

func (d *domWasm) untrackComponent(id string) {
	for i, item := range d.mountedComponents {
		if item.id == id {
			lastIdx := len(d.mountedComponents) - 1
			d.mountedComponents[i] = d.mountedComponents[lastIdx]
			d.mountedComponents = d.mountedComponents[:lastIdx]
			break
		}
	}
}

func (d *domWasm) trackChildren(parentID string, children []Component) {
	var childIDs []string
	for _, c := range children {
		if c == nil {
			continue
		}
		childIDs = append(childIDs, c.GetID())
		d.trackComponent(c)
	}

	// Check if entry exists
	found := false
	for i, item := range d.childrenMap {
		if item.parentID == parentID {
			d.childrenMap[i].childIDs = childIDs
			found = true
			break
		}
	}
	if !found {
		d.childrenMap = append(d.childrenMap, struct {
			parentID string
			childIDs []string
		}{parentID, childIDs})
	}
}

func (d *domWasm) wirePendingEvents() {
	for _, pe := range d.pendingEvents {
		if el, ok := d.Get(pe.id); ok {
			// Track listener for the component that owns the element
			prev := d.currentComponentID
			d.currentComponentID = pe.ownerID
			// Dynamic dispatch on the stored literal: the engine replays the
			// exact type string the typed On* method registered. Same
			// package, so the unexported door is reachable here and nowhere
			// else.
			if ew, ok := el.(*elementWasm); ok {
				ew.on(pe.name, pe.handler)
			}
			d.currentComponentID = prev
		}
	}
	d.pendingEvents = nil
}

func (d *domWasm) cleanupListeners(id string) {
	var keysToRemove []string
	compIndex := -1
	for i, item := range d.componentListeners {
		if item.id == id {
			keysToRemove = item.keys
			compIndex = i
			break
		}
	}

	if compIndex != -1 {
		for _, key := range keysToRemove {
			// Find and remove from eventFuncs
			for i := 0; i < len(d.eventFuncs); i++ {
				ef := d.eventFuncs[i]
				if ef.key == key {
					// Split key into id::type
					parts := d.splitEventKey(key)
					if len(parts) == 2 && !ef.val.IsNull() && !ef.val.IsUndefined() {
						eventType := parts[1]
						ef.val.Call("removeEventListener", eventType, ef.fn)
					}
					ef.fn.Release()

					// Remove from slice
					lastIdx := len(d.eventFuncs) - 1
					d.eventFuncs[i] = d.eventFuncs[lastIdx]
					d.eventFuncs = d.eventFuncs[:lastIdx]
					i--
				}
			}
		}
		// Remove from componentListeners
		lastIdx := len(d.componentListeners) - 1
		d.componentListeners[compIndex] = d.componentListeners[lastIdx]
		d.componentListeners = d.componentListeners[:lastIdx]
	}
}

func (d *domWasm) wireBindings(id string) {
	// Use the root stored during the first Render() call so IDs match the DOM.
	// Calling Render() again would generate new auto-IDs that don't exist in the DOM,
	// making all BindText/BindAttr/BindChildren subscriptions target phantom elements.
	if root, ok := d.loadRoot(id); ok {
		d.wireElementBindings(root, id)
		return
	}

	// Fallback for elementNode / *Element components (no ViewRenderer).
	var component Component
	for _, item := range d.mountedComponents {
		if item.id == id {
			component = item.comp
			break
		}
	}
	if component == nil {
		return
	}
	if en, ok := component.(elementNode); ok {
		d.wireElementBindings(en.AsElement(), id)
	} else if el, ok := component.(*Element); ok {
		d.wireElementBindings(el, id)
	}
}

// boolPropName maps a boolean content attribute to its live IDL property name.
// These properties drift from the content attribute after user interaction, so a
// signal-driven attrbool binding must set the property, not just the attribute.
func boolPropName(attr string) (string, bool) {
	switch attr {
	case "checked":
		return "checked", true
	case "disabled":
		return "disabled", true
	case "selected":
		return "selected", true
	case "multiple":
		return "multiple", true
	case "open":
		return "open", true
	case "hidden":
		return "hidden", true
	case "readonly":
		return "readOnly", true
	default:
		return "", false
	}
}

func (d *domWasm) wireElementBindings(el *Element, ownerID string) {
	if el == nil {
		return
	}
	if el.autofocus {
		if ref, ok := d.Get(el.id); ok {
			// Focus iff nothing else is focused
			activeEl := d.document.Get("activeElement")
			if activeEl.IsNull() || activeEl.IsUndefined() || activeEl.Get("tagName").String() == "BODY" {
				ref.Focus()
			}
		}
	}

	for _, b := range el.bindings {
		b := b
		ref, ok := d.Get(el.id)
		if !ok {
			continue
		}

		var updater func()
		switch b.kind {
		case "text":
			updater = func() {
				val := ""
				if b.signal != nil {
					if sig, ok := b.signal.(*SignalString); ok {
						val = sig.Get()
					}
				} else if b.fnString != nil {
					val = b.fnString()
				}
				ref.SetText(val)
				if d.devMode {
					d.Log("[dom] patch #"+el.id+" textContent:", val)
				}
			}
		case "attr":
			updater = func() {
				val := ""
				if b.signal != nil {
					if sig, ok := b.signal.(*SignalString); ok {
						val = sig.Get()
					}
				} else if b.fnString != nil {
					val = b.fnString()
				}
				ref.SetAttr(b.name, val)
				if d.devMode {
					d.Log("[dom] patch #"+el.id+" attr "+b.name+":", val)
				}
			}
		case "styleprop":
			updater = func() {
				val := ""
				if b.signal != nil {
					if sig, ok := b.signal.(*SignalString); ok {
						val = sig.Get()
					}
				} else if b.fnString != nil {
					val = b.fnString()
				}
				styleObj := ref.(*elementWasm).val.Get("style")
				if val == "" {
					styleObj.Call("removeProperty", b.name)
				} else {
					styleObj.Call("setProperty", b.name, val)
				}
				if d.devMode {
					d.Log("[dom] patch #"+el.id+" style "+b.name+":", val)
				}
			}
		case "class":
			updater = func() {
				on := false
				if b.signal != nil {
					if sig, ok := b.signal.(*SignalBool); ok {
						on = sig.Get()
					}
				} else if b.fnBool != nil {
					on = b.fnBool()
				}
				if on {
					ref.(*elementWasm).val.Get("classList").Call("add", b.name)
				} else {
					ref.(*elementWasm).val.Get("classList").Call("remove", b.name)
				}
				if d.devMode {
					d.Log("[dom] patch #"+el.id+" class "+b.name+":", on)
				}
			}
		case "attrbool":
			hasPrev := false
			prev := false
			prop, isFormProp := boolPropName(b.name)
			updater = func() {
				on := false
				if b.signal != nil {
					if sig, ok := b.signal.(*SignalBool); ok {
						on = sig.Get()
					}
				} else if b.fnBool != nil {
					on = b.fnBool()
				}
				if !isFormProp && hasPrev && on == prev {
					return
				}
				if !hasPrev || on != prev {
					hasPrev = true
					prev = on
					if isAriaToken(b.name) {
						ref.SetAttr(b.name, ariaValue(on))
					} else if on {
						ref.SetAttr(b.name, "")
					} else {
						ref.RemoveAttr(b.name)
					}
				}
				// Boolean form attributes (checked, disabled, selected, ...) have a live
				// IDL property that does NOT follow the content attribute once the user has
				// interacted with the control. Setting only the attribute leaves the property
				// stale: e.g. a checkbox bound to a signal stays .checked==true after the
				// attribute is removed, so the next user click toggles property→false and the
				// "change" event reports the wrong state (requiring a second click). Keep the
				// property in sync explicitly.
				if isFormProp {
					ref.(*elementWasm).val.Set(prop, on)
				}
				if d.devMode {
					d.Log("[dom] patch #"+el.id+" attrbool "+b.name+":", on)
				}
			}
		case "state":
			hasPrev := false
			prev := false
			updater = func() {
				on := false
				if b.signal != nil {
					if sig, ok := b.signal.(*SignalBool); ok {
						on = sig.Get()
					}
				} else if b.fnBool != nil {
					on = b.fnBool()
				}
				if hasPrev && on == prev {
					return
				}
				hasPrev = true
				prev = on
				if on {
					ref.SetAttr(b.state.Key(), b.state.Value())
				} else {
					ref.RemoveAttr(b.state.Key())
				}
				if d.devMode {
					d.Log("[dom] patch #"+el.id+" state "+b.state.Key()+":", on)
				}
			}
		case "value":
			// Two-way binding
			if b.signal == nil {
				continue
			}
			sig, ok := b.signal.(*SignalString)
			if !ok {
				continue
			}

			// Check if element is input/textarea
			tagName := ref.(*elementWasm).val.Get("tagName").String()
			if tagName != "INPUT" && tagName != "TEXTAREA" {
				if d.devMode {
					d.Log("webtyp/dom: Bind used on non-input element:", tagName)
				}
			}

			updater = func() {
				val := sig.Get()
				// The field always shows its signal, focused or not: a value the program sets (another record loaded)
				// must reach the field the person stands in, or the screen and the signal disagree and the next save
				// sends what the screen shows. Typing does not jump the cursor: OnInput below already put the field's
				// own text in the signal, so the two are equal and nothing is written back.
				if ref.Value() != val {
					ref.SetValue(val)
				}
			}

			// Listen for input changes
			ref.OnInput(func(e Event) {
				sig.Set(ref.Value())
			})
		case "children":
			sig, ok := b.signal.(*SignalNodes)
			if !ok {
				continue
			}
			// Rows already present in the signal at first render are serialized
			// straight into the parent's HTML (see the "children" case in
			// renderToHTML) and never pass through reconcileChildren, so their own
			// nested bindings (BindClass/BindText/…) would be left unwired — the
			// row appears but never reacts. Wire them now, using el.id as the owner
			// exactly like reconcileChildren does for rows it inserts later.
			for _, n := range sig.Get() {
				d.wireElementBindings(n, el.id)
			}
			updater = func() {
				d.reconcileChildren(el.id, sig.Get())
			}
		}

		if updater != nil {
			if b.signal != nil {
				unsub := b.signal.subscribe(updater)
				d.unsubs = append(d.unsubs, struct {
					id    string
					unsub func()
				}{ownerID, unsub})
			} else if b.fnString != nil || b.fnBool != nil {
				// Use tracker for computed bindings
				t := &tracker{}
				prev := currentTracker
				currentTracker = t
				updater() // Initial run to track
				currentTracker = prev

				for _, s := range t.signals {
					unsub := s.subscribe(updater)
					d.unsubs = append(d.unsubs, struct {
						id    string
						unsub func()
					}{ownerID, unsub})
				}
			}
		}
	}

	for _, child := range el.children {
		if childEl, ok := child.(*Element); ok {
			d.wireElementBindings(childEl, ownerID)
		}
	}
}

func (d *domWasm) cleanupSignalSubscriptions(id string) {
	for i := 0; i < len(d.unsubs); i++ {
		if d.unsubs[i].id == id {
			d.unsubs[i].unsub()
			d.unsubs = append(d.unsubs[:i], d.unsubs[i+1:]...)
			i--
		}
	}
}

func (d *domWasm) runCleanups(id string) {
	for i := 0; i < len(d.cleanups); i++ {
		if d.cleanups[i].id == id {
			d.cleanups[i].fn()
			d.cleanups = append(d.cleanups[:i], d.cleanups[i+1:]...)
			i--
		}
	}
}

// reconcileKey is the attribute reconcileChildren stamps on every keyed node
// it creates (see the observer in renderToHTML): the DOM does not retain
// Element.key, so the next update could only match by id — and an id is
// minted per render while a key is stable per record, which is exactly how
// rows stopped matching and stale nodes survived growth.
const reconcileKey = "data-key"

// reconcileChildKey reads the reconcile key stamped at creation. "" marks a
// node this reconciler does not manage: static content sharing the parent,
// or a row whose author gave it neither key nor id (devMode warns about
// those on the way in). Unmanaged nodes are never matched and never removed:
// deleting one could erase static chrome, while a keyed list — the only
// shape with an identity to reconcile — is handled exactly.
func reconcileChildKey(node js.Value) string {
	v := node.Call("getAttribute", reconcileKey)
	if v.IsNull() || v.IsUndefined() {
		return ""
	}
	return v.String()
}

// reconcileNodeKey derives the identity reconcileChildren matches on: the
// author's key, else the element id (the explicit-ID shape), else "".
//
// The caller mints a volatile id before matching when this returns "", so
// here it stays pure — no mutation, no allocation — and every loop below can
// recompute it instead of storing a key slice.
func reconcileNodeKey(n *Element) string {
	if n.key != "" {
		return n.key
	}
	return n.id
}

func (d *domWasm) reconcileChildren(parentID string, newNodes []*Element) {
	parent, ok := d.Get(parentID)
	if !ok {
		return
	}
	parentVal := parent.(*elementWasm).val

	// Dev mode key validation
	if d.devMode {
		keys := make([]string, 0, len(newNodes))
		for _, n := range newNodes {
			if n.key == "" && n.id == "" {
				d.Log("webtyp/dom: row in BindChildren has no key/id (volatile identity)")
			}
			key := n.key
			if key == "" {
				key = n.id
			}
			for _, existingKey := range keys {
				if key != "" && existingKey == key {
					d.Log("webtyp/dom: duplicate key in BindChildren:", key)
				}
			}
			keys = append(keys, key)
		}
	}

	// Keyed reconcile: for each new node, reuse the live child stamped with
	// the same key (moved into place) or create it at its position. Nodes
	// are matched by key ONLY — never by DOM id, which renderToHTML mints
	// fresh per render. Linear scans, no maps and no key slices: reconciled
	// lists hold tens of rows, and maps bloat the TinyGo binary this package
	// ships in. No per-update heap either: positions before i are final
	// (placed by earlier iterations and never touched again), so the scan
	// starts at i — which is also what consumes matches, letting duplicate
	// keys mount deterministically in order instead of sharing one node.
	var comps []Component
	var fresh []*Element // the nodes created by this update, wired once the ones leaving are gone
	for i, n := range newNodes {
		if reconcileNodeKey(n) == "" {
			n.id = generateID()
		}
		key := reconcileNodeKey(n)
		var found js.Value
		kids := parentVal.Get("children")
		for j := i; j < kids.Get("length").Int(); j++ {
			cand := kids.Call("item", j)
			if reconcileChildKey(cand) != key {
				continue
			}
			found = cand
			break
		}

		if !found.IsUndefined() && !found.IsNull() {
			// Move to position i when it is not already there.
			live := parentVal.Get("children")
			if i < live.Get("length").Int() {
				if !live.Call("item", i).Equal(found) {
					parentVal.Call("insertBefore", found, live.Call("item", i))
				}
			} else {
				parentVal.Call("appendChild", found)
			}
		} else {
			// Create and insert at position i via buildNode (no innerHTML).
			newNode := d.buildNode(n, &comps, parentID, false)
			live := parentVal.Get("children")
			if i < live.Get("length").Int() {
				parentVal.Call("insertBefore", newNode, live.Call("item", i))
			} else {
				parentVal.Call("appendChild", newNode)
			}
			// No consumed bookkeeping: the node lands at position i, so the
			// positional scan already skips it for every later row.
			fresh = append(fresh, n)
		}
	}

	// Remove live children this update no longer names — stamped nodes only.
	// Membership, not trim-from-end: trimming the end after appending
	// destroyed freshly created nodes and kept stale ones whenever the list
	// grew, surfacing as duplicated rows with unreachable records. New keys
	// are recomputed per candidate (no stored slice); the loops stay linear.
	for {
		kids := parentVal.Get("children")
		removed := false
		for j := 0; j < kids.Get("length").Int(); j++ {
			cand := kids.Call("item", j)
			k := reconcileChildKey(cand)
			if k == "" {
				continue
			}
			keep := false
			for _, n := range newNodes {
				if reconcileNodeKey(n) == k {
					keep = true
					break
				}
			}
			if !keep {
				id := cand.Get("id").String()
				d.unmountComponentsInside(cand)
				cand.Call("remove")
				d.cleanupListeners(id)
				d.cleanupSignalSubscriptions(id)
				d.runCleanups(id)
				removed = true
				break
			}
		}
		if !removed {
			break
		}
	}

	// Bindings find their node by id. While the old child was still in the page, an anchor both share
	// (Attr("id", "about")) led to the old one, and the new one never changed again.
	for _, n := range fresh {
		d.wireElementBindings(n, parentID)
	}
	d.wirePendingEvents()
	for _, c := range comps {
		// Tracked like a component of the first render, so the node that holds it unmounts it when it leaves
		// (unmountComponentsInside): its cleanups run and it is initialised again if it comes back.
		d.trackComponent(c)
		d.mountRecursive(c)
	}
}

// Show mounts the subtree returned by build only when cond is true,
// and unmounts it from the DOM when false.
// The builder function is invoked lazily on demand.
// The container is a <slot>: outside a shadow tree it is display: contents, so it adds no box and no gap.
func Show(cond *SignalBool, build func() *Element) *Element {
	nodes := NewNodes()
	if cond.Get() {
		nodes.Set([]*Element{build()})
	}
	container := NewElement("slot").BindChildren(nodes)

	updater := func() {
		if cond.Get() {
			nodes.Set([]*Element{build()})
		} else {
			nodes.Set(nil)
		}
	}
	unsub := cond.subscribe(updater)

	// Register unsub to be called when container is unmounted
	instance.(*domWasm).unsubs = append(instance.(*domWasm).unsubs, struct {
		id    string
		unsub func()
	}{container.GetID(), unsub})

	return container
}

func (d *domWasm) splitEventKey(key string) []string {
	// Simple manual split to avoid importing strings just for this
	for i := 0; i < len(key)-1; i++ {
		if key[i] == ':' && key[i+1] == ':' {
			return []string{key[:i], key[i+2:]}
		}
	}
	return nil
}

// OnHashChange registers a listener for window.hashchange.
func (d *domWasm) OnHashChange(handler func(hash string)) {
	fn := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		handler(d.GetHash())
		return nil
	})
	js.Global().Get("window").Call("addEventListener", "hashchange", fn)
}

// OnScrollCapture registers the listener on document with capture=true, allowing
// observation of descendant scrolls: scroll events do not bubble, but propagate
// down during the capture phase.
func (d *domWasm) OnScrollCapture(handler func(scrollTop float64)) {
	fn := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		target := args[0].Get("target")
		// document.scrollingElement when the element scrolling is the document itself:
		// in that case target is Document, which lacks scrollTop.
		top := target.Get("scrollTop")
		if top.IsUndefined() || top.IsNull() {
			top = js.Global().Get("document").Get("scrollingElement").Get("scrollTop")
		}
		handler(top.Float())
		return nil
	})
	js.Global().Get("document").Call("addEventListener", "scroll", fn, true)
}

// userActivityEvents is the set of events indicating user presence. pointermove
// and pointerdown cover mouse, touch, and stylus with one listener each — no
// separate mousemove/touchstart needed. wheel is included because a page scrolled
// to the bottom continues emitting wheel without scroll: the user is present even
// if nothing moves.
//
// Does NOT include visibilitychange: a visible tab is not a present user, and
// returning to a tab is not in-page activity. Likewise for window focus/blur.
const userActivityEventName = "webtyp:activity"

var userActivityEvents = []string{"pointermove", "pointerdown", "keydown", "wheel", "scroll", userActivityEventName}

// userActivityThrottleMs is the minimum window between handler invocations.
const userActivityThrottleMs = 1000

// userActivityBroadcastMs throttles cross-tab presence broadcasts.
const userActivityBroadcastMs = 5000

// OnUserActivity — see the package-level function of the same name.
func (d *domWasm) OnUserActivity(handler func()) {
	// last is per-registration, not singleton: two calls to OnUserActivity
	// must have independent throttling windows, or each handler would only receive
	// a fraction of pulses. It is not global mutable state — closes over with listener.
	last := -float64(userActivityThrottleMs)
	lastBroadcast := -float64(userActivityBroadcastMs)

	var ch js.Value
	if bc := js.Global().Get("BroadcastChannel"); bc.Truthy() {
		ch = bc.New(userActivityEventName)
		ch.Set("onmessage", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
			handler()
			return nil
		}))
	}

	// A single js.Func for all events so they share the window and a click
	// during a mouse move doesn't trigger two pulses.
	fn := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		now := args[0].Get("timeStamp").Float()
		if now-last < userActivityThrottleMs {
			return nil
		}
		last = now
		if ch.Truthy() && now-lastBroadcast >= userActivityBroadcastMs {
			lastBroadcast = now
			ch.Call("postMessage", 1)
		}
		handler()
		return nil
	})

	// capture: scroll does not bubble, and capture allows the document to observe any
	// descendant. passive: handler never calls preventDefault, allowing browser scrolling
	// without waiting for Go.
	opts := d.objectCtor.New()
	opts.Set("capture", true)
	opts.Set("passive", true)

	for _, ev := range userActivityEvents {
		d.document.Call("addEventListener", ev, fn, opts)
	}
}

// ReportUserActivity — see the package-level function of the same name.
func (d *domWasm) ReportUserActivity() {
	if evCtor := js.Global().Get("Event"); evCtor.Truthy() {
		d.document.Call("dispatchEvent", evCtor.New(userActivityEventName))
	}
}

// GetHash returns current window.location.hash.
func (d *domWasm) GetHash() string {
	return js.Global().Get("location").Get("hash").String()
}

// SetHash updates window.location.hash.
func (d *domWasm) SetHash(hash string) {
	js.Global().Get("location").Set("hash", hash)
}

func (d *domWasm) GetQuery(key string) (string, bool) {
	params := js.Global().Get("URLSearchParams").New(js.Global().Get("location").Get("search"))
	if !params.Call("has", key).Bool() {
		return "", false
	}
	return params.Call("get", key).String(), true
}

func (d *domWasm) ClearQuery() {
	loc := js.Global().Get("location")
	that := loc.Get("pathname").String() + loc.Get("hash").String()
	js.Global().Get("history").Call("replaceState", js.Null(), "", that)
}

func (d *domWasm) NavigatePost(url string, fields []fmt.KeyValue) {
	doc := js.Global().Get("document")
	form := doc.Call("createElement", "form")
	form.Set("method", "post")
	form.Set("action", url)
	form.Get("style").Set("display", "none")

	for _, f := range fields {
		input := doc.Call("createElement", "input")
		input.Set("type", "hidden")
		input.Set("name", f.Key)
		input.Set("value", f.Value)
		form.Call("appendChild", input)
	}

	doc.Get("body").Call("appendChild", form)
	form.Call("submit")
}

func (d *domWasm) Navigate(url string) {
	doc := js.Global().Get("document")
	a := doc.Call("createElement", "a")
	a.Set("href", url)
	a.Get("style").Set("display", "none")
	doc.Get("body").Call("appendChild", a)
	a.Call("click")
}
