package dom

import (
	"testing"

	"webtyp.com/fmt"
)

func TestElementSetAttr(t *testing.T) {
	el := (&Element{tag: "div"}).Set(fmt.KeyValue{Key: "class", Value: "my-class"}, fmt.KeyValue{Key: "data-test", Value: "val"})
	html := elementToHTML(el)
	expected := "<div class='my-class' data-test='val'></div>"
	if html != expected {
		t.Errorf("Expected %s, got %s", expected, html)
	}
}

func TestElementAttrEscaping(t *testing.T) {
	el := (&Element{tag: "img"}).Set(fmt.KeyValue{Key: "src", Value: "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg'%3E%3C/svg%3E"})
	html := elementToHTML(el)
	expected := "<img src='data:image/svg+xml,%3Csvg xmlns=&#39;http://www.w3.org/2000/svg&#39;%3E%3C/svg%3E'></img>"
	if html != expected {
		t.Errorf("Expected %s, got %s", expected, html)
	}
}

// An ARIA state is written as a token on the server too: "true" or "false", never the bare HTML boolean form.
func TestBindAttrBool_AriaRendersTrueOrFalse(t *testing.T) {
	on := (&Element{tag: "div"}).BindAttrBool("aria-selected", NewBool(true))
	if got := elementToHTML(on); got != "<div aria-selected='true'></div>" {
		t.Errorf("on: got %s", got)
	}
	off := (&Element{tag: "div"}).BindAttrBoolFunc("aria-expanded", func() bool { return false })
	if got := elementToHTML(off); got != "<div aria-expanded='false'></div>" {
		t.Errorf("off: got %s", got)
	}
	plain := (&Element{tag: "input"}).BindAttrBool("disabled", NewBool(true))
	if got := elementToHTML(plain); got != "<input disabled></input>" && got != "<input disabled=''></input>" {
		t.Errorf("an HTML boolean keeps its bare form: got %s", got)
	}
}
