# `webtyp/dom` Architecture & Builder API (LLM Context)

`webtyp/dom` is a minimalist wrapper over the browser DOM, optimized for `TinyGo/WASM`. It provides a Go-native, type-safe API for building UIs without exposing `webtyp/js`.

## 1. Core Principles & Philosophy
- **Isomorphic Core**: Same structs compile for server (`!wasm`) and client (`wasm`).
- **No Virtual DOM**: Fine-grained reactivity via typed Signals (`SignalString`/`SignalBool`/`SignalNodes`). Signal changes patch only the bound DOM node — O(1), no diffing, no manual `Update()` calls.
- **DOM-Only Layer**: Provides the `Element` struct, lifecycle interfaces, and direct DOM manipulation. HTML element builders live in `webtyp/html`, SVGs in `webtyp/svg`, and images in `webtyp/image`.
- **Files and Printing**: `dom` is the only package that reaches the browser for files and printing (`FileURL`, `PrintFile`, `PrintImage`, `SupportsInlinePDF`); libraries call it instead of reaching JavaScript themselves.
- **Zero StdLib**: Uses `webtyp.com/fmt` instead of `fmt`, `strings`, `errors` to reduce WASM size.
- **Slices over Maps**: Attributes and events use `[]fmt.KeyValue` instead of `map[string]string` because maps are extremely heavy in TinyGo.

## 2. API Overview

There are three primary layers/interfaces:
- **Global `dom` API**: `Render(parentID, comp)`, `Append(parentID, comp)`, `SetDevMode(bool)`. (`update` is unexported — authors never call it; signals patch the DOM directly.)
- **`Component` Interface**: `GetID()`, `SetID(id)`, `String()`, `Children()`. A component without `Render()` is drawn from its embedded `Element`; one that only writes `String()` panics when mounted in the browser instead of drawing nothing.
- **`Reference` Interface**: Represents a live DOM node. Read: `GetAttr`, `Value`, `Checked`. Mutation: `SetValue`, `SetAttr`, `RemoveAttr`, `SetText`. Interaction: `On`, `Focus`.

### Mount point: always use `"app"`, never `"body"`

`Render(parentID, comp)` clears `parent` with `replaceChildren()` and mounts the component's DOM tree, replacing ALL existing children of the
target element. Using `"body"` as the mount point overwrites the whole body instead of `#app`.

The `webtyp/sitec` HTML template already injects `<div id="app"></div>` before the `<script>`
tag. Always mount the root component there:

```go
// ✅ CORRECT — sprite SVG stays intact in <body> alongside <div id="app">
Render("app", &App{})

// ❌ WRONG — overwrites body.innerHTML, removes the SVG sprite
Render("body", &App{})
```

### Package Boundaries
| Concern | Package |
|---|---|
| HTML element builders | `webtyp/html` |
| SVG builders + sprite | `webtyp/svg` |
| Image builders | `webtyp/image` |
| DOM manipulation, Element type, interfaces | `webtyp/dom` (this package) |

Elements are constructed declaratively using builders from sibling packages:
```go
import (
    . "webtyp.com/html"
    . "webtyp.com/dom"
)

Div(
    H1("Welcome"),
    P("This is a minimalist UI."),
    Div(
        Strong("Ready to start?"),
    ).Class("header-box"),
    Button("Get Started").Class("primary").OnClick(func(e Event) {
        Log("Button clicked!")
    }),
).Class("container")
```

## 3. Creating Components

A component is a Go struct that embeds `dom.Element` **as a value** (never as a pointer) and implements `Render() *dom.Element`.

```go
// ✅ CORRECT — value embed: 1 allocation, no nil-panic risk, better GC in TinyGo.
type Counter struct {
	dom.Element
	count *dom.SignalString
}

func (c *Counter) Init(ctx dom.Ctx) {
	c.count = dom.NewString("0")
}

func (c *Counter) Render() *dom.Element {
	return html.Div().Child(
		html.Span().BindText(c.count).Class("count"),
		html.Button().Text("Increment").OnClick(func(e dom.Event) {
			c.count.Update(func(v string) string {
				i, _ := strconv.Atoi(v)
				return strconv.Itoa(i + 1)
			})
		}),
	).Class("counter")
}
```

Reactivity is achieved through **Signals**. When a signal changes, only the bound DOM nodes are updated. No `Update()` calls are needed.

### Component Patterns: Declarative Wiring (The Canonical Way)

The canonical way to build components is to describe the entire UI and its behavior inside `Render()`.

