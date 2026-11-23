//go:build !(js && wasm)

package plugin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/sideways-works/piperun/prx/piperun"
)

// provider is one Provide: the type it provides and the constructor that
// builds it from the types its parameters name.
type provider struct {
	t      reflect.Type
	fn     reflect.Value
	needs  []reflect.Type
	errOut bool
}

var (
	// ErrGraph is a dependency graph that can't be built: a type nothing
	// provides, one provided twice, or a cycle.
	ErrGraph       = errors.New("plugin: the dependencies")
	errConstructor = errors.New("plugin: a constructor")
)

var (
	ctxType     = reflect.TypeFor[context.Context]()
	secretsType = reflect.TypeFor[Secrets]()
	clientType  = reflect.TypeFor[*piperun.Client]()
	errType     = reflect.TypeFor[error]()
)

// newProvider reads a constructor's parameters and results: T, or T and
// an error.
func newProvider(t reflect.Type, constructor any) (provider, error) {
	if k := t.Kind(); k != reflect.Pointer && k != reflect.Interface {
		return provider{}, fmt.Errorf("%w: Provide[%s]: a type is a pointer or an interface", errConstructor, t)
	}

	fn := reflect.ValueOf(constructor)
	ft := fn.Type()

	if ft.Kind() != reflect.Func || fn.IsNil() {
		return provider{}, fmt.Errorf("%w: Provide[%s]: %T isn't a function", errConstructor, t, constructor)
	}

	switch {
	case ft.NumOut() == 1 && ft.Out(0).AssignableTo(t):
	case ft.NumOut() == 2 && ft.Out(0).AssignableTo(t) && ft.Out(1) == errType:
	default:
		return provider{}, fmt.Errorf("%w: Provide[%s]: %s answers neither %s nor (%s, error)", errConstructor, t, ft, t, t)
	}

	if ft.IsVariadic() {
		return provider{}, fmt.Errorf("%w: Provide[%s]: %s takes a variable number of arguments", errConstructor, t, ft)
	}

	p := provider{t: t, fn: fn, errOut: ft.NumOut() == 2}
	for in := range ft.Ins() {
		p.needs = append(p.needs, in)
	}

	return p, nil
}

// root says whether every constructor may ask for t without a provider:
// the context, the secrets and piperun's client.
func root(t reflect.Type) bool { return t == ctxType || t == secretsType || t == clientType }

// check checks a graph without building anything: every type a
// constructor needs is provided once, and nothing needs itself.
func check(ps []provider) error {
	by := map[reflect.Type]provider{}

	var problems []string

	for _, p := range ps {
		if _, dup := by[p.t]; dup {
			problems = append(problems, fmt.Sprintf("%s is provided twice", p.t))

			continue
		}

		by[p.t] = p
	}

	for _, p := range ps {
		for _, n := range p.needs {
			if _, ok := by[n]; !ok && !root(n) {
				problems = append(problems, fmt.Sprintf("%s needs %s, which nothing provides", p.t, n))
			}
		}
	}

	// a depth-first walk finds each cycle once, by its first type
	const (
		unseen = iota
		walking
		walked
	)

	mark := map[reflect.Type]int{}

	var walk func(t reflect.Type, path []reflect.Type)

	walk = func(t reflect.Type, path []reflect.Type) {
		switch mark[t] {
		case walked:
			return
		case walking:
			i := slices.Index(path, t)
			names := make([]string, 0, len(path)-i+1)

			for _, c := range path[i:] {
				names = append(names, c.String())
			}

			problems = append(problems, "a cycle: "+strings.Join(append(names, t.String()), " needs "))

			return
		}

		mark[t] = walking

		for _, n := range by[t].needs {
			if _, ok := by[n]; ok {
				walk(n, append(path, t))
			}
		}

		mark[t] = walked
	}

	for _, p := range ps {
		walk(p.t, nil)
	}

	if len(problems) > 0 {
		return fmt.Errorf("%w: %s", ErrGraph, strings.Join(problems, "; "))
	}

	return nil
}

// container builds each provided type once, on first use, and closes
// what it built in reverse order.
type container struct {
	by      map[reflect.Type]provider
	secrets Secrets

	mu    sync.Mutex
	built map[reflect.Type]reflect.Value
	order []reflect.Type
}

func newContainer(ps []provider, secrets Secrets) (*container, error) {
	if err := check(ps); err != nil {
		return nil, err
	}

	c := &container{by: map[reflect.Type]provider{}, secrets: secrets, built: map[reflect.Type]reflect.Value{}}
	for _, p := range ps {
		c.by[p.t] = p
	}

	return c, nil
}

// Get is the process's value of type t, built with what it needs first.
func (c *container) Get(ctx context.Context, t reflect.Type) (any, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	v, err := c.get(ctx, t)
	if err != nil {
		return nil, err
	}

	return v.Interface(), nil
}

func (c *container) get(ctx context.Context, t reflect.Type) (reflect.Value, error) {
	switch t {
	case ctxType:
		return reflect.ValueOf(&ctx).Elem(), nil
	case secretsType:
		return reflect.ValueOf(&c.secrets).Elem(), nil
	case clientType:
		return reflect.ValueOf(piperun.New()), nil
	}

	if v, ok := c.built[t]; ok {
		return v, nil
	}

	p, ok := c.by[t]
	if !ok {
		return reflect.Value{}, fmt.Errorf("%w: nothing provides %s", ErrGraph, t)
	}

	args := make([]reflect.Value, 0, len(p.needs))

	for _, n := range p.needs {
		v, err := c.get(ctx, n)
		if err != nil {
			return reflect.Value{}, err
		}

		args = append(args, v)
	}

	out := p.fn.Call(args)
	if p.errOut && !out[1].IsNil() {
		err, _ := reflect.TypeAssert[error](out[1])

		return reflect.Value{}, fmt.Errorf("plugin: building %s: %w", t, err)
	}

	v := reflect.New(t).Elem()
	v.Set(out[0])

	c.built[t] = v
	c.order = append(c.order, t)

	return v, nil
}

// Close closes what was built that closes, the last built first.
func (c *container) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	var errs []error

	for _, t := range slices.Backward(c.order) {
		if cl, ok := reflect.TypeAssert[io.Closer](c.built[t]); ok && cl != nil {
			if err := cl.Close(); err != nil {
				errs = append(errs, fmt.Errorf("closing %s: %w", t, err))
			}
		}
	}

	c.built, c.order = map[reflect.Type]reflect.Value{}, nil

	return errors.Join(errs...)
}
