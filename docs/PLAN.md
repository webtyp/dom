# PLAN — estilos y impresión de un iframe bajo CSP estricta (`OnLoad`, `FitFrame`, `PrintFrame`)

> Lee `AGENTS.md` en la raíz del repo antes de cualquier cambio.
> Termina solo: cuando la verificación final pase, no preguntes nada; deja el resultado en tu archivo de trabajo.

Master: `webtyp/docs/PRINTHTML_CSP_MASTER_PLAN.md` (D2). Ejecución local. Sin dependencias nuevas.

## Herramientas
```bash
go install webtyp.com/devflow/cmd/gotest@latest
export PATH="$PATH:$(go env GOPATH)/bin"
```

## Por qué
La app sirve `style-src 'self'`. Un documento cargado en un iframe `blob:` (el comprobante HTML de `printhtml`) hereda esa política: su `<style>` queda en el DOM pero el navegador no lo aplica. La CSP **no** controla CSSOM (`new CSSStyleSheet()` + `replaceSync` + `document.adoptedStyleSheets`), por la misma razón que `StyleProp` funciona (`element.go:144`). `dom` es dueño de «estilos compatibles con CSP», así que la única copia de este código vive aquí; `mediaviewer` la usa y `print.HTML` se borra (fases 4–5).

## Design gate (api-design)
1. **Antecedentes:** `Reference.Fullscreen`/`Element.OnFullscreen` (mismo patrón: método en `Reference`, evento en `Element`); `StyleProp` (estilo por CSSOM bajo CSP).
2. **Nombres para un novato:** `OnLoad` = «cuando el elemento terminó de cargar»; `FitFrame` = «aplica los estilos del documento del iframe»; `PrintFrame` = «imprime lo que muestra el iframe».
3. **Complejidad:** +1 método en `Element`, +2 en `Reference` (2 implementaciones: `elementWasm`, `elementStub`).
4. **Dónde va:** `dom`, raíz de la regla CSP; no en `print` ni en `mediaviewer` (duplicaría el código).
5. **Qué borra:** `print.HTML` y su iframe oculto (fase 4).

## Etapa 1 — `element.go`: evento `load`
Junto a `OnFocusOut` (mismo estilo):
```go
// OnLoad registers a handler for when the element finished loading: an <iframe> its document, an <img> its picture.
//
//	frame := NewElement("iframe").Attr("src", url).OnLoad(func(Event) {
//		if ref, ok := frame.Ref(); ok { ref.FitFrame() }
//	})
func (b *Element) OnLoad(h func(Event)) *Element {
	return b.on("load", h)
}
```
`load` no burbujea, y no hace falta: `elementWasm.on` (`element_wasm.go:61`) hace `addEventListener` en el propio nodo, y el iframe `blob:` carga de forma asíncrona, después de que el listener queda puesto. No toques el registro de eventos.

## Etapa 2 — `reference.go`: dos métodos, después de `Fullscreen(on bool)`
```go
	// FitFrame applies the <style> elements of an <iframe>'s document through CSSOM, the
	// only way a strict Content-Security-Policy (style-src 'self') lets a blob: or srcdoc document be
	// styled. Call it each time the frame loads (Element.OnLoad). Calling it again replaces, never
	// adds. It does nothing on an element that is not an <iframe> or whose document is not readable.
	FitFrame()

	// PrintFrame applies the frame's styles (FitFrame) and opens the browser's print dialog
	// for what the <iframe> shows. It does nothing on an element that is not an <iframe>.
	PrintFrame()
```

## Etapa 3 — `dom_backend.go` (stub)
Junto a `Fullscreen`:
```go
func (e *elementStub) FitFrame()                        {}
func (e *elementStub) PrintFrame()                              {}
```

## Etapa 4 — `element_wasm.go`, después de `Fullscreen`
```go
// FitFrame copies the text of every <style> in the iframe's document into one constructed
// stylesheet and adopts it: CSSOM is not subject to style-src, the <style> elements are.
func (e *elementWasm) FitFrame() {
	if e.val.Get("tagName").String() != "IFRAME" {
		return
	}
	doc := e.val.Get("contentDocument")
	win := e.val.Get("contentWindow")
	if doc.IsNull() || doc.IsUndefined() || win.IsNull() || win.IsUndefined() {
		return
	}
	ctor := win.Get("CSSStyleSheet")
	if ctor.Type() != js.TypeFunction {
		return
	}
	styles := doc.Call("querySelectorAll", "style")
	n := styles.Length()
	css := ""
	for i := 0; i < n; i++ {
		css += styles.Index(i).Get("textContent").String()
	}
	sheet := ctor.New()
	sheet.Call("replaceSync", css)
	list := js.Global().Get("Array").New(1)
	list.SetIndex(0, sheet)
	doc.Set("adoptedStyleSheets", list)
}

// PrintFrame styles the frame and prints what it shows.
func (e *elementWasm) PrintFrame() {
	if e.val.Get("tagName").String() != "IFRAME" {
		return
	}
	e.FitFrame()
	win := e.val.Get("contentWindow")
	if win.IsNull() || win.IsUndefined() {
		return
	}
	win.Call("focus")
	win.Call("print")
}
```
La hoja se construye con el `CSSStyleSheet` **de la ventana del iframe** (`win.Get("CSSStyleSheet")`): una hoja de otra ventana no se puede adoptar (el navegador lanza `NotAllowedError`).

