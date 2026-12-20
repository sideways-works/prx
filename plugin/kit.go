//go:build !(js && wasm)

package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"time"

	"github.com/sideways-works/prx"
)

// HostFunc answers a host call, as a host would: a test's fake.
type HostFunc func(c prx.HostCall) prx.HostAnswer

// Ask makes the call and reads its answer into out.
func (f HostFunc) Ask(c prx.HostCall, out any) error {
	if f == nil {
		return &prx.HostError{Call: c.Call, Why: "the test has no host"}
	}

	a := f(c)
	if a.Error != "" {
		return &prx.HostError{Call: c.Call, Why: a.Error}
	}

	if out == nil || len(a.Answer) == 0 {
		return nil
	}

	if err := json.Unmarshal(a.Answer, out); err != nil {
		return fmt.Errorf("plugin: %s's answer: %w", c.Call, err)
	}

	return nil
}

// SecretMap are secrets a test gives.
type SecretMap map[string]string

// Secret is the named secret.
func (m SecretMap) Secret(name string) (string, error) {
	v, ok := m[name]
	if !ok {
		return "", fmt.Errorf("%w: %s", errNoSecret, name)
	}

	return v, nil
}

// Kit drives an app as the host does, in a test: the same options as
// Init, so a test provides its own fakes, and a fake host.
type Kit struct {
	Plugin *Plugin
	Host   HostFunc
}

// NewKit makes a kit of the app with opts, secrets and a fake host.
func NewKit(app prx.Component, host HostFunc, secrets Secrets, opts ...Option) (*Kit, error) {
	if secrets == nil {
		secrets = SecretMap{}
	}

	p, err := newWith(app, secrets, opts...)
	if err != nil {
		return nil, err
	}

	// a test runs its server functions as plain calls, unwrapped
	p.Runtime.PlainCalls = true

	return &Kit{Plugin: p, Host: host}, nil
}

// Shows asks a page whether it has anything to show for props, as the host
// asks before it draws the page's link or tab.
func (k *Kit) Shows(ctx context.Context, page string, caller prx.Caller, props map[string]string) (bool, error) {
	p := &KitPage{k: k, call: prx.Call{Page: page, Caller: caller, Props: props, At: time.Unix(1_800_000_000, 0).UTC()}}

	raw, err := p.Read(ctx, prx.ReadShows)
	if err != nil {
		return false, err
	}

	var yes bool
	if err := json.Unmarshal(raw, &yes); err != nil {
		return false, fmt.Errorf("plugin: %w", err)
	}

	return yes, nil
}

// KitPage is a page the kit opened: what the host keeps of it.
type KitPage struct {
	k     *Kit
	call  prx.Call
	State map[string]json.RawMessage
	Data  map[string]json.RawMessage
	Errs  map[string]string
	// Last is the last answer.
	Last prx.Answer
}

// Open renders a page from scratch as caller, in lang, with props.
func (k *Kit) Open(ctx context.Context, page string, caller prx.Caller, lang string, props map[string]string) (*KitPage, error) {
	p := &KitPage{k: k, call: prx.Call{Page: page, Caller: caller, Lang: lang, Props: props, At: time.Unix(1_800_000_000, 0).UTC()}}

	a, err := p.do(ctx, prx.CallUI, p.call, k.Host)
	if err != nil {
		return nil, err
	}

	p.keep(a)

	return p, nil
}

func (p *KitPage) do(ctx context.Context, call string, c prx.Call, host prx.Host) (prx.Answer, error) {
	in, err := json.Marshal(c)
	if err != nil {
		return prx.Answer{}, fmt.Errorf("plugin: %w", err)
	}

	out, err := p.k.Plugin.Runtime.Handle(ctx, call, in, host)
	if err != nil {
		return prx.Answer{}, err
	}

	var a prx.Answer
	if err := json.Unmarshal(out, &a); err != nil {
		return prx.Answer{}, fmt.Errorf("plugin: the answer: %w", err)
	}

	return a, nil
}

