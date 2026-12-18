package plugmanifest_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/sideways-works/plugkit/manifest"
	"go.yaml.in/yaml/v3"

	"github.com/sideways-works/prx/plugmanifest"
)

// logo and schemas name the files they carry, so a zip keeps them; a
// logo's URL is no file.
func TestLogosAndSchemasNameTheirFiles(t *testing.T) {
	const step = "name: x\nkind: step\nprogram: x\nplatforms: [linux/amd64]\n" +
		"build: {image: \"busybox@sha256:a46257e06c82ad85242d0d38077d0a52d9896389ca60a1a59d3463db586e5fa4\", run: [\"true\"]}\n"

	m, err := manifest.ParseWith([]byte(step+"logo: {light: img/l.svg, dark: \"https://cdn.example.com/d.svg\"}\n"), plugmanifest.Extensions())
	if err != nil || !slices.Equal(m.ExtraFiles, []string{"img/l.svg"}) {
		t.Fatalf("logo: %v %v", m.ExtraFiles, err)
	}

	meta := "name: x-meta\nkind: meta\nschemas: {opened: {message: o.json, answer: oa.json}, closed: {message: c.json, answer: ca.json}}\n"

	m, err = manifest.ParseWith([]byte(meta), plugmanifest.Extensions())
	if err != nil || !slices.Equal(m.ExtraFiles, []string{"c.json", "ca.json", "o.json", "oa.json"}) {
		t.Fatalf("schemas: %v %v", m.ExtraFiles, err)
	}
}

// value is the node of key in a manifest's text.
func value(t *testing.T, text, key string) *yaml.Node {
	t.Helper()

	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatal(err)
	}

	m := doc.Content[0]
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}

	t.Fatalf("%s has no %s", text, key)

	return nil
}

// extra is a manifest's text as plugkit's Extra holds it.
func extra(t *testing.T, text string) map[string]yaml.Node {
	t.Helper()

	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatal(err)
	}

	out := map[string]yaml.Node{}

	m := doc.Content[0]
	for i := 0; i+1 < len(m.Content); i += 2 {
		out[m.Content[i].Value] = *m.Content[i+1]
	}

	return out
}

func TestPrxOwnsEightKeys(t *testing.T) {
	want := []string{"ack_timeout", "color", "logo", "native_build", "permissions", "schemas", "spec", "ui"}
	if got := plugmanifest.Keys(); !slices.Equal(got, want) {
		t.Fatalf("keys %v", got)
	}
}

