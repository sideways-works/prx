// Package prx is a stand-in for piperun's prx: the names the rules know.
package prx

import "context"

type Ctx struct{ context.Context }

type Node struct{}

func Text(string) Node { return Node{} }

type Future[T any] struct{ v T }

func Resolve[T any](v T) Future[T] { return Future[T]{v: v} }

func (f Future[T]) Value() T { return f.v }

type ServerFunc struct{}

func (ServerFunc) Call() error { return nil }

type ServerOption func()

func Requires(string) ServerOption { return nil }

func UseServer[F func(context.Context) | func(context.Context) error](*Ctx, F, ...ServerOption) ServerFunc {
	return ServerFunc{}
}

func UseDependency[T any](context.Context) T {
	var t T

	return t
}
