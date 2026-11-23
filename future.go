package prx

import "errors"

// Future is what a server function answers: its value or why it failed,
// or, in the browser while the server's answer is on its way, pending. A
// pending future counts as data on its way: what depends on it shows
// stale until it settles, and a first load holds its room ([Suspense]).
type Future[T any] struct {
	v       T
	err     error
	pending bool
}

// Resolve is a future settled with v.
func Resolve[T any](v T) Future[T] { return Future[T]{v: v} }

// Reject is a future that failed with err; one that failed with
// [ErrPending] is pending.
func Reject[T any](err error) Future[T] {
	if errors.Is(err, ErrPending) {
		return Future[T]{pending: true}
	}

	return Future[T]{err: err}
}

// Settle is a future of v, or of err when it isn't nil.
func Settle[T any](v T, err error) Future[T] {
	if err != nil {
		return Reject[T](err)
	}

	return Resolve(v)
}

// Await is the future's value and error; [ErrPending] while it is pending.
func (f Future[T]) Await() (T, error) {
	if f.pending {
		var zero T

		return zero, ErrPending
	}

	return f.v, f.err
}

// Value is the future's value, the zero value while pending or failed.
func (f Future[T]) Value() T { return f.v }

// Err is why the future failed; nil while it is pending.
func (f Future[T]) Err() error { return f.err }

// Pending says the server's answer is on its way.
func (f Future[T]) Pending() bool { return f.pending }

// Loading says the same, for [Suspense].
func (f Future[T]) Loading() bool { return f.pending }

// Ready says the future holds its value.
func (f Future[T]) Ready() bool { return !f.pending && f.err == nil }
