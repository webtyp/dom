//go:build wasm

package dom

import "webtyp.com/js"

// printCleanupMs: when the browser never sends afterprint, the hidden frame and its file are freed this long after
// the print dialog opens.
const printCleanupMs = 60000

// PrintFile opens the browser's print dialog for a file kept in memory (a PDF: "application/pdf"), from a hidden
// frame that removes itself, and frees the file, once printing ends.
//
//	dom.PrintFile(reportBytes, "application/pdf")
func PrintFile(data []byte, mime string) {
	url := FileURL(data, mime)
	p := newHiddenPrintFrame(func() { ReleaseFileURL(url) })
	p.listen(p.frame, "load", p.printNow)
	p.frame.Set("src", url)
	js.Global().Get("document").Get("body").Call("appendChild", p.frame)
}

// PrintImage opens the browser's print dialog for one picture (its URL), alone on the page, from a hidden frame
// that removes itself once printing ends.
//
//	dom.PrintImage("/files/photo.jpg")
func PrintImage(url string) {
	p := newHiddenPrintFrame(nil)
	p.listen(p.frame, "load", func() {
		doc := p.frame.Get("contentDocument")
		if !doc.Truthy() {
			p.remove()
			return
		}
		body := doc.Get("body")
		body.Get("style").Call("setProperty", "margin", "0")
		img := doc.Call("createElement", "img")
		st := img.Get("style")
		st.Call("setProperty", "max-width", "100%")
		st.Call("setProperty", "height", "auto")
		st.Call("setProperty", "display", "block")
		p.listen(img, "load", p.printNow)
		p.listen(img, "error", p.remove)
		img.Set("src", url)
		body.Call("appendChild", img)
	})
	p.frame.Set("src", "about:blank")
	js.Global().Get("document").Get("body").Call("appendChild", p.frame)
}

// SupportsInlinePDF reports whether the browser shows a multi-page PDF inside an <iframe>: false on Android Chrome
// (navigator.pdfViewerEnabled is false) and on iOS/iPadOS (WebKit freezes an inline PDF at its first page).
//
//	if !dom.SupportsInlinePDF() { /* offer an «Open PDF» link instead */ }
func SupportsInlinePDF() bool {
	nav := js.Global().Get("navigator")
	if !nav.Truthy() {
		return false
	}
	if prop := nav.Get("pdfViewerEnabled"); prop.Type() == js.TypeBoolean && !prop.Bool() {
		return false
	}
	ua := nav.Get("userAgent").String()
	for _, device := range []string{"iPhone", "iPad", "iPod"} {
		if hasSubstring(ua, device) {
			return false
		}
	}
	// iPadOS Safari reports a Macintosh user agent with multi-touch support.
	if hasSubstring(ua, "Macintosh") && nav.Get("maxTouchPoints").Int() > 1 {
		return false
	}
	return true
}

func hasSubstring(s, sub string) bool {
	if len(sub) == 0 {
		return true
	}
	if len(sub) > len(s) {
		return false
	}
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// hiddenPrintFrame is an off-screen <iframe> that prints what it loads, then removes itself and frees what it showed.
type hiddenPrintFrame struct {
	frame     js.Value
	listeners []js.Func
	removed   bool
	release   func() // frees what the frame showed; nil when there is nothing to free
}

func newHiddenPrintFrame(release func()) *hiddenPrintFrame {
	frame := js.Global().Get("document").Call("createElement", "iframe")
	st := frame.Get("style")
	st.Call("setProperty", "position", "fixed")
	st.Call("setProperty", "width", "0")
	st.Call("setProperty", "height", "0")
	st.Call("setProperty", "border", "0")
	st.Call("setProperty", "visibility", "hidden")
	frame.Call("setAttribute", "aria-hidden", "true")
	return &hiddenPrintFrame{frame: frame, release: release}
}

// listen runs fn each time target sends event; remove releases it.
func (p *hiddenPrintFrame) listen(target js.Value, event string, fn func()) {
	f := js.FuncOf(func(js.Value, []js.Value) any {
		fn()
		return nil
	})
	p.listeners = append(p.listeners, f)
	target.Call("addEventListener", event, f)
}

// printNow opens the print dialog of the frame's window and removes the frame after it (afterprint), or after
// printCleanupMs when the browser never says.
func (p *hiddenPrintFrame) printNow() {
	if win := p.frame.Get("contentWindow"); win.Truthy() {
		p.listen(win, "afterprint", p.remove)
		win.Call("focus")
		win.Call("print")
	}
	later := js.FuncOf(func(js.Value, []js.Value) any {
		p.remove()
		return nil
	})
	p.listeners = append(p.listeners, later)
	js.Global().Call("setTimeout", later, printCleanupMs)
}

// remove takes the frame off the page, frees what it showed and releases every listener; only the first call acts.
func (p *hiddenPrintFrame) remove() {
	if p.removed {
		return
	}
	p.removed = true
	if parent := p.frame.Get("parentNode"); parent.Truthy() {
		parent.Call("removeChild", p.frame)
	}
	if p.release != nil {
		p.release()
	}
	for _, f := range p.listeners {
		f.Release()
	}
}
