//go:build wasm

package dom

import (
	"webtyp.com/js"
)

// eventWasm is the WASM implementation of the Event interface.
type eventWasm struct {
	js.Value
}

// PreventDefault prevents the default action of the event.
func (e *eventWasm) PreventDefault() {
	e.Call("preventDefault")
}

// StopPropagation stops the event from bubbling up the DOM tree.
func (e *eventWasm) StopPropagation() {
	e.Call("stopPropagation")
}

// TargetValue returns the value of the event's target element.
func (e *eventWasm) TargetValue() string {
	v := e.Get("target").Get("value")
	if v.IsUndefined() || v.IsNull() {
		return ""
	}
	return v.String()
}

// TargetID returns the ID of the event's target element.
func (e *eventWasm) TargetID() string {
	v := e.Get("target").Get("id")
	if v.IsUndefined() || v.IsNull() {
		return ""
	}
	return v.String()
}

// TargetChecked returns the checked status of the event's target element.
func (e *eventWasm) TargetChecked() bool {
	v := e.Get("target").Get("checked")
	if v.IsUndefined() || v.IsNull() {
		return false
	}
	return v.Bool()
}

// Buttons returns the bitmask of currently pressed mouse/pointer buttons.
func (e *eventWasm) Buttons() int {
	v := e.Get("buttons")
	if v.IsUndefined() || v.IsNull() {
		return 0
	}
	return v.Int()
}

// ReleasePointerCapture releases pointer capture on the event target if active.
func (e *eventWasm) ReleasePointerCapture() {
	if target := e.Get("target"); !target.IsUndefined() && !target.IsNull() {
		if pid := e.Get("pointerId"); !pid.IsUndefined() && !pid.IsNull() {
			if fn := target.Get("releasePointerCapture"); !fn.IsUndefined() && !fn.IsNull() {
				target.Call("releasePointerCapture", pid)
			}
		}
	}
}

// Key returns the pressed key: the DOM KeyboardEvent.key verbatim, guarded
// like every other accessor — a non-keyboard event carries no key and reads
// as "" rather than panicking.
func (e *eventWasm) Key() Key {
	v := e.Get("key")
	if v.IsUndefined() || v.IsNull() {
		return ""
	}
	return Key(v.String())
}

// DeltaY returns the vertical wheel scroll amount (>0 scrolling down, <0 scrolling up).
func (e *eventWasm) DeltaY() float64 {
	v := e.Get("deltaY")
	if v.IsUndefined() || v.IsNull() {
		return 0
	}
	return v.Float()
}

// ClientY returns the vertical coordinate of the event or primary touch.
func (e *eventWasm) ClientY() float64 {
	touches := e.Get("touches")
	if !touches.IsUndefined() && touches.Length() > 0 {
		return touches.Index(0).Get("clientY").Float()
	}
	v := e.Get("clientY")
	if v.IsUndefined() || v.IsNull() {
		return 0
	}
	return v.Float()
}

// RelativePosition returns the pointer or primary touch coordinates normalized
// to [0, 1] inside currentTarget's bounding box, or (-1, -1) if unavailable.
func (e *eventWasm) RelativePosition() (float64, float64) {
	target := e.Get("currentTarget")
	if target.IsUndefined() || target.IsNull() {
		target = e.Get("target")
	}
	if target.IsUndefined() || target.IsNull() {
		return -1, -1
	}
	rectFn := target.Get("getBoundingClientRect")
	if rectFn.IsUndefined() || rectFn.IsNull() {
		return -1, -1
	}
	rect := target.Call("getBoundingClientRect")
	w := rect.Get("width").Float()
	h := rect.Get("height").Float()
	if w <= 0 || h <= 0 {
		return -1, -1
	}
	var cx, cy float64
	touches := e.Get("touches")
	if !touches.IsUndefined() && touches.Length() > 0 {
		t0 := touches.Index(0)
		cx = t0.Get("clientX").Float()
		cy = t0.Get("clientY").Float()
	} else {
		vx, vy := e.Get("clientX"), e.Get("clientY")
		if vx.IsUndefined() || vx.IsNull() || vy.IsUndefined() || vy.IsNull() {
			return -1, -1
		}
		cx = vx.Float()
		cy = vy.Float()
	}
	return (cx - rect.Get("left").Float()) / w, (cy - rect.Get("top").Float()) / h
}

// Files returns the files of a drop (dataTransfer.files) or of a file input's change (target.files).
func (e *eventWasm) Files() []ChosenFile {
	list := js.Undefined()
	if dt := e.Get("dataTransfer"); !dt.IsUndefined() && !dt.IsNull() {
		list = dt.Get("files")
	} else if target := e.Get("target"); !target.IsUndefined() && !target.IsNull() {
		list = target.Get("files")
	}
	if list.IsUndefined() || list.IsNull() {
		return nil
	}
	n := list.Get("length").Int()
	files := make([]ChosenFile, 0, n)
	for i := 0; i < n; i++ {
		files = append(files, chosenFileWasm{list.Index(i)})
	}
	return files
}

// chosenFileWasm is a browser File.
type chosenFileWasm struct{ js.Value }

func (f chosenFileWasm) Name() string { return f.Get("name").String() }
func (f chosenFileWasm) Size() int    { return f.Get("size").Int() }

// Read resolves File.arrayBuffer() and copies the bytes into Go; the promise callbacks are released once done ran.
func (f chosenFileWasm) Read(done func(data []byte, err error)) {
	var onData, onFail js.Func
	release := func() { onData.Release(); onFail.Release() }
	onData = js.FuncOf(func(_ js.Value, args []js.Value) any {
		arr := js.Global().Get("Uint8Array").New(args[0])
		data := make([]byte, arr.Get("length").Int())
		js.CopyBytesToGo(data, arr)
		release()
		done(data, nil)
		return nil
	})
	onFail = js.FuncOf(func(_ js.Value, args []js.Value) any {
		release()
		done(nil, ErrFileUnreadable)
		return nil
	})
	f.Call("arrayBuffer").Call("then", onData, onFail)
}

// targetIsFullscreen reports whether the element the event belongs to is the one in full screen.
func (e *eventWasm) targetIsFullscreen() bool {
	full := js.Global().Get("document").Get("fullscreenElement")
	if full.IsNull() || full.IsUndefined() {
		return false
	}
	return full.Equal(e.Get("currentTarget")) || full.Equal(e.Get("target"))
}
