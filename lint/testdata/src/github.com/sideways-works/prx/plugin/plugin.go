// Package plugin is a stand-in for prx/plugin.
package plugin

import "github.com/sideways-works/prx"

type Option func()

func Init(func(*prx.Ctx) prx.Node, ...Option) {}

func Provide[T any](any) Option { return nil }

type Secrets interface {
	Secret(name string) (string, error)
}
