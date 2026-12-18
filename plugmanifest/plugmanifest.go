// Package plugmanifest is prx's part of a plugin's manifest.yaml: the
// keys plugkit leaves to the product, each with its check, and the types
// a host reads them into. Pass Extensions to plugkit's manifest.ParseWith,
// repository.Options, store.Store, build and bundle; read the kept keys
// from Manifest.Extra with Read.
package plugmanifest

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/sideways-works/plugkit/manifest"
	"go.yaml.in/yaml/v3"
)

// The keys prx owns.
const (
	KeyLogo        = "logo"
	KeyColor       = "color"
	KeySpec        = "spec"
	KeySchemas     = "schemas"
	KeyAckTimeout  = "ack_timeout"
	KeyPermissions = "permissions"
	KeyNativeBuild = "native_build"
)

// EntryKeys are the keys of prx's that a repository manifest's entry may set.
var EntryKeys = []string{KeyLogo, KeyColor} //nolint:gochecknoglobals // a list to read

// KindMeta is a plugin of schemas alone.
const KindMeta = "meta"

// ErrManifest is a manifest prx refuses.
var ErrManifest = errors.New("manifest")

// Extensions are prx's keys with their checks and the files of the
// plugin's directory they name, which go into its zip; any other key
// plugkit doesn't read is refused with its line.
func Extensions() manifest.Extensions {
	return manifest.Extensions{
		KeyLogo:        {Check: func(n *yaml.Node) error { _, err := logoOf(n); return err }, Files: logoFiles},
		KeyColor:       {Check: func(n *yaml.Node) error { _, err := colorOf(n); return err }},
		KeySpec:        {Check: func(n *yaml.Node) error { _, err := SpecJSON(n); return err }},
		KeySchemas:     {Check: func(n *yaml.Node) error { _, err := schemasOf(n); return err }, Files: schemaFiles},
		KeyAckTimeout:  {Check: func(n *yaml.Node) error { _, err := ackTimeoutOf(n); return err }},
		KeyPermissions: {Check: func(n *yaml.Node) error { _, err := permissionsOf(n); return err }},
		KeyNativeBuild: {Check: func(n *yaml.Node) error { _, err := nativeBuildOf(n); return err }},
		KeyUI:          {Check: func(n *yaml.Node) error { _, err := uiOf(n); return err }, Files: uiFiles},
	}
}

// logoFiles are a logo's files, its URLs left out.
func logoFiles(n *yaml.Node) []string {
	l, err := logoForm(n)
	if err != nil {
		return nil
	}

	return slices.DeleteFunc(l.Files(), LogoURL)
}

// schemaFiles are each message's schema and its answer's.
func schemaFiles(n *yaml.Node) []string {
	s, err := schemasOf(n)
	if err != nil {
		return nil
	}

	var out []string
	for _, name := range slices.Sorted(maps.Keys(s)) {
		out = append(out, s[name].Message, s[name].Answer)
	}

	return out
}

// Keys are prx's keys, sorted.
func Keys() []string { return slices.Sorted(maps.Keys(Extensions())) }

// Values are prx's keys of one manifest, read.
type Values struct {
	Logo  Logo
	Color Color
	// Spec is the kind's own settings as JSON; nil when there are none.
	Spec        json.RawMessage
	Schemas     map[string]Schema
	AckTimeout  string
	Permissions []Permission
	// NativeBuild is a build that compiles for the node it runs on: only
	// a node of the platform it is for makes it.
	NativeBuild bool
	// UI is the plugin's own UI; UI.Bundle is nil without one.
	UI UI
}