// Each key's check takes its forms and refuses anything else, saying why.
func TestEachKeysCheck(t *testing.T) {
	ext := plugmanifest.Extensions()

	for _, c := range []struct{ key, text, says string }{
		{"logo", "logo: logo.svg", ""},
		{"logo", "logo: {light: a.svg, dark: b.svg}", ""},
		{"logo", "logo: {dark: img/dark.png}", ""},
		{"logo", "logo: https://cdn.example.com/logo.svg", ""},
		{"logo", "logo: ../logo.svg", `light "../logo.svg": a file of the plugin's directory`},
		{"logo", "logo: ./logo.svg", `light "./logo.svg"`},
		{"logo", "logo: http://cdn.example.com/logo.svg", "an https URL"},
		{"logo", "logo: https://me:pw@cdn.example.com/logo.svg", "no user or password"},
		{"logo", "logo: {light: a.svg, dim: b.svg}", "field dim not found: it takes light and dark"},
		{"logo", "logo: [a.svg]", "a string, such as"},
		{"logo", "logo: {}", "not empty"},
		{"color", "color: transparent", ""},
		{"color", `color: {light: "#cfe8ff", dark: "#123a5c"}`, ""},
		{"color", `color: {dark: "#123a5c"}`, ""},
		{"color", `color: {light: "#cfe8f"}`, `light "#cfe8f": a color as #rrggbb`},
		{"color", `color: "#cfe8ff"`, "the string transparent, or a mapping"},
		{"color", `color: {light: "#cfe8ff", tint: "#000000"}`, "field tint not found"},
		{"spec", "spec: {port: 8080, hosts: [a, b], on: true, ratio: 0.5, none: null}", ""},
		{"spec", "spec: [port]", "a mapping, such as spec: {port: 8080}"},
		{"spec", "spec: {a: &x 1, b: *x}", "an anchor or alias"},
		{"spec", "spec: {1: one}", `key "1" is no string`},
		{"spec", "spec: {a: 1, a: 2}", `key "a" is there twice`},
		{"spec", "spec: {a: .inf}", "no finite number"},
		{"spec", "spec: {a: !thing x}", "tag !thing"},
		{"spec", "spec: {a: '" + strings.Repeat("x", plugmanifest.MaxSpec) + "'}", "more than 65536"},
		{"schemas", "schemas: {opened: {message: opened.json, answer: opened-answer.json}}", ""},
		{"schemas", "schemas: {Opened: {message: a.json, answer: b.json}}", `"Opened": a message's name`},
		{"schemas", "schemas: {opened: {message: ../a.json, answer: b.json}}", "each a file of the plugin's directory"},
		{"schemas", "schemas: {opened: {message: a.json}}", "each a file of the plugin's directory"},
		{"schemas", "schemas: {opened: {message: a.json, answer: b.json, reply: c.json}}", "field reply not found"},
		{"schemas", "schemas: [opened]", "a mapping of messages by name"},
		{"ack_timeout", "ack_timeout: 45s", ""},
		{"ack_timeout", "ack_timeout: 0s", "a Go duration above zero and up to 15m0s"},
		{"ack_timeout", "ack_timeout: 1h", "up to 15m0s"},
		{"ack_timeout", "ack_timeout: soon", `"soon"`},
		{"permissions", "permissions: [{name: reports:read, description: Read reports, default: viewer}]", ""},
		{"permissions", "permissions: [{name: reports:read, description: Read reports}]", ""},
		{"permissions", "permissions: [{name: reports:read, description: Read reports, default: developer}]", ""},
		{"permissions", "permissions: [{name: Reports, description: Read reports}]", `"Reports": written topic:action`},
		{"permissions", "permissions: [{name: reports:read, description: ' '}]", "needs a description of at most 200 characters"},
		{"permissions", "permissions: [{name: reports:read, description: Read, default: board-token}]", ""},
		{"permissions", "permissions: [{name: reports:read, description: Read, default: Owner}]", `its default "Owner" is a role's name, lower-case words joined by dashes`},
		{"permissions", "permissions: [{name: a:b, description: A}, {name: a:b, description: B}]", `"a:b" is named twice`},
		{"permissions", "permissions: [{name: a:b, description: A, role: admin}]", "field role not found"},
		{"permissions", "permissions: {name: a:b}", "a list of {name, description, default}"},
		{"native_build", "native_build: true", ""},
		{"native_build", "native_build: false", ""},
		{"native_build", "native_build: yes please", "true or false"},
		{"native_build", "native_build: [true]", "true or false"},
	} {
		err := ext[c.key].Check(value(t, c.text, c.key))

		switch {
		case c.says == "" && err != nil:
			t.Errorf("%s: %v", c.text, err)
		case c.says != "" && (err == nil || !strings.Contains(err.Error(), c.says)):
			t.Errorf("%s: %v, want %q", c.text, err, c.says)
		}
	}
}

// roles are a host's: its own, lowest first, and a name it grants to no
// one.
var roles = plugmanifest.Roles{Order: []string{"reader", "developer", "maintainer", "owner"}, As: map[string]string{"display": ""}}

// A default is the host's to read: Read takes the names the host lists or
// maps and refuses the others, whatever another host calls its roles.
func TestADefaultIsOneOfTheHostsRoles(t *testing.T) {
	text := "permissions: [{name: a:read, description: A, default: reader}, {name: a:board, description: B, default: board}]\n"

	_, err := plugmanifest.Read("extension", extra(t, text), roles)
	if !errors.Is(err, plugmanifest.ErrManifest) || !strings.Contains(err.Error(), `line 1: permissions: permission: "a:board": its default "board" is none of the host's roles (reader, developer, maintainer, owner)`) {
		t.Fatalf("%v", err)
	}

	if _, err := plugmanifest.Read("extension", extra(t, text), plugmanifest.Roles{}); err == nil {
		t.Fatal("a host that lists no roles took a default")
	}

	if _, err := plugmanifest.Read("extension", extra(t, text), plugmanifest.Roles{Order: roles.Order, As: map[string]string{"board": "admin"}}); err == nil {
		t.Fatal("a name mapped to a role the host doesn't grant was taken")
	}

	v, err := plugmanifest.Read("extension", extra(t, text), plugmanifest.Roles{Order: roles.Order, As: map[string]string{"board": ""}})
	if err != nil || len(v.Permissions) != 2 {
		t.Fatalf("%+v %v", v, err)
	}

	if _, err := plugmanifest.Read("extension", extra(t, "permissions: [{name: a:read, description: A}]\n"), plugmanifest.Roles{}); err != nil {
		t.Fatalf("no default: %v", err)
	}
}

