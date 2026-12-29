//go:build wasm

package dom_test

import (
	"testing"

	. "webtyp.com/dom"
	"webtyp.com/dom/domtest"
)

// embedOnly is a component with no Render of its own: its tree is the Element it embeds.
type embedOnly struct{ Element }

type embedParent struct {
	Element
	child *embedOnly
}

func (p *embedParent) Render() *Element { return NewElement("div").Child(p.child) }

// A component that only embeds Element is live like any other: it redraws when its signal changes and its handlers
// run. Without it the component was inserted as plain text of HTML, silently dead.
func TestEmbedded_ChildComponentIsLive(t *testing.T) {
	domtest.Mount(t, "embed-root")
	nodes := NewNodes()
	clicks := 0
	child := &embedOnly{}
	child.Element = *NewElement("section").
		Child(NewElement("button").ID("embed-btn").OnClick(func(Event) { clicks++ })).
		Child(NewElement("div").BindChildren(nodes))

	if err := Render("embed-root", &embedParent{child: child}); err != nil {
		t.Fatalf("Render: %v", err)
	}
	nodes.Set([]*Element{NewElement("p").Key("late").Text("late")})
	domtest.Fire("#embed-btn", "click")

	if got := domtest.Text("#embed-root p"); got != "late" {
		t.Errorf("data set after render is not on screen: %q", got)
	}
	if clicks != 1 {
		t.Errorf("click handler ran %d times, want 1", clicks)
	}
}
