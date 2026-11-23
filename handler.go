package prx

import (
	"maps"
	"reflect"
	"strconv"
)

// Handler is what an element does when it is used: a closure that runs
// where the component runs, or a server function ([UseServer]) that runs
// in the plugin's process. Make one with [OnClick], [OnChange],
// [OnSubmit], [OnPage] or [OnClose].
type Handler struct {
	// id is the event's action on the wire: the handler's slot, which with
	// the element's key names it in both runtimes.
	id  string
	run func(in Input) error
	srv *ServerFunc
	// named is an action by name, for handlers written before callbacks.
	named string
}

// Values are a form's values by its controls' names.
type Values map[string]string

// Bool is a checkbox's value: "true" when ticked.
func (v Values) Bool(name string) bool { return v[name] == "true" }

// The slots a handler takes on an element: they name its event.
const (
	slotClick  = "@click"
	slotChange = "@change"
	slotSubmit = "@submit"
	slotPage   = "@page"
	slotClose  = "@close"
	slotSelect = "@select"
)

// Closed says whether an action names a handler's slot rather than an
// action by name: a closure's or a server function's event.
func Closed(action string) bool { return len(action) > 1 && action[0] == '@' }

// OnClick runs fn when a button, a check or a select-all box is used: a
// closure, one that may refuse with an error ([Refuse]), or a server
// function.
func OnClick[F func() | func() error | ServerFunc](fn F) Handler {
	switch f := any(fn).(type) {
	case func():
		return Handler{id: slotClick, run: func(Input) error { f(); return nil }}
	case func() error:
		return Handler{id: slotClick, run: func(Input) error { return f() }}
	case ServerFunc:
		return Handler{id: slotClick, srv: &f}
	}

	return Handler{}
}

// OnChange runs fn with the value chosen: a tab's key, a pressed segment.
func OnChange[F func(string) | func(string) error](fn F) Handler {
	switch f := any(fn).(type) {
	case func(string):
		return Handler{id: slotChange, run: func(in Input) error { f(in.Value); return nil }}
	case func(string) error:
		return Handler{id: slotChange, run: func(in Input) error { return f(in.Value) }}
	}

	return Handler{}
}

// OnSubmit runs fn with a form's or filters' values, or a server
// function.
func OnSubmit[F func(Values) | func(Values) error | ServerFunc](fn F) Handler {
	switch f := any(fn).(type) {
	case func(Values):
		return Handler{id: slotSubmit, run: func(in Input) error { f(Values(in.Values)); return nil }}
	case func(Values) error:
		return Handler{id: slotSubmit, run: func(in Input) error { return f(Values(in.Values)) }}
	case ServerFunc:
		return Handler{id: slotSubmit, srv: &f}
	}

	return Handler{}
}

// OnPage runs fn with the page a pager moved to, from 1.
func OnPage[F func(int) | func(int) error](fn F) Handler {
	pageOf := func(in Input) int {
		n, err := strconv.Atoi(in.Value)
		if err != nil || n < 1 {
			return 1
		}

		return n
	}

	switch f := any(fn).(type) {
	case func(int):
		return Handler{id: slotPage, run: func(in Input) error { f(pageOf(in)); return nil }}
	case func(int) error:
		return Handler{id: slotPage, run: func(in Input) error { return f(pageOf(in)) }}
	}

	return Handler{}
}

// OnClose runs fn when a dialog is closed.
func OnClose[F func() | func() error](fn F) Handler {
	h := OnClick(fn)
	h.id = slotClose

	return h
}

// Named is an action by its name, handled by [OnEvent].
//
// Deprecated: give the element a callback ([OnClick] and the others).
func Named(action string) Handler { return Handler{named: action} }

// Trigger is what an element sends when used: a [Handler], or, before
// callbacks, an action's name.
type Trigger interface{ ~string | Handler }

func handlerOf[A Trigger](a A) Handler {
	if h, ok := any(a).(Handler); ok {
		return h
	}

	return Named(reflect.ValueOf(a).String())
}

// action is the handler's action on the wire.
func (h Handler) action() string {
	if h.named != "" {
		return h.named
	}

	return h.id
}

// set puts a handler in an element's slot: on, the element's own event,
// or select, a data table's select-all box.
func (n Node) set(slot string, h Handler) Node {
	if h.run == nil && h.srv == nil && h.named == "" {
		misusef("an element's handler is empty")
	}

	if slot == slotSelect {
		if h.named == "" {
			h.id = slotSelect
		}

		n.Props.Select = h.action()
		n.sel = &h
	} else {
		n.Props.On = h.action()
		n.on = &h
	}

	if h.srv != nil {
		server := make(map[string]string, len(n.Props.Server)+1)
		maps.Copy(server, n.Props.Server)

		server[h.action()] = h.srv.requires
		n.Props.Server = server
	}

	return n
}
