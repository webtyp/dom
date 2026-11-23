//go:build wasm

package dom

import (
	"syscall/js"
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