// Read reads prx's keys of extra, a manifest's Extra, and checks what
// the key checks leave: schemas and ack_timeout belong to a plugin of kind
// meta, each permission's default is one of roles, the host's, and a color
// holds its themes' inks (ErrColor when it alone fails).
func Read(kind string, extra map[string]yaml.Node, roles Roles) (Values, error) {
	var (
		v   Values
		bad []string
	)

	read := func(key string, f func(*yaml.Node) error) {
		n, ok := extra[key]
		if !ok {
			return
		}

		if err := f(&n); err != nil {
			bad = append(bad, fmt.Sprintf("line %d: %s: %v", n.Line, key, err))
		}
	}

	read(KeyLogo, func(n *yaml.Node) (err error) { v.Logo, err = logoOf(n); return })
	read(KeyColor, func(n *yaml.Node) (err error) { v.Color, err = colorOf(n); return })
	read(KeySpec, func(n *yaml.Node) (err error) { v.Spec, err = SpecJSON(n); return })
	read(KeySchemas, func(n *yaml.Node) (err error) { v.Schemas, err = schemasOf(n); return })
	read(KeyAckTimeout, func(n *yaml.Node) (err error) { v.AckTimeout, err = ackTimeoutOf(n); return })
	read(KeyPermissions, func(n *yaml.Node) (err error) { v.Permissions, err = permissionsOf(n); return })
	read(KeyNativeBuild, func(n *yaml.Node) (err error) { v.NativeBuild, err = nativeBuildOf(n); return })
	read(KeyUI, func(n *yaml.Node) (err error) { v.UI, err = uiOf(n); return })

	if err := roles.Refusal(v.Permissions); err != nil {
		n := extra[KeyPermissions]
		bad = append(bad, fmt.Sprintf("line %d: %s: %v", n.Line, KeyPermissions, err))
	}

	if kind != KindMeta && (len(v.Schemas) > 0 || v.AckTimeout != "") {
		bad = append(bad, "schemas and ack_timeout belong to a plugin of kind "+KindMeta)
	}

	if why := v.Color.Refusal(); why != "" {
		n := extra[KeyColor]
		if len(bad) == 0 {
			return Values{}, fmt.Errorf("line %d: %w: %s", n.Line, ErrColor, why)
		}

		bad = append(bad, fmt.Sprintf("line %d: color: %s", n.Line, why))
	}

	if len(bad) > 0 {
		return Values{}, fmt.Errorf("%w: %s", ErrManifest, strings.Join(bad, "; "))
	}

	return v, nil
}

// ErrColor is a color its nodes' text and icon wouldn't read on: a value
// that is wrong, not one a newer prx might read.
var ErrColor = errors.New("color")

// EntryRefusal says which keys of a repository manifest's entry prx
// doesn't take there, or nil: an entry sets logo and color alone.
func EntryRefusal(extra map[string]yaml.Node) error {
	var bad []string

	for _, k := range slices.Sorted(maps.Keys(extra)) {
		if !slices.Contains(EntryKeys, k) {
			n := extra[k]
			bad = append(bad, fmt.Sprintf("line %d: %s: a plugin's own manifest sets it, not its entry", n.Line, k))
		}
	}

	if len(bad) > 0 {
		return fmt.Errorf("%w: %s", ErrManifest, strings.Join(bad, "; "))
	}

	return nil
}

// fields walks a mapping's keys, refusing one that isn't among keys.
func fields(n *yaml.Node, what string, keys []string, each func(k string, v *yaml.Node) error) error {
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: %s", n.Line, what) //nolint:err113 // says what it takes
	}

	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]

		if !slices.Contains(keys, k.Value) {
			takes := keys[0]
			if len(keys) > 1 {
				takes = strings.Join(keys[:len(keys)-1], ", ") + " and " + keys[len(keys)-1]
			}

			return fmt.Errorf("line %d: field %s not found: it takes %s", k.Line, k.Value, takes) //nolint:err113 // says what it takes
		}

		if err := each(k.Value, v); err != nil {
			return err
		}
	}

	return nil
}

// scalar is a scalar's value as a string; null is refused.
func scalar(n *yaml.Node, what string) (string, error) {
	if n.Kind != yaml.ScalarNode || n.ShortTag() == "!!null" {
		return "", fmt.Errorf("line %d: %s", n.Line, what) //nolint:err113 // says what it takes
	}

	return n.Value, nil
}

// nativeBuildOf reads native_build: true or false.
func nativeBuildOf(n *yaml.Node) (bool, error) {
	var b bool
	if n.Kind != yaml.ScalarNode || n.Decode(&b) != nil {
		return false, fmt.Errorf("line %d: true or false", n.Line) //nolint:err113 // says what it takes
	}

	return b, nil
}