1.  **Events in Render**: Attach event listeners directly to elements using the typed methods (`.OnClick(handler)`, `.OnKeyDown(handler)`, …).
2.  **Bindings in Render**: Use `.BindText()`, `.BindClass()`, etc., to link signals to DOM attributes or content.
3.  **Type-safe Pairing**: Use `.For(other *Element)` for `<label for>` pairing.
    Use `.DescribedBy(help, errSpan)` for `aria-describedby`: it references the minted IDs of the
    describing elements (help text, error message), never a hand-composed id.
4.  **Autofocus**: Use `.Autofocus()` to focus an element when it first appears.

```go
func (c *MyComponent) Render() *dom.Element {
    toggle := html.Input("checkbox").Class("toggle")

    return html.Div(
        html.Label().For(toggle).Text("Click me"),
        toggle,
    )
}
```

**Why value embed?** TinyGo has a simple GC — value embedding keeps the struct and its `Element` identity in a single allocation.

### Component Lifecycle (WASM only)

The component lifecycle proceeds in a deterministic sequence of hooks and engine operations:

1. **`Init(ctx dom.Ctx)` (Optional)**: Called once when the component is first mounted. Use it to initialize signals or register cleanups via `ctx.OnCleanup(fn)`.
2. **`Render() *dom.Element`**: Called to build the initial DOM tree or when subtrees are re-rendered.
3. **Insertion**: The markup produced by `Render()` is inserted into the document.
4. **Wire Bindings & Events**: The reactive engine binds signals and registers event handlers to the actual DOM elements.
5. **Children's `Mounted()`**: Child components' `Mounted()` hooks are fired recursively from the deepest level up.
6. **Own `Mounted()`**: Fired after the component's markup is fully in the document, all bindings are wired, and all children have been mounted. This is the first safe moment where imperative DOM operations (e.g., `Get(id)`, focusing, measuring, scrolling) can be performed.

#### Re-render Lifecycle Decision
On every re-render (`update`), the component's root elements and markup are replaced wholesale in the DOM. Because any attributes or event listeners attached to the old DOM nodes are lost, **`Mounted()` is triggered again on every re-render (`update`)** after the new nodes have been inserted and wired. This ensures any imperative DOM attachments can be re-established.

7. **Signal Patches**: When a signal changes, the engine surgically updates the bound DOM node.
8. **Cleanup**: When a component is unmounted, all its signal subscriptions and `OnCleanup` functions are automatically executed.

### Reaching Live Nodes: `Key` + `Ref()`

An element id names a node **globally**, so it can only be chosen by whoever sees the whole page — the application or the chassis. A component cannot know how many copies of itself are on screen, so any id it invents is a collision waiting for the second instance: two `calendarslider`s on one page both wrote `id="cs-m-2026-09"` and `claimID` panicked.

The component therefore never names a node. It keeps the `*Element` it built, marks it with `Key`, and asks it for its live node:

- **`Key(string)`** — the author's identity contract (`BindChildren` already reconciles on it). It also makes the element addressable: during the WASM pass `dom` assigns it a generated id. SSR emits none, so `(*Element).String()` stays byte-identical across renders.
- **`Ref() (Reference, bool)`** — the live DOM handle for that element. `false` before it has been rendered, and on the backend where there is no live DOM. It never mints an id (that would produce one no node carries, and a silent miss), so an element without a `Key` and without events or bindings simply answers `false`.

`ID()` remains correct for elements the application or chassis declares outside any component — page roots like `"app"` / `"body"`, and hooks for externally-authored CSS.

Worked example: see the `Key` + `Ref` section of [README.md](../README.md).

### Component Assets (Backend only)
To bundle styles/icons, implement these interfaces:
- `CSSProvider`: `RenderCSS() any` (Expected to return `*css.Stylesheet` for SSR)

## 4. Events & Bindings

### Events
The `dom.Event` interface provides safe access to the JS Event without `syscall/js`:
- `PreventDefault()`, `StopPropagation()`
- `TargetValue() string`
- `TargetID() string`

### Page-level listeners
- `OnScrollCapture(handler func(scrollTop float64))`: Registers a `scroll` listener on `document` in **capture phase**, so it fires for **any** scroller in the page.
  This exists because the `scroll` event does **not bubble** — it fires only on the element that actually scrolled. A shell that wants to react to the scroll of its content cannot know which descendant of which component overflows, and per-element bubble-phase handlers (`.OnClick()`, …) would force it to know other packages' internals. Capture phase sees the event descend to any descendant.
  `scrollTop` is the vertical position of the element that fired the event. With several scrollers on screen, values interleave — compare with a threshold, never assume a continuous series. There is no way to unregister it: it is a document listener that lives as long as the page. (Backend: no-op — SSR has no scroll.)