// A role holds a permission when its default is that role or below it; a
// default mapped to none is held by no one, one mapped to a role as that
// role.
func TestARoleAtOrAboveTheDefaultHoldsIt(t *testing.T) {
	p := plugmanifest.Permission{Name: "a:read", Description: "A", Default: "developer"}

	for role, holds := range map[string]bool{"reader": false, "developer": true, "owner": true, "admin": false, "": false} {
		if got := roles.Holds(role, p); got != holds {
			t.Errorf("%q holds %v", role, got)
		}
	}

	if roles.Holds("owner", plugmanifest.Permission{Name: "a:read"}) {
		t.Error("a permission with no default is held by default")
	}

	board := plugmanifest.Permission{Name: "a:board", Default: "display"}
	for _, role := range roles.Order {
		if roles.Holds(role, board) {
			t.Errorf("%s holds a default mapped to none", role)
		}
	}

	mapped := plugmanifest.Roles{Order: roles.Order, As: map[string]string{"display": "maintainer"}}
	if mapped.Holds("developer", board) || !mapped.Holds("maintainer", board) || !mapped.Holds("owner", board) {
		t.Error("a default mapped to maintainer isn't held as maintainer's")
	}
}

// Read gives prx's keys as its types, and refuses schemas and
// ack_timeout outside a meta plugin.
func TestReadGivesTheKeysAsItsTypes(t *testing.T) {
	text := "logo: {dark: dark.svg}\ncolor: transparent\nspec: {port: 8080}\nnative_build: true\n" +
		"permissions: [{name: reports:read, description: Read reports, default: reader}]\n"

	v, err := plugmanifest.Read("step", extra(t, text), roles)
	if err != nil {
		t.Fatal(err)
	}

	if v.Logo.ForLight() != "dark.svg" || v.Logo.ForDark() != "dark.svg" || !v.Color.Transparent || string(v.Spec) != `{"port":8080}` ||
		len(v.Permissions) != 1 || v.Permissions[0].Default != "reader" || !v.NativeBuild {
		t.Fatalf("%+v", v)
	}

	meta := "schemas: {opened: {message: a.json, answer: b.json}}\nack_timeout: 45s\n"

	m, err := plugmanifest.Read(plugmanifest.KindMeta, extra(t, meta), roles)
	if err != nil || m.AckTimeout != "45s" || m.Schemas["opened"] != (plugmanifest.Schema{Message: "a.json", Answer: "b.json"}) {
		t.Fatalf("meta: %+v %v", m, err)
	}

	if _, err := plugmanifest.Read("step", extra(t, meta), roles); err == nil || !strings.Contains(err.Error(), "schemas and ack_timeout belong to a plugin of kind meta") {
		t.Fatalf("a step's schemas: %v", err)
	}

	if _, err := plugmanifest.Read("step", extra(t, "name: x\ncolor: {light: [x]}\n"), roles); !errors.Is(err, plugmanifest.ErrManifest) || !strings.Contains(err.Error(), "line 2: color:") {
		t.Fatalf("a refused value: %v", err)
	}
}

// A color must hold each theme's ink; one that doesn't is ErrColor, a value
// that is wrong rather than one this prx can't read.
func TestAColorHoldsItsInks(t *testing.T) {
	for text, says := range map[string]string{
		`color: {light: "#cfe8ff", dark: "#123a5c"}`: "",
		`color: transparent`:                         "",
		`color: {dark: "#123a5c"}`:                   `line 1: color: the light theme's #123a5c shows`,
		`color: {light: "#333333", dark: "#123a5c"}`: "line 1: color: the light theme's #333333 shows its nodes' text and icon at",
		`color: {light: "#cfe8ff", dark: "#88aacc"}`: "the dark theme's #88aacc",
	} {
		_, err := plugmanifest.Read("step", extra(t, text), roles)

		switch {
		case says == "" && err != nil:
			t.Errorf("%s: %v", text, err)
		case says != "" && (!errors.Is(err, plugmanifest.ErrColor) || !strings.Contains(err.Error(), says)):
			t.Errorf("%s: %v, want %q", text, err, says)
		}
	}

	if v, err := plugmanifest.Read("step", nil, plugmanifest.Roles{}); err != nil || v.Spec != nil || !v.Logo.IsZero() || !v.Color.IsZero() {
		t.Fatalf("none: %+v %v", v, err)
	}
}

// A repository manifest's entry sets logo and color alone.
func TestAnEntrySetsLogoAndColorAlone(t *testing.T) {
	if err := plugmanifest.EntryRefusal(extra(t, "logo: a.svg\ncolor: transparent\n")); err != nil {
		t.Fatal(err)
	}

	err := plugmanifest.EntryRefusal(extra(t, "logo: a.svg\nspec: {port: 1}\n"))
	if err == nil || !strings.Contains(err.Error(), "line 2: spec: a plugin's own manifest sets it, not its entry") {
		t.Fatalf("%v", err)
	}
}
