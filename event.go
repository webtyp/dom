package dom

// Event represents a DOM event.
type Event interface {
	// PreventDefault prevents the default action of the event.
	PreventDefault()
	// StopPropagation stops the event from bubbling up the DOM tree.
	StopPropagation()
	// TargetValue returns the value of the event's target element.
	// Useful for input, textarea, and select elements.
	TargetValue() string
	// TargetID returns the ID of the event's target element.
	TargetID() string
	// TargetChecked returns the checked status of the event's target element.
	// Useful for checkbox and radio input elements.
	TargetChecked() bool
	// Buttons returns the bitmask of currently pressed mouse/pointer buttons.
	Buttons() int
	// ReleasePointerCapture releases pointer capture on the event target if active.
	ReleasePointerCapture()
	// ClientY returns the vertical coordinate of the event (or primary touch).
	ClientY() float64
	// RelativePosition returns the pointer or primary touch coordinates normalized
	// to [0, 1] inside currentTarget's bounding box, or (-1, -1) if unavailable.
	RelativePosition() (x, y float64)
}

// KeyEvent is what a keyboard handler receives: an Event plus the key.
//
// Key() is NOT on Event. A click carrying Key() == "" would be an illegal
// state made representable; the handler's parameter is narrowed by the event
// instead — OnKeyDown takes func(KeyEvent), every other On* takes
// func(Event).
type KeyEvent interface {
	Event
	// Key returns the pressed key: the DOM's KeyboardEvent.key verbatim.
	Key() Key
}

// WheelEvent is what OnWheel receives: an Event plus the vertical wheel delta.
type WheelEvent interface {
	Event
	// DeltaY returns the vertical scroll delta (>0 scrolling down, <0 scrolling up).
	DeltaY() float64
}

// FilesEvent is what OnFilesChosen receives: an Event plus the files the person gave the element, dropped on it or
// picked in its file dialog.
type FilesEvent interface {
	Event
	// Files returns the chosen files in the order the browser lists them; empty when none.
	Files() []ChosenFile
}

// ChosenFile is one file a person dropped or picked. Its bytes are read on demand: Read never blocks.
type ChosenFile interface {
	// Name is the file name on the person's device, for display only: never a path or a type.
	Name() string
	// Size is the length in bytes, as the browser reports it before reading.
	Size() int
	// Read loads the bytes and calls done once, with the data or the reason it could not be read.
	Read(done func(data []byte, err error))
}

type fileError string

func (e fileError) Error() string { return string(e) }

// ErrFileUnreadable is what ChosenFile.Read reports when the browser cannot read the file (moved, deleted or denied
// after it was chosen).
const ErrFileUnreadable fileError = "dom: the browser could not read the chosen file"
