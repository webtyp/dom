# PLAN — `dom`: imprimir un archivo o una imagen, y `FileURL` fuera del navegador

> Lee `AGENTS.md` en la raíz del repo antes de cualquier cambio.
> Termina solo: cuando la verificación final pase, no preguntes nada; deja el resultado en tu archivo de trabajo.

Master: `webtyp/docs/CARD_SPLIT_PUBLISH_MASTER_PLAN.md` (D2, fase F0). Ejecución local, **sin publicar**. Es el primero de cuatro planes, en este orden:
1. este (`webtyp/dom`)
2. `webtyp/print/docs/PLAN_OVER_DOM.md`
3. `webtyp/components/docs/PLAN_MEDIAVIEWER_OVER_DOM.md`
4. `webtyp/components/docs/PLAN_SIDES.md`

`docs/PLAN.md` de este repo es de otra ola, ya ejecutada: no lo toques.

## Herramientas
```bash
go install webtyp.com/devflow/cmd/gotest@latest
export PATH="$PATH:$(go env GOPATH)/bin"
```

## Por qué
Hoy existen tres copias de «bytes → URL `blob:` → iframe» con `syscall/js`, cada una con su par de etiquetas `wasm`/`!wasm`: `dom/file_url_wasm.go`, `print/print_wasm.go` y `components/mediaviewer/blob_wasm.go`. `dom` es el único módulo al que el gate `sides` permite hablar con el navegador y llevar etiquetas (`devflow/sides.go`, `isBrowserBaseModule`). Por eso las primitivas del navegador viven aquí, con su versión nativa que no hace nada. Así `print` y `mediaviewer` quedan sin etiquetas y sin `syscall/js`. Decisión del dueño (2026-12-17): «primitiva en `dom`».

## Design gate (api-design)
1. **Antecedentes en este repo:** `SupportsLightDark()` (par `cssfeature_wasm.go`/`cssfeature_nowasm.go`: consulta del navegador con respuesta fija en nativo) y `FileURL` (ya existe, solo en wasm). Afuera: `window.print()` sobre un iframe oculto es la técnica estándar (MDN «Printing», sin leer en esta sesión: no verificado).
2. **Nombres para un novato:** `PrintFile(data, mime)` = «imprime este archivo»; `PrintImage(url)` = «imprime esta imagen»; `SupportsInlinePDF()` = «el navegador muestra un PDF de varias páginas dentro de un iframe».
3. **Complejidad:** +3 funciones exportadas en la raíz de `dom`, cada una con su versión nativa vacía. `FileURL`/`ReleaseFileURL` ganan su versión nativa. `SupportsLightDark` nativo pasa a `true`, y `ScrollIntoView` respeta `prefers-reduced-motion`. No hay tipos nuevos.
4. **Dónde:** `dom`, el puente con el navegador. Que `print` o `components` importen `syscall/js` es justo lo que el gate `sides` rechaza.
5. **Qué borra:** `print/print_wasm.go`, `print/print_nowasm.go`, `components/mediaviewer/blob_wasm.go` y `blob_nowasm.go` (planes 2 y 3).

## APIs usadas (de este mismo repo, sin cambios)
| Símbolo | Firma | Archivo |
|---|---|---|
| `FileURL` | `func FileURL(data []byte, mime string) string` | `file_url_wasm.go` (solo wasm por el sufijo del nombre) |
| `ReleaseFileURL` | `func ReleaseFileURL(url string)` | `file_url_wasm.go` |

## Etapa 1 — test primero (rojo)
Archivo nuevo `tests/print_backend_test.go`:
```go
//go:build !wasm

package dom_test

import (
	"testing"

	"webtyp.com/dom"
)

// Outside the browser there is no file to show and no print dialog: FileURL gives "", the rest does nothing,
// and the server draws the desktop layout (an inline PDF frame).
func TestBackend_FilesAndPrintingAreNoops(t *testing.T) {
	if got := dom.FileURL([]byte("%PDF-1.7"), "application/pdf"); got != "" {
		t.Fatalf("FileURL outside the browser = %q, want \"\"", got)
	}
	dom.ReleaseFileURL("")
	dom.PrintFile([]byte("%PDF-1.7"), "application/pdf")
	dom.PrintImage("/photo.jpg")
	if !dom.SupportsInlinePDF() {
		t.Fatal("SupportsInlinePDF outside the browser = false, want true")
	}
	if !dom.SupportsLightDark() {
		t.Fatal("SupportsLightDark outside the browser = false, want true (the server draws the theme toggle)")
	}
}
```
`gotest` debe fallar porque no compila (`undefined: dom.FileURL`…). Commit.