## Etapa 5 — test `tests/frame_styles_wasm_test.go` (nuevo)
```go
//go:build wasm

package dom_test

import (
	"syscall/js"
	"testing"

	. "webtyp.com/dom"
)

// A <style> inside a frame's document is applied through one adopted stylesheet, the way a strict
// CSP lets it through; applying again replaces it instead of adding a second one.
func TestFitFrame_AdoptsTheFrameStyleOnce(t *testing.T) {
	frame := NewElement("iframe").ID("fr-styles")
	if err := Render(mountPoint("fr-mount"), frame); err != nil {
		t.Fatalf("Render: %v", err)
	}
	ref, ok := frame.Ref()
	if !ok {
		t.Fatal("the frame is on the page")
	}
	node := js.Global().Get("document").Call("getElementById", "fr-styles")
	doc := node.Get("contentDocument")
	style := doc.Call("createElement", "style")
	style.Set("textContent", "body{color:rgb(1, 2, 3)}")
	doc.Get("head").Call("appendChild", style)

	ref.FitFrame()
	ref.FitFrame()

	sheets := doc.Get("adoptedStyleSheets")
	if sheets.Length() != 1 {
		t.Fatalf("want 1 adopted stylesheet, got %d", sheets.Length())
	}
	if got := sheets.Index(0).Get("cssRules").Index(0).Get("selectorText").String(); got != "body" {
		t.Fatalf("adopted rule selector = %q, want body", got)
	}
}

// PrintFrame styles the frame first and then asks the frame's own window to print, once.
func TestPrintFrame_StylesThenPrintsTheFrame(t *testing.T) {
	frame := NewElement("iframe").ID("fr-print")
	if err := Render(mountPoint("fr-print-mount"), frame); err != nil {
		t.Fatalf("Render: %v", err)
	}
	ref, _ := frame.Ref()
	node := js.Global().Get("document").Call("getElementById", "fr-print")
	doc := node.Get("contentDocument")
	style := doc.Call("createElement", "style")
	style.Set("textContent", "p{margin:0}")
	doc.Get("head").Call("appendChild", style)
	printed := 0
	node.Get("contentWindow").Set("print", js.FuncOf(func(js.Value, []js.Value) any { printed++; return nil }))

	ref.PrintFrame()

	if printed != 1 {
		t.Fatalf("print called %d times, want 1", printed)
	}
	if doc.Get("adoptedStyleSheets").Length() != 1 {
		t.Fatal("PrintFrame applies the frame styles before printing")
	}
}

// On an element that is not a frame both calls do nothing.
func TestFitFrame_IgnoresAnElementThatIsNotAFrame(t *testing.T) {
	box := NewElement("div").ID("fr-not")
	if err := Render(mountPoint("fr-not-mount"), box); err != nil {
		t.Fatalf("Render: %v", err)
	}
	ref, _ := box.Ref()
	ref.FitFrame()
	ref.PrintFrame()
}
```
`mountPoint` ya existe en los tests wasm del paquete (lo usa `fullscreen_wasm_test.go`). Si `docs/TESTS.md` existe, agrega las tres filas.

## Etapa 6 — documentación
`README.md` / `docs/ARCHITECTURE.md` (inglés), en la parte de CSP y `StyleProp`: «A document in a `blob:`/`srcdoc` iframe inherits `style-src 'self'`; `Element.OnLoad` + `Reference.FitFrame()` apply its `<style>` through CSSOM, `Reference.PrintFrame()` prints it styled.»

## Verificación
`gotest` verde en `webtyp/dom` (corre también los tests wasm). `grep -rn "FitFrame\|PrintFrame" .` muestra `reference.go`, `dom_backend.go`, `element_wasm.go`, el test y docs. No publicar.

| Etapa | Archivos |
|---|---|
| 1 | `element.go` |
| 2 | `reference.go` |
| 3 | `dom_backend.go` |
| 4 | `element_wasm.go` |
| 5 | `tests/frame_styles_wasm_test.go` (nuevo), `docs/TESTS.md` si existe |
| 6 | `README.md`, `docs/ARCHITECTURE.md` |
