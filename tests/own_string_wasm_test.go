//go:build wasm

package dom_test

import (
	"testing"

	. "webtyp.com/dom"
	"webtyp.com/dom/domtest"
)

// htmlByString writes its own HTML and has no Render: in the browser dom would draw its embedded, empty Element.
type htmlByString struct{ Element }

func (c *htmlByString) String() string { return `<div id="own-string">content</div>` }

func TestOwnString_WithoutRenderFailsLoudly(t *testing.T) {
	domtest.Mount(t, "own-string-root")
	defer func() {
		if recover() == nil {
			t.Fatal("a String() that dom would ignore must fail, not draw an empty element")
		}
	}()
	Render("own-string-root", &htmlByString{})
}