- `OnUserActivity(handler func())`: Registers the presence event set (`pointermove`, `pointerdown`, `keydown`, `wheel`, `scroll`) on `document` in **capture phase**, so the handler is called when the user does anything anywhere in the page.
  This exists because presence is a document-level fact, not an element-level fact. Registering presence listeners on a component's root element fails in three ways: `mouseenter` fires only once upon crossing the boundary and does not repeat with movement, `keydown` only arrives if focus is inside that subtree, and elements mounted outside the subtree (portals, overlays, toasts) emit no events to it. All three failure modes disappear with capture-phase document listeners.
  The handler receives no arguments (the only fact is that activity occurred) and is throttled to at most ~1 call/second. `dom` owns no timer, threshold, or concept of "idle". Register once; there is no way to unregister it. (Backend: no-op.)

### Bindings (Reactivity)
Bindings link a `Signal` to a DOM property. When the signal's value changes, the DOM is patched automatically.

- `.BindText(s *SignalString)`: `textContent` tracks the signal.
- `.BindAttr(name string, s *SignalString)`: Attribute tracks the signal.
- `.BindClass(class string, on *SignalBool)`: Class is toggled based on the signal.
- `.BindAttrBool(name string, on *SignalBool)`: Boolean attribute (e.g., `disabled`, `checked`) tracks the signal.
- `.BindState(s StateAttr, on *SignalBool)` / `.BindStateFunc(s StateAttr, fn func() bool)` / `.SetState(s StateAttr)`: write a widget state (`data-x="true"`). **The only way to write one** — `widget.State` satisfies `StateAttr`; the value the stylesheet selects on comes from the state itself. Not `BindAttrBool`: that writes `data-x=""`, which no data-state selector matches.
- `.Bind(s *SignalString)`: Two-way binding for `<input>` and `<textarea>`.

### Reactive Structure
- `Show(cond *SignalBool, build func() *Element)`: mounts the subtree `build` returns only while cond is
  true (built lazily, unmounted when false). The container is a `<slot>`: outside a shadow tree it is
  `display: contents`, so it adds no box — no stray gap in a flex/grid parent, and the child lays out as the
  parent's own item.
- `BindChildren(s *SignalNodes)`: A container whose children track a list of nodes. Use `.Key(string)` on child elements for stable identity during reconciliation.

## 5. Void Elements
The library handles self-closing tags correctly for:
- `Input(type)`, `Img(src, alt)`, `Br()`, `Hr()` (when using builders from `webtyp/html` or `webtyp/image`).
These return elements with the `void` flag set, preventing the rendering of a closing tag.

## 6. Build Split Strategy
- `dom_wasm.go` & `element_wasm.go`: Implementation using `webtyp/js`.
- `dom_backend.go` & `dom_stub.go` (`!wasm`): No-op / server-side logic for compilation safety.
- **WASM Memory Safety**: `Unmount` automatically releases all saved `js.FuncOf` event listeners.

## 7. LocalStorage API (WASM only)

The `dom` package provides a type-safe wrapper for the browser's `localStorage` with built-in quota management.

- `LocalStorageAvailable() bool`: Checks if storage is accessible (handles iframe sandboxes and private modes).
- `LocalStorageGet(key) (string, error)`: Retrieves a value. Returns `("", nil)` if the key is absent.
- `LocalStorageSet(key, value) error`: Persists a value. Enforces a 64KB per-value limit and a 4MB total budget to prevent crashes.
- `LocalStorageDel(key) error`: Removes a specific key.
- `LocalStorageClear() error`: Wipes all storage for the origin.

> [!NOTE]
> Quota tracking is done in-memory for performance. It assumes `dom` is the only writer for the origin during the session.

## 8. DocumentAttr API

Used to manipulate attributes on `document.documentElement` (the `<html>` tag), which is typically used for theme switching or language settings.

- `SetDocumentAttr(attr, value string)`: Sets an attribute. Passing `""` as value removes the attribute.
- `GetDocumentAttr(attr string) string`: Reads an attribute. Returns `""` if absent.

On the backend (`!wasm`), these are no-ops and return `""`, ensuring SSR safety and consistency with `GetHash()`.