## Etapa 2 — versión nativa
Archivo nuevo `file_url_nowasm.go`:
```go
//go:build !wasm

package dom

// FileURL outside the browser holds no file: it gives "".
func FileURL([]byte, string) string { return "" }

// ReleaseFileURL outside the browser has nothing to free.
func ReleaseFileURL(string) {}
```
Archivo nuevo `print_nowasm.go`:
```go
//go:build !wasm

package dom

// PrintFile outside the browser does nothing: there is no print dialog.
func PrintFile([]byte, string) {}

// PrintImage outside the browser does nothing: there is no print dialog.
func PrintImage(string) {}

// SupportsInlinePDF outside the browser reports true, so the server draws the desktop layout (an inline PDF frame).
func SupportsInlinePDF() bool { return true }
```
En `cssfeature_nowasm.go`, cambia `SupportsLightDark` por esta versión. `DarkSchemeActive` no cambia. Así `components/themetoggle` (su único consumidor fuera de `dom`) puede dejar su par `wasm`/`!wasm` y seguir dibujando el selector en el servidor, como hoy (`themeswitch_backend.go` fija `supported = true`):
```go
// SupportsLightDark reports true outside a browser page: the server draws the full control, and the browser's own
// probe decides once the page runs.
func SupportsLightDark() bool { return true }
```
Commit.

## Etapa 2b — `ScrollIntoView` respeta `prefers-reduced-motion`
`components/targetlist/scroll_wasm.go` tiene su propia copia de `scrollIntoView` con `syscall/js` solo para respetar `prefers-reduced-motion` (D14). Esa regla de accesibilidad vale para todos los que llaman a `ScrollIntoView` (`tapinfotip`, `crudview`, `schemaview`, `platformd`), así que se implementa aquí. En `element_wasm.go`, reemplaza `ScrollIntoView`:
```go
// ScrollIntoView scrolls the element into view: smoothly, or at once when the person asked the system for reduced
// motion (prefers-reduced-motion: reduce).
func (e *elementWasm) ScrollIntoView() {
	behavior := "smooth"
	if mq := js.Global().Call("matchMedia", "(prefers-reduced-motion: reduce)"); mq.Truthy() && mq.Get("matches").Bool() {
		behavior = "instant"
	}
	e.val.Call("scrollIntoView", e.scrollOptions(behavior))
}
```
Commit.

## Etapa 3 — versión del navegador
Archivo nuevo `print_wasm.go`. El código sale de `webtyp/print/print_wasm.go` y `components/mediaviewer/blob_wasm.go`, con el mismo comportamiento: iframe oculto, `print()` al cargar, limpieza en `afterprint` o a los 60 s. `dom` no usa `strings` del stdlib fuera de los tests, así que `SupportsInlinePDF` usa `String.prototype.includes` de JS.
```go
//go:build wasm

package dom

import "syscall/js"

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
	ua := nav.Get("userAgent")
	for _, device := range []string{"iPhone", "iPad", "iPod"} {
		if ua.Call("includes", device).Bool() {
			return false
		}
	}
	// iPadOS Safari reports a Macintosh user agent with multi-touch support.
	if ua.Call("includes", "Macintosh").Bool() && nav.Get("maxTouchPoints").Int() > 1 {
		return false
	}
	return true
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
```
No escribas un test wasm de `PrintFile` o `PrintImage`: abren el diálogo de impresión, que bloquea el navegador de pruebas. `TestFileURL_HoldsTheBytesAndType` (`tests/file_url_wasm_test.go`) ya cubre `FileURL`. Commit.

## Etapa 4 — documentación
- `README.md`: agrega, justo antes de `## Lifecycle`, esta sección (tal cual):
```markdown
## Files and printing

`FileURL(data, mime)` keeps bytes in the browser and gives a `blob:` URL an `<img>` or `<iframe>` shows; free it with
`ReleaseFileURL`. `PrintFile(data, mime)` and `PrintImage(url)` open the print dialog from a hidden frame that removes
itself. `SupportsInlinePDF()` says whether the browser shows a multi-page PDF inside an `<iframe>`. Outside the
browser `FileURL` gives `""`, the print calls do nothing and `SupportsInlinePDF` is `true`.
```
- `docs/ARCHITECTURE.md`: agrega una línea donde se listan las responsabilidades de `dom`: «`dom` is the only package that reaches the browser for files and printing (`FileURL`, `PrintFile`, `PrintImage`, `SupportsInlinePDF`); libraries call it instead of importing `syscall/js`.»
Commit.

## Verificación
- `gotest` en `webtyp/dom`, en verde, sin `sides ❌`.
- `grep -rn "func PrintFile\|func PrintImage\|func SupportsInlinePDF\|func FileURL\|func ReleaseFileURL" --include=*.go .` muestra exactamente 2 de cada uno: uno en `*_wasm.go` y otro en `*_nowasm.go`.
- **No publicar.** Escribe el resultado en tu archivo de trabajo y sigue con el plan 2.

| Etapa | Archivos |
|---|---|
| 1 | `tests/print_backend_test.go` (nuevo) |
| 2 | `file_url_nowasm.go`, `print_nowasm.go` (nuevos), `cssfeature_nowasm.go` |
| 2b | `element_wasm.go` |
| 3 | `print_wasm.go` (nuevo) |
| 4 | `README.md`, `docs/ARCHITECTURE.md` |
