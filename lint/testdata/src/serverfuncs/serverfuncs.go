// Package serverfuncs has server functions, well made and not.
package serverfuncs

import (
	"context"
	"time"

	"github.com/sideways-works/piperun/prx"
)

type order struct {
	ID    string
	At    time.Time
	Lines []line
	note  func()
}

type line struct {
	Count map[string]int
	Skip  chan int `json:"-"`
}

// good returns a future of what JSON encodes.
func good(ctx context.Context, id string, n int, o order) prx.Future[[]order] { // want good:"server function"
	// piperun:use-server requires=orders:read
	return prx.Resolve([]order{o})
}

func noFuture(ctx context.Context) []order { // want `server function noFuture: it returns prx.Future\[T\]`
	// piperun:use-server
	return nil
}

func noContext(id string) prx.Future[int] { // want `server function noContext: it takes a context.Context first`
	// piperun:use-server
	return prx.Resolve(1)
}

func takesFunc(ctx context.Context, done func()) prx.Future[int] { // want `server function takesFunc: argument done of type func\(\) can't be encoded: a func`
	// piperun:use-server
	return prx.Resolve(1)
}

func takesAny(ctx context.Context, v any, c chan int) prx.Future[int] { // want `argument v of type any can't be encoded: a interface value` `argument c of type chan int can't be encoded: a chan`
	// piperun:use-server
	return prx.Resolve(1)
}

func answersError(ctx context.Context) prx.Future[error] { // want `its result error can't be encoded: a interface value`
	// piperun:use-server
	return prx.Resolve[error](nil)
}

type store struct{ cache map[string]string }

func (s *store) lookup(ctx context.Context, key string) prx.Future[string] { // want `server function lookup: its receiver \*store holds server state \(fields cache\): make it a plain function`
	// piperun:use-server
	return prx.Resolve(s.cache[key])
}

type stateless struct{}

func (stateless) ping(ctx context.Context) prx.Future[bool] { // want ping:"server function"
	// piperun:use-server
	return prx.Resolve(true)
}

func badWords(ctx context.Context) prx.Future[bool] {
	// piperun:use-server now // want `use-server takes requires=<access> alone, use-client nothing`
	return prx.Resolve(true)
}

// notServer only mentions the words later in its body.
func notServer() int {
	n := 1
	// piperun:use-server
	return n
}

var _ = order{note: nil}
