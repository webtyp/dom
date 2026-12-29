//go:build wasm

package dom_test

import (
	"testing"
	"webtyp.com/js"

	. "webtyp.com/dom"
	"webtyp.com/dom/domtest"
)

// BindTextComp — regression: wireBindings called Render() a second time,
// producing new auto-IDs that don't match the DOM, so BindText subscriptions
// silently targeted phantom elements and the DOM never updated on signal.Set().
type BindTextComp struct {
	Element
	label *SignalString
}

func (c *BindTextComp) Init(_ Ctx) { c.label = NewString("initial") }
func (c *BindTextComp) Render() *Element {
	return NewElement("div").ID(c.GetID()).
		Child(NewElement("span").ID("btc-span").BindText(c.label))
}

func TestBindText_UpdatesDOM(t *testing.T) {
	domtest.Mount(t, "bind-root")
	comp := &BindTextComp{}
	comp.SetID("btc-root")
	if err := Render("bind-root", comp); err != nil {
		t.Fatalf("Render: %v", err)
	}

	if got := domtest.Text("#btc-span"); got != "initial" {
		t.Fatalf("before Set: want 'initial', got %q", got)
	}

	comp.label.Set("updated")

	if got := domtest.Text("#btc-span"); got != "updated" {
		t.Errorf("after Set: want 'updated', got %q — BindText subscription targeting wrong ID (double-Render bug)", got)
	}
}

// CheckboxComp — regression: BindAttrBool("checked", sig) only set the content
// attribute. After a user toggles the checkbox, the live `.checked` IDL property
// no longer follows the attribute, so sig.Set(false) left the property stale at
// true. The next user click then toggled property→false and the "change" event
// reported the wrong state, so a CSS/JS toggle driven by the checkbox needed a
// second click to react ("works on the second time").
type CheckboxComp struct {
	Element
	open *SignalBool
}

func (c *CheckboxComp) Init(_ Ctx) { c.open = NewBool(true) }
func (c *CheckboxComp) Render() *Element {
	return NewElement("input").ID("cbx").Attr("type", "checkbox").
		BindAttrBool("checked", c.open)
}

func TestBindAttrBool_SyncsCheckedProperty(t *testing.T) {
	domtest.Mount(t, "bind-root")
	comp := &CheckboxComp{}
	comp.SetID("cbx-root")
	if err := Render("bind-root", comp); err != nil {
		t.Fatalf("Render: %v", err)
	}

	cbx := js.Global().Get("document").Call("getElementById", "cbx")
	if !cbx.Get("checked").Bool() {
		t.Fatalf("initial: .checked property want true, got false")
	}

	comp.open.Set(false)

	if cbx.Get("checked").Bool() {
		t.Errorf("after Set(false): .checked property still true — attrbool binding did not sync the live property (would require a second user click to toggle)")
	}
}

// ChildBindComp / ParentWithChild — regression: child components embedded
// inside a parent's Render() never had wireBindings called for them, so their
// BindText/BindAttr bindings were never wired and signals had no DOM effect.
type ChildBindComp struct {
	Element
	value *SignalString
}

func (c *ChildBindComp) Init(_ Ctx) { c.value = NewString("child-initial") }
func (c *ChildBindComp) Render() *Element {
	return NewElement("p").ID(c.GetID()).
		Child(NewElement("span").ID("cbc-span").BindText(c.value))
}

type ParentWithChild struct {
	Element
	child ChildBindComp
}

func (p *ParentWithChild) Render() *Element {
	p.child.SetID("cbc-p")
	return NewElement("div").ID(p.GetID()).Child(&p.child)
}

func TestBindText_ChildComponent_UpdatesDOM(t *testing.T) {
	domtest.Mount(t, "bind-root")
	parent := &ParentWithChild{}
	parent.SetID("pwc-root")
	if err := Render("bind-root", parent); err != nil {
		t.Fatalf("Render: %v", err)
	}

	if got := domtest.Text("#cbc-span"); got != "child-initial" {
		t.Fatalf("before Set: want 'child-initial', got %q", got)
	}

	parent.child.value.Set("child-updated")

	if got := domtest.Text("#cbc-span"); got != "child-updated" {
		t.Errorf("after Set: want 'child-updated', got %q — child component bindings not wired (mountRecursive missing wireBindings)", got)
	}
}

// AriaComp — an ARIA state is a token ("true"/"false"), never an HTML boolean: aria-selected="" is not "true" to a
// screen reader, and removing it on false says "not selectable" instead of "not selected".
type AriaComp struct {
	Element
	on *SignalBool
}

func (c *AriaComp) Init(_ Ctx) { c.on = NewBool(true) }
func (c *AriaComp) Render() *Element {
	return NewElement("div").ID("aria-opt").Attr("role", "option").BindAttrBool("aria-selected", c.on)
}

func TestBindAttrBool_AriaWritesTrueOrFalse(t *testing.T) {
	domtest.Mount(t, "aria-root")
	comp := &AriaComp{}
	comp.SetID("aria-comp")
	if err := Render("aria-root", comp); err != nil {
		t.Fatalf("Render: %v", err)
	}
	opt := js.Global().Get("document").Call("getElementById", "aria-opt")
	if got := opt.Call("getAttribute", "aria-selected").String(); got != "true" {
		t.Fatalf("on: want aria-selected=\"true\", got %q", got)
	}
	comp.on.Set(false)
	if got := opt.Call("getAttribute", "aria-selected"); got.IsNull() || got.String() != "false" {
		t.Errorf("off: want aria-selected=\"false\", got %v", got)
	}
}
