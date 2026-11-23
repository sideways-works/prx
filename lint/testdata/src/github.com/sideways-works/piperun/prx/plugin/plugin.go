// Package plugin is a stand-in for piperun's prx/plugin.
package plugin

import "github.com/sideways-works/piperun/prx"

type Option func()

func Init(func(*prx.Ctx) prx.Node, ...Option) {}

func Provide[T any](any) Option { return nil }

type Secrets interface {
	Secret(name string) (string, error)
}