## 9. Default Theme (`RootCSS`)

`dom/ssr.go` ships the default `:root { … }` theme of the framework via a single static function:

```go
//go:build !wasm

package dom

import (
	"webtyp.com/css"
	_ "embed"
)

//go:embed theme.css
var rootCSS string

func RootCSS() *css.Stylesheet { return css.New(css.Raw(rootCSS)) }
```

`theme.css` is the **single source of truth** for the default tokens — colors, spacing, layout heights, dark-mode media query. There is no `CssVars` struct, no `DefaultCssVars()` constructor, no programmatic builder; the theme is plain CSS.

### Override

`dom` does not import `sitec`. The contract is the `RootCSSProvider` interface and the free function `RootCSS`. `webtyp/sitec` discovers it via AST extraction during `LoadSSRModules()` and routes the result to the `open` slot of `<head>`.

Apps override the default by exposing their own `RootCSS()` from the project root's `ssr.go`. The single-override rule lives in `sitec` (root project wins, dom is fallback, third-party modules are ignored with a warning). See [`sitec/docs/ASSETMIN_SSR.md`](https://github.com/webtyp/sitec/blob/main/docs/ASSETMIN_SSR.md).

### Distinction from `CSSProvider`

- `RootCSS()` (free function in `ssr.go`) → document-level `:root` tokens, single winner. Returns `any` (expected `*css.Stylesheet`).
- `CSSProvider.RenderCSS()` (component method) → per-component scoped styles, accumulate normally. Returns `any` (expected `*css.Stylesheet`).

These are intentionally separate: theme tokens are global and must not stack, while component styles are local and naturally compose.

## 10. Escapado y confianza

El serializador de HTML de `dom` aplica escapado por defecto a todos los nodos de texto y valores de atributos para prevenir vulnerabilidades de XSS almacenado y reflejado.

- **`Text(string)`**: escapa siempre los caracteres especiales HTML (`&`, `<`, `>`, `"`, `'`).
- **`Raw(TrustedHTML)`**: agrega marcado crudo sin escapar. Exige explícitamente una instancia de `TrustedHTML`.
- **`Trust(html string) TrustedHTML`**: es la ÚNICA forma de producir un `TrustedHTML`. Su presencia en el código fuente hace que cualquier exención al escapado sea inmediatamente auditable mediante `grep -rn "dom.Trust(" .`.
- **Bindings (`BindText`, `BindTextFunc`, etc.)**: el valor de las señales se escapa automáticamente al serializar.

Regla de uso: `Trust` se debe utilizar ÚNICAMENTE con literales del propio código o con el resultado de builders confiables del ecosistema, NUNCA con datos provenientes de peticiones, bases de datos o servicios externos.

## 11. Reference Mutation API

`dom.Get(id)` returns a `Reference` — a live handle to a DOM node. Use its mutation methods to update the element **in-place** without re-rendering.

> [!IMPORTANT]
> `dom.Render(parentID, comp)` calls `cleanupChildren()` before writing new `innerHTML`, which **destroys all event listeners** registered via the typed `ref.On*()` methods. Always prefer in-place mutation over re-rendering when you only need to change a value, attribute, or text.

| Method | JS equivalent | Use case |
|--------|---------------|----------|
| `ref.SetValue(v string)` | `element.value = v` | Reset input / textarea / select |
| `ref.SetAttr(key, value string)` | `element.setAttribute(key, value)` | Add/set attribute. Pass `""` for boolean attrs (`"disabled"`) |
| `ref.RemoveAttr(key string)` | `element.removeAttribute(key)` | Remove attribute |
| `ref.SetText(text string)` | `element.textContent = text` | Update visible text safely (no HTML parsing — XSS-safe) |

### Example: form loading state

```go
ref, _ := dom.Get("submit-btn")

// Show loading (in-place — listener survives)
ref.SetAttr("disabled", "")
ref.SetText("Enviando…")

// Restore (in-place — listener still alive)
ref.RemoveAttr("disabled")
ref.SetText("Enviar")
```

### Why not `SetInnerHTML`?

`SetText` maps to `element.textContent`, which treats the string as **plain text** — safe for user-supplied content. `innerHTML` interprets HTML and would require the caller to sanitize input. If controlled HTML injection is ever needed, a separate `SetInnerHTML` should be added with explicit XSS risk documentation.

### Backend behavior

On `!wasm` builds, all mutation methods are **no-ops** in `elementStub`. This is intentional — SSR never holds live DOM handles.

