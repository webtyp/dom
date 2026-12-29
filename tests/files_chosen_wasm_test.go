//go:build wasm

package dom_test

import (
	"testing"
	gotime "time"
	"webtyp.com/js"

	. "webtyp.com/dom"
)

// mountPoint gives the test its own parent element to render into.
func mountPoint(id string) string {
	doc := js.Global().Get("document")
	if doc.Call("getElementById", id).IsNull() {
		div := doc.Call("createElement", "div")
		div.Set("id", id)
		doc.Get("body").Call("appendChild", div)
	}
	return id
}

// dropFiles dispatches a real drop event on the element with id, carrying one browser File per name.
func dropFiles(t *testing.T, id string, files map[string]string) {
	t.Helper()
	dt := js.Global().Get("DataTransfer").New()
	for name, body := range files {
		parts := js.Global().Get("Array").New(body)
		dt.Get("items").Call("add", js.Global().Get("File").New(parts, name))
	}
	opts := js.Global().Get("Object").New()
	opts.Set("bubbles", true)
	opts.Set("cancelable", true)
	opts.Set("dataTransfer", dt)
	evt := js.Global().Get("DragEvent").New("drop", opts)
	js.Global().Get("document").Call("getElementById", id).Call("dispatchEvent", evt)
}

// A file dropped on the element reaches the handler with its name, size and bytes; the drop is cancelled so the
// browser does not open the file in the tab.
func TestFilesChosen_DropDeliversNameSizeAndBytes(t *testing.T) {
	got := make(chan string, 1)
	var cancelled bool
	zone := NewElement("div").ID("files-zone").OnFilesChosen(func(e FilesEvent) {
		files := e.Files()
		if len(files) != 1 {
			got <- "files: " + string(rune('0'+len(files)))
			return
		}
		f := files[0]
		if f.Name() != "report.pdf" || f.Size() != 8 {
			got <- "name/size: " + f.Name()
			return
		}
		f.Read(func(data []byte, err error) {
			if err != nil {
				got <- "read: " + err.Error()
				return
			}
			got <- string(data)
		})
	})
	if err := Render(mountPoint("files-mount-"+t.Name()), zone); err != nil {
		t.Fatalf("Render: %v", err)
	}
	js.Global().Get("document").Call("getElementById", "files-zone").Call("addEventListener", "drop",
		js.FuncOf(func(_ js.Value, args []js.Value) any { cancelled = args[0].Get("defaultPrevented").Bool(); return nil }))

	dropFiles(t, "files-zone", map[string]string{"report.pdf": "%PDF-1.7"})

	select {
	case v := <-got:
		if v != "%PDF-1.7" {
			t.Fatalf("the handler must read the dropped bytes, got %q", v)
		}
	case <-gotime.After(2 * gotime.Second):
		t.Fatal("the handler never received the dropped file")
	}
	if !cancelled {
		t.Error("a drop must be cancelled (preventDefault) so the browser does not open the file")
	}
}

// Picking files in an <input type=file> inside the element reaches the same handler (change bubbles up).
func TestFilesChosen_PickedInInnerInputReachesTheElement(t *testing.T) {
	got := make(chan int, 1)
	picker := NewElement("input").ID("files-picker").Attr("type", "file")
	zone := NewElement("label").ID("files-label").Child(picker).OnFilesChosen(func(e FilesEvent) { got <- len(e.Files()) })
	if err := Render(mountPoint("files-mount-"+t.Name()), zone); err != nil {
		t.Fatalf("Render: %v", err)
	}
	dt := js.Global().Get("DataTransfer").New()
	dt.Get("items").Call("add", js.Global().Get("File").New(js.Global().Get("Array").New("a"), "a.png"))
	dt.Get("items").Call("add", js.Global().Get("File").New(js.Global().Get("Array").New("b"), "b.png"))
	input := js.Global().Get("document").Call("getElementById", "files-picker")
	input.Set("files", dt.Get("files"))
	opts := js.Global().Get("Object").New()
	opts.Set("bubbles", true)
	input.Call("dispatchEvent", js.Global().Get("Event").New("change", opts))

	select {
	case n := <-got:
		if n != 2 {
			t.Fatalf("both picked files must reach the element, got %d", n)
		}
	case <-gotime.After(2 * gotime.Second):
		t.Fatal("the change of the inner input never reached the element")
	}
}

// dragEvent dispatches a drag event named name on the element with id.
func dragEvent(id, name string) {
	opts := js.Global().Get("Object").New()
	opts.Set("bubbles", true)
	opts.Set("cancelable", true)
	opts.Set("dataTransfer", js.Global().Get("DataTransfer").New())
	js.Global().Get("document").Call("getElementById", id).Call("dispatchEvent", js.Global().Get("DragEvent").New(name, opts))
}

// Files carried over a zone say so while they are over it — moving onto one of its children keeps it — and stop saying
// so when they leave it or are dropped, so the zone can show it is ready to take them.
func TestFilesDraggedOver_OnWhileOverOffWhenLeftOrDropped(t *testing.T) {
	var over []bool
	zone := NewElement("div").ID("drag-zone").
		Child(NewElement("span").ID("drag-child").Text("inside")).
		OnFilesDraggedOver(func(on bool) { over = append(over, on) })
	if err := Render(mountPoint("drag-mount-"+t.Name()), zone); err != nil {
		t.Fatalf("Render: %v", err)
	}
	dragEvent("drag-zone", "dragenter")
	dragEvent("drag-child", "dragenter") // onto a child: still over
	dragEvent("drag-zone", "dragleave")  // the zone itself left for the child
	if len(over) != 1 || !over[0] {
		t.Fatalf("entering the zone and then its child says over once, got %v", over)
	}
	dragEvent("drag-child", "dragleave")
	if len(over) != 2 || over[1] {
		t.Fatalf("leaving the zone says not over, got %v", over)
	}
	dragEvent("drag-zone", "dragenter")
	dragEvent("drag-zone", "drop")
	if len(over) != 4 || !over[2] || over[3] {
		t.Fatalf("a drop ends the drag over the zone, got %v", over)
	}
}
