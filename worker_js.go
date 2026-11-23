//go:build js && wasm

package prx

import (
	"encoding/json"
	"sync"
	"syscall/js"
)

// workerIn is a message for one of the worker's pages, by the host's id.
type workerIn struct {
	WorkerIn

	PageID string `json:"page_id"`
}

// RunWorker serves the app's pages in the browser's worker and never
// returns: the host calls piperunPlugin.call with a message's JSON and
// gets the answer's, and hears what a page changes on its own through
// piperunPush(pageID, json). piperunReady is called once it can be called.
func RunWorker(app Component) {
	var (
		mu    sync.Mutex
		pages = map[string]*BrowserPage{}
	)

	call := js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) != 1 {
			return `{"error":"one message"}`
		}

		var in workerIn
		if err := json.Unmarshal([]byte(args[0].String()), &in); err != nil {
			return answerJSON(WorkerOut{Error: err.Error()})
		}

		if in.Op == WorkerStart {
			id := in.PageID
			bp, out := StartPage(app, in.WorkerIn, func(o WorkerOut) {
				js.Global().Call("piperunPush", id, answerJSON(o))
			})

			if bp != nil {
				mu.Lock()
				pages[id] = bp
				mu.Unlock()
			}

			return answerJSON(out)
		}

		mu.Lock()
		bp, ok := pages[in.PageID]
		if in.Op == WorkerClose {
			delete(pages, in.PageID)
		}
		mu.Unlock()

		if !ok {
			return answerJSON(WorkerOut{Error: "no page " + in.PageID})
		}

		return answerJSON(bp.Handle(in.WorkerIn))
	})

	js.Global().Set("piperunPlugin", js.ValueOf(map[string]any{"call": call}))

	if ready := js.Global().Get("piperunReady"); ready.Type() == js.TypeFunction {
		ready.Invoke()
	}

	select {}
}

func answerJSON(o WorkerOut) string {
	raw, err := json.Marshal(o)
	if err != nil {
		return `{"error":"the answer isn't JSON"}`
	}

	return string(raw)
}
