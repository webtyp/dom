package dom

import (
	"webtyp.com/escape"
	"webtyp.com/fmt"
)

type childRenderer func(Component) string

type elementObserver func(*Element)

// errChildrenBesideBinding is the panic text when an element has both BindChildren and
// static Child(...) content: its signal owns the children.
const errChildrenBesideBinding = "dom: this element uses BindChildren and also has Child(...) content — the signal owns the children: put the first nodes in the signal (NewNodes(...) or Set(...) before rendering) instead of Child(...)"

// serializeElement renders an Element tree into an HTML string.
// renderChild resolves Component children to HTML (SSR vs WASM lifecycle tracking).
// observer is an optional callback invoked for each Element in the tree (used by WASM to collect pending events).
func serializeElement(el *Element, renderChild childRenderer, observer ...elementObserver) string {
	if el == nil {
		return ""
	}
	beginPass()
	defer endPass()

	var obs elementObserver
	if len(observer) > 0 {
		obs = observer[0]
	}

	// One fmt.Builder for the whole tree, not one string per node glued
	// together with +=: string is immutable, so s += x reallocates and
	// recopies everything s already holds, every time — for a tree with N
	// bytes of total output that is O(N²) copying, not O(N), because every
	// parent re-copies the already-serialized text of all its children each
	// time it appends the next one. fmt.Builder (this package's answer to
	// strings.Builder — dom/AGENTS.md bans the stdlib one) grows one buffer
	// amortized and pays for the copy once.
	b := fmt.Convert()
	writeElement(b, el, renderChild, obs)
	return b.String()
}

type resolvedElement struct {
	classes          []string
	attrs            []fmt.KeyValue
	styles           []fmt.KeyValue
	textContent      string
	hasTextContent   bool
	boundChildren    []*Element
	hasBoundChildren bool
}

// evalBindings resolves el's static attributes/classes together with the initial values of its bindings.
func evalBindings(el *Element, stampChildIDs bool) resolvedElement {
	res := resolvedElement{
		classes: append([]string(nil), el.classes...),
		attrs:   append([]fmt.KeyValue(nil), el.attrs...),
		styles:  append([]fmt.KeyValue(nil), el.styles...),
	}

	for _, bind := range el.bindings {
		switch bind.kind {
		case "text":
			if bind.signal != nil {
				if sig, ok := bind.signal.(*SignalString); ok {
					res.textContent = sig.Get()
				}
			} else if bind.fnString != nil {
				res.textContent = bind.fnString()
			}
			res.hasTextContent = true
		case "attr":
			val := ""
			if bind.signal != nil {
				if sig, ok := bind.signal.(*SignalString); ok {
					val = sig.Get()
				}
			} else if bind.fnString != nil {
				val = bind.fnString()
			}
			found := false
			for i, attr := range res.attrs {
				if attr.Key == bind.name {
					res.attrs[i].Value = val
					found = true
					break
				}
			}
			if !found {
				res.attrs = append(res.attrs, fmt.KeyValue{Key: bind.name, Value: val})
			}
		case "styleprop":
			val := ""
			if bind.signal != nil {
				if sig, ok := bind.signal.(*SignalString); ok {
					val = sig.Get()
				}
			} else if bind.fnString != nil {
				val = bind.fnString()
			}
			found := false
			for i, st := range res.styles {
				if st.Key == bind.name {
					res.styles[i].Value = val
					found = true
					break
				}
			}
			if !found {
				res.styles = append(res.styles, fmt.KeyValue{Key: bind.name, Value: val})
			}
		case "class":
			on := false
			if bind.signal != nil {
				if sig, ok := bind.signal.(*SignalBool); ok {
					on = sig.Get()
				}
			} else if bind.fnBool != nil {
				on = bind.fnBool()
			}
			if on {
				res.classes = append(res.classes, bind.name)
			}
		case "attrbool":
			on := false
			if bind.signal != nil {
				if sig, ok := bind.signal.(*SignalBool); ok {
					on = sig.Get()
				}
			} else if bind.fnBool != nil {
				on = bind.fnBool()
			}
			if isAriaToken(bind.name) {
				res.attrs = append(res.attrs, fmt.KeyValue{Key: bind.name, Value: ariaValue(on)})
			} else if on {
				res.attrs = append(res.attrs, fmt.KeyValue{Key: bind.name, Value: ""})
			}
		case "state":
			on := false
			if bind.signal != nil {
				if sig, ok := bind.signal.(*SignalBool); ok {
					on = sig.Get()
				}
			} else if bind.fnBool != nil {
				on = bind.fnBool()
			}
			if on {
				res.attrs = append(res.attrs, fmt.KeyValue{Key: bind.state.Key(), Value: bind.state.Value()})
			}
		case "value":
			val := ""
			if bind.signal != nil {
				if sig, ok := bind.signal.(*SignalString); ok {
					val = sig.Get()
				}
			}
			res.attrs = append(res.attrs, fmt.KeyValue{Key: "value", Value: val})
		case "children":
			// The signal owns the element's children, on the server and in the
			// browser alike: both render exactly sig.Get().
			if sig, ok := bind.signal.(*SignalNodes); ok {
				rows := sig.Get()
				if stampChildIDs {
					// In the browser every row gets an identity, as
					// reconcileChildren gives the rows it inserts: a row drawn
					// here without one carries no reconcile mark, so the next
					// update could never remove it.
					for _, n := range rows {
						if n.key == "" && n.id == "" {
							n.id = generateID()
						}
					}
				}
				res.boundChildren = append(res.boundChildren, rows...)
			}
			res.hasBoundChildren = true
		}
	}

	if res.hasBoundChildren && len(el.children) > 0 {
		panic(errChildrenBesideBinding)
	}
	return res
}

