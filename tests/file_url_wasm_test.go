package dom_test

import (
	"testing"
	"webtyp.com/js"

	"webtyp.com/dom"
)

// FileURL gives the browser a URL whose file holds the same bytes and type; released, it no longer opens.
func TestFileURL_HoldsTheBytesAndType(t *testing.T) {
	url := dom.FileURL([]byte("%PDF-1.7"), "application/pdf")
	if len(url) < 5 || url[:5] != "blob:" {
		t.Fatalf("want a blob: URL, got %q", url)
	}
	done := make(chan string, 1)
	js.Global().Call("fetch", url).Call("then", js.FuncOf(func(_ js.Value, a []js.Value) any {
		resp := a[0]
		kind := resp.Get("headers").Call("get", "content-type").String()
		resp.Call("text").Call("then", js.FuncOf(func(_ js.Value, b []js.Value) any {
			done <- kind + "|" + b[0].String()
			return nil
		}))
		return nil
	}))
	if got := <-done; got != "application/pdf|%PDF-1.7" {
		t.Fatalf("got %q", got)
	}
	dom.ReleaseFileURL(url)
}

// SupportsInlinePDF reads navigator.userAgent without panicking on primitive JS strings.
func TestSupportsInlinePDF_DoesNotPanic(t *testing.T) {
	if !dom.SupportsInlinePDF() {
		t.Fatal("expected headless desktop Chrome to support inline PDF")
	}
}
