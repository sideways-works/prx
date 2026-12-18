package plugin

import (
	"reflect"
	"sync"
)

// given are the types a host's client package gives every plugin, by type.
var given sync.Map //nolint:gochecknoglobals // filled by the host's package init

// Given makes T something every constructor, and prx.UseDependency, may
// ask for without a provider: a host's client package calls it from its
// init, so a plugin that imports the package can ask for its client.
// build is called once per ask and answers the value to give.
func Given[T any](build func() T) {
	given.Store(reflect.TypeFor[T](), func() any { return build() })
}

// givenBy is the builder of a given type.
func givenBy(t reflect.Type) (func() any, bool) {
	v, ok := given.Load(t)
	if !ok {
		return nil, false
	}

	f, ok := v.(func() any)

	return f, ok
}
