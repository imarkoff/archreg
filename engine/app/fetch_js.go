//go:build js && wasm

package app

import (
	"errors"
	"fmt"
	"syscall/js"
)

type httpStatusError struct {
	URL    string
	Status int
}

func (e httpStatusError) Error() string {
	return fmt.Sprintf("%s: HTTP %d", e.URL, e.Status)
}

// httpGet uses the browser's fetch directly; net/http would add megabytes
// to the WASM file. Must be called from a goroutine, not the JS event loop.
func httpGet(u string) ([]byte, error) {
	return httpFetch(u, js.Undefined())
}

func httpPost(u, contentType string, body []byte) ([]byte, error) {
	headers := js.Global().Get("Object").New()
	headers.Set("Content-Type", contentType)
	opts := js.Global().Get("Object").New()
	opts.Set("method", "POST")
	opts.Set("headers", headers)
	opts.Set("body", string(body))
	return httpFetch(u, opts)
}

func httpFetch(u string, opts js.Value) ([]byte, error) {
	type res struct {
		b   []byte
		err error
	}
	ch := make(chan res, 1)
	var onResp, onBuf, onErr js.Func
	release := func() { onResp.Release(); onBuf.Release(); onErr.Release() }
	onErr = js.FuncOf(func(this js.Value, args []js.Value) any {
		msg := "fetch failed"
		if len(args) > 0 {
			msg = args[0].Call("toString").String()
		}
		ch <- res{err: errors.New(msg)}
		return nil
	})
	onBuf = js.FuncOf(func(this js.Value, args []js.Value) any {
		u8 := js.Global().Get("Uint8Array").New(args[0])
		b := make([]byte, u8.Get("length").Int())
		js.CopyBytesToGo(b, u8)
		ch <- res{b: b}
		return nil
	})
	onResp = js.FuncOf(func(this js.Value, args []js.Value) any {
		r := args[0]
		if !r.Get("ok").Bool() {
			ch <- res{err: httpStatusError{URL: u, Status: r.Get("status").Int()}}
			return nil
		}
		r.Call("arrayBuffer").Call("then", onBuf, onErr)
		return nil
	})
	if opts.IsUndefined() || opts.IsNull() {
		js.Global().Call("fetch", u).Call("then", onResp, onErr)
	} else {
		js.Global().Call("fetch", u, opts).Call("then", onResp, onErr)
	}
	r := <-ch
	release()
	return r.b, r.err
}
