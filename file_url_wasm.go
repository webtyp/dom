package dom

import "webtyp.com/js"

// FileURL keeps data in the browser as a file of the given type and returns a "blob:" URL that an <img>, <iframe> or
// <video> can show. Free it with ReleaseFileURL when the element no longer shows it.
//
//	src := dom.FileURL(photo, "image/jpeg") // Img().Set(Src(src))
func FileURL(data []byte, mime string) string {
	arr := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(arr, data)
	parts := js.Global().Get("Array").New(1)
	parts.SetIndex(0, arr)
	opts := js.Global().Get("Object").New()
	opts.Set("type", mime)
	return js.Global().Get("URL").Call("createObjectURL", js.Global().Get("Blob").New(parts, opts)).String()
}

// ReleaseFileURL frees the bytes behind a URL FileURL gave; "" is ignored.
func ReleaseFileURL(url string) {
	if url != "" {
		js.Global().Get("URL").Call("revokeObjectURL", url)
	}
}
