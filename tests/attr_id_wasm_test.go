//go:build wasm

package dom_test

import (
	"testing"

	. "webtyp.com/dom"
	"webtyp.com/dom/domtest"
)

type attrIDSection struct {
	Element
	label  *SignalString
	clicks int
}

func (s *attrIDSection) Render() *Element {
	return NewElement("section").Attr("id", "about").
		BindText(s.label).
		OnClick(func(Event) { s.clicks++ })
}

// An element that names its id with Attr("id", …) (a section with an anchor) stays live. The attribute used to replace
// the id dom finds the node by, so its handlers and bindings did nothing and nobody was told.
func TestAttrID_KeepsEventsAndBindingsLive(t *testing.T) {
	domtest.Mount(t, "attr-id-root")
	section := &attrIDSection{label: NewString("before")}
	if err := Render("attr-id-root", section); err != nil {
		t.Fatalf("Render: %v", err)
	}
	section.label.Set("after")
	domtest.Fire("#about", "click")

	if section.clicks != 1 {
		t.Errorf("click handler ran %d times, want 1", section.clicks)
	}
	if got := domtest.Text("#about"); got != "after" {
		t.Errorf("the binding did not reach the live node: %q", got)
	}
}

type redrawnPage struct {
	Element
	nodes *SignalNodes
	title *SignalString
}

func (p *redrawnPage) Render() *Element {
	return NewElement("div").Child(NewElement("div").BindChildren(p.nodes))
}

func (p *redrawnPage) draw() {
	p.nodes.Set([]*Element{NewElement("main").
		Child(NewElement("section").Attr("id", "draft").BindText(p.title))})
}

// A page drawn again holds, for a moment, two elements with the same anchor: the new one and the one leaving. The
// bindings of the new page went to the one leaving, so after the first redraw its sections never changed again.
func TestAttrID_BindingsFollowARedraw(t *testing.T) {
	domtest.Mount(t, "attr-id-root")
	page := &redrawnPage{nodes: NewNodes(), title: NewString("before")}
	page.draw()
	if err := Render("attr-id-root", page); err != nil {
		t.Fatalf("Render: %v", err)
	}
	page.draw()
	page.title.Set("after")
	if got := domtest.Text("#draft"); got != "after" {
		t.Errorf("the section on screen shows %q after the page was drawn again, want the new title", got)
	}
}
