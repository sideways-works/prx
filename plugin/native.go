//go:build !(js && wasm)

package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/sideways-works/prx"
)

// Provide provides the type T, built by constructor: a function of the
// types it needs, answering T, or T and an error. context.Context and
// [Secrets] need no provider.
func Provide[T any](constructor any) Option {
	return Option(func(c *config) error {
		p, err := newProvider(reflect.TypeFor[T](), constructor)
		if err != nil {
			return err
		}

		c.providers = append(c.providers, p)

		return nil
	})
}

// fileSecrets reads approved secrets from their files.
type fileSecrets string

var errNoSecret = errors.New("plugin: no such secret: the manifest declares it and an admin approves it")

func (d fileSecrets) Secret(name string) (string, error) {
	if name == "" || strings.ContainsAny(name, "/\\") || name[0] == '.' {
		return "", fmt.Errorf("%w: %q", errNoSecret, name)
	}

	raw, err := os.ReadFile(filepath.Join(string(d), name)) //nolint:gosec // a name without a path
	if err != nil {
		return "", fmt.Errorf("%w: %s", errNoSecret, name)
	}

	return strings.TrimRight(string(raw), "\n"), nil
}

// Plugin is an app made ready by its options: what Init runs, and what a
// test drives.
type Plugin struct {
	Runtime *prx.Runtime

	cfg  config
	deps *container
}

// New makes the app ready, checking its options and its dependency graph
// without building anything.
func New(app prx.Component, opts ...Option) (*Plugin, error) {
	dir := SecretsAt
	if d := os.Getenv(SecretsEnv); d != "" {
		dir = d
	}

	return newWith(app, fileSecrets(dir), opts...)
}

func newWith(app prx.Component, secrets Secrets, opts ...Option) (*Plugin, error) {
	var cfg config

	for _, o := range opts {
		// a browser build leaves nil where a plugin.Provide was
		if o == nil {
			continue
		}

		if err := o(&cfg); err != nil {
			return nil, err
		}
	}

	ps := make([]provider, 0, len(cfg.providers))
	for _, p := range cfg.providers {
		if pv, ok := p.(provider); ok {
			ps = append(ps, pv)
		}
	}

	deps, err := newContainer(ps, secrets)
	if err != nil {
		return nil, err
	}

	rt := &prx.Runtime{App: app, Locales: cfg.locales, Deps: deps}
	if _, err := rt.Pages(); err != nil {
		return nil, err
	}

	return &Plugin{Runtime: rt, cfg: cfg, deps: deps}, nil
}

// Close closes the dependencies built, the last first.
func (p *Plugin) Close() error { return p.deps.Close() }

// Built are the dependencies built so far, in the order they were.
func (p *Plugin) Built() []string {
	p.deps.mu.Lock()
	defer p.deps.mu.Unlock()

	out := make([]string, 0, len(p.deps.order))
	for _, t := range p.deps.order {
		out = append(out, t.String())
	}

	return out
}

// Describe is the plugin's describe answer: Describe's object with ui.
func (p *Plugin) Describe() ([]byte, error) {
	d := map[string]any{}

	if p.cfg.describe != nil {
		raw, err := json.Marshal(p.cfg.describe)
		if err != nil {
			return nil, fmt.Errorf("plugin: describe: %w", err)
		}

		var base map[string]json.RawMessage
		if err := json.Unmarshal(raw, &base); err != nil {
			return nil, fmt.Errorf("plugin: describe isn't an object: %w", err)
		}

		for k, v := range base {
			d[k] = v
		}
	}

	described, err := p.Runtime.Describe()
	if err != nil {
		return nil, err
	}

	described.Module = p.cfg.module
	described.Bundle = p.cfg.bundle
	described.Elements = p.cfg.elements
	described.Mounts = append(described.Mounts, p.cfg.mounts...)

	ui, err := withBase(described, d["ui"])
	if err != nil {
		return nil, err
	}

	d["ui"] = ui

	if err := p.withTools(d); err != nil {
		return nil, err
	}

	out, err := json.Marshal(d)
	if err != nil {
		return nil, fmt.Errorf("plugin: describe: %w", err)
	}

	return out, nil
}

// withTools adds describe's mcp, the plugin's tools, when it has some:
// each full name, <plugin>.<tool>, within its bound.
func (p *Plugin) withTools(d map[string]any) error {
	if len(p.cfg.tools) == 0 {
		return nil
	}

	if _, ok := d["mcp"]; ok {
		return fmt.Errorf("plugin: %w: describe's mcp is set with plugin.Tool", prx.ErrTool)
	}

	var name string

	if raw, ok := d["name"].(json.RawMessage); ok {
		if err := json.Unmarshal(raw, &name); err != nil {
			return fmt.Errorf("plugin: describe's name isn't a string: %w", err)
		}
	}

	tools := p.cfg.toolInfos()
	if err := prx.CheckTools(name, tools); err != nil {
		return fmt.Errorf("plugin: %w", err)
	}

	d["mcp"] = prx.MCP{Protocol: prx.OperationProtocol, Tools: tools}

	return nil
}

// handle answers one of the plugin's own calls, describe and the tools'
// operation included.
func (p *Plugin) handle(call string, in []byte) ([]byte, error) {
	switch {
	case call == "describe":
		return p.Describe()
	case call == prx.CallOperation && len(p.cfg.tools) > 0:
		return p.cfg.operation(in)
	}

	h, ok := p.cfg.calls[call]
	if !ok {
		return nil, fmt.Errorf("%w: no call %q", errCall, call)
	}

	return h(call, in)
}

// withBase is the described pages' part of describe, with what Describe's
// own ui object adds to it; the pages' own fields win. A module is set
// with Module alone, a path the host serves from the release: a ui
// object that carries one, such as a script's source, is refused.
func withBase(described prx.Described, base any) (any, error) {
	raw, ok := base.(json.RawMessage)
	if !ok {
		return described, nil
	}

	var extra map[string]json.RawMessage
	if err := json.Unmarshal(raw, &extra); err != nil {
		return nil, fmt.Errorf("plugin: the ui of describe isn't an object: %w", err)
	}

	if _, ok := extra["module"]; ok {
		return nil, fmt.Errorf("plugin: %w: describe's ui.module is set with plugin.Module, a path inside the release", prx.ErrModule)
	}

	if _, ok := extra["elements"]; ok {
		return nil, fmt.Errorf("plugin: %w: describe's ui.elements are set with plugin.Elements", prx.ErrElement)
	}

	if _, ok := extra["bundle"]; ok {
		return nil, fmt.Errorf("plugin: %w: describe's ui.bundle is set with plugin.Bundle", prx.ErrBundle)
	}

	own, err := json.Marshal(described)
	if err != nil {
		return nil, fmt.Errorf("plugin: describe: %w", err)
	}

	var out map[string]json.RawMessage
	if err := json.Unmarshal(own, &out); err != nil {
		return nil, fmt.Errorf("plugin: describe: %w", err)
	}

	for k, v := range extra {
		if _, set := out[k]; !set {
			out[k] = v
		}
	}

	return out, nil
}