// writeElement appends el's HTML to b. obs is nil on the SSR path and
// non-nil on WASM (see serializeElement) — hasObserver below is exactly the
// old "was an observer passed" check, just derived from a plain nil check
// now that obs is no longer a variadic slice at this layer.
func writeElement(b *fmt.Builder, el *Element, renderChild childRenderer, obs elementObserver) {
	if el == nil {
		return
	}

	hasObserver := obs != nil

	// Auto-generating an id for a bound/eventful element only matters where
	// something will later look that id up in a live DOM to patch or wire it
	// — the WASM path, signaled by the presence of an observer (it collects
	// pending events for exactly that purpose). SSR has no live DOM: gating
	// this on hasObserver keeps it out of that path, where it used to leak
	// into elementToHTML/(*Element).String() after unifying the two
	// serializers, minting a fresh id on every render of the same tree and
	// making SSR output for any bound element non-deterministic.
	//
	// A KEYED element joins that list for the same reason: Key is the author's
	// identity contract, and (*Element).Ref resolves the live node through the
	// id dom put on it here. Without an id a keyed element is unreachable and
	// Ref would answer a silent false. Still inside the hasObserver gate — SSR
	// emits no id for a key, so (*Element).String stays byte-identical across
	// renders.
	if hasObserver {
		if (len(el.events) > 0 || len(el.bindings) > 0 || el.autofocus || el.key != "") && el.id == "" {
			el.id = generateID()
		}
		obs(el)
	}

	b.WriteString("<").WriteString(el.tag)
	if el.id != "" {
		claimID(el.id, el.tag)
		b.WriteString(" id='").WriteString(escape.HTML(el.id)).WriteString("'")
	}

	res := evalBindings(el, hasObserver)

	if len(res.classes) > 0 {
		b.WriteString(" class='")
		for i, c := range res.classes {
			if i > 0 {
				b.WriteString(" ")
			}
			b.WriteString(escape.HTML(c))
		}
		b.WriteString("'")
	}
	for _, attr := range res.attrs {
		b.WriteString(" ").WriteString(escape.HTML(attr.Key)).
			WriteString("='").WriteString(escape.HTML(attr.Value)).WriteString("'")
	}
	b.WriteString(">")
	if el.void {
		return
	}

	if res.hasTextContent {
		b.WriteString(escape.HTML(res.textContent))
	} else {
		for _, node := range res.boundChildren {
			writeElement(b, node, renderChild, obs)
		}
		for _, child := range el.children {
			switch v := child.(type) {
			case *Element:
				writeElement(b, v, renderChild, obs)
			case TrustedHTML:
				b.WriteString(string(v))
			case string:
				b.WriteString(escape.HTML(v))
			case Component:
				b.WriteString(renderChild(v))
			default:
				b.WriteString(escape.HTML(fmt.Sprint(v)))
			}
		}
	}
	b.WriteString("</").WriteString(el.tag).WriteString(">")
}