func (p *KitPage) keep(a prx.Answer) {
	p.Last, p.State, p.Data, p.Errs = a, a.State, a.Data, a.DataErrors
}

// with is the page's call with its state and data.
func (p *KitPage) with() prx.Call {
	c := p.call
	c.State, c.Data, c.DataErrors = maps.Clone(p.State), maps.Clone(p.Data), maps.Clone(p.Errs)

	if c.State == nil {
		c.State = map[string]json.RawMessage{}
	}

	return c
}

// Event applies an event, as the host does once it checked it.
func (p *KitPage) Event(ctx context.Context, e prx.Input) (prx.Answer, error) {
	c := p.with()
	c.Event = &e

	a, err := p.do(ctx, prx.CallUI, c, p.k.Host)
	if err != nil {
		return prx.Answer{}, err
	}

	p.keep(a)

	return a, nil
}

// Again renders the page again from the cells it holds, as a host
// answers a page's {"again": true}: no event, and none of the answers it
// holds, so the page reads anew.
func (p *KitPage) Again(ctx context.Context) (prx.Answer, error) {
	c := p.with()
	c.Data, c.DataErrors = nil, nil

	a, err := p.do(ctx, prx.CallUI, c, p.k.Host)
	if err != nil {
		return prx.Answer{}, err
	}

	p.keep(a)

	return a, nil
}

// Props moves the page to new props, as a host does when its address
// changes: the page renders as opened there, its state anew, with the
// answers it holds.
func (p *KitPage) Props(ctx context.Context, props map[string]string) (prx.Answer, error) {
	p.call.Props = maps.Clone(props)
	c := p.with()
	c.State = map[string]json.RawMessage{}

	a, err := p.do(ctx, prx.CallUI, c, p.k.Host)
	if err != nil {
		return prx.Answer{}, err
	}

	p.keep(a)

	return a, nil
}

// Notify runs an effect, when it mounts or with changes its watches saw.
func (p *KitPage) Notify(ctx context.Context, effect string, changes ...prx.Change) (prx.Answer, error) {
	c := p.with()
	c.Effect, c.Changes = effect, changes

	a, err := p.do(ctx, prx.CallNotify, c, p.k.Host)
	if err != nil {
		return prx.Answer{}, err
	}

	p.keep(a)

	return a, nil
}

// Read makes a read as the browser asks for it.
func (p *KitPage) Read(ctx context.Context, read string, args ...any) (json.RawMessage, error) {
	c := p.call
	c.Read = read

	for _, a := range args {
		raw, err := json.Marshal(a)
		if err != nil {
			return nil, fmt.Errorf("plugin: %w", err)
		}

		c.Args = append(c.Args, raw)
	}

	a, err := p.do(ctx, prx.CallRead, c, p.k.Host)
	if err != nil {
		return nil, err
	}

	if a.Error != "" {
		return nil, fmt.Errorf("%w: %s", errCall, a.Error)
	}

	return a.Value, nil
}

// Source joins a server run until ctx ends, each change of its cells
// kept and handed to seen.
func (p *KitPage) Source(ctx context.Context, server string, seen func(cells map[string]json.RawMessage)) error {
	c := p.with()
	c.Server = server

	host := HostFunc(func(hc prx.HostCall) prx.HostAnswer {
		if hc.Call != prx.HostCells {
			return prx.HostAnswer{Call: hc.Call, ID: hc.ID, Error: "a server run only sends cells"}
		}

		var cells map[string]json.RawMessage
		if err := json.Unmarshal(hc.Body, &cells); err != nil {
			return prx.HostAnswer{Call: hc.Call, ID: hc.ID, Error: err.Error()}
		}

		if seen != nil {
			seen(cells)
		}

		return prx.HostAnswer{Call: hc.Call, ID: hc.ID}
	})

	in, err := json.Marshal(c)
	if err != nil {
		return fmt.Errorf("plugin: %w", err)
	}

	_, err = p.k.Plugin.Runtime.Handle(ctx, prx.CallSource, in, host)

	return err
}
