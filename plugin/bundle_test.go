package plugin_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/sideways-works/prx"
	"github.com/sideways-works/prx/plugin"
)

// describe names the bundle's entry and lists its languages, sorted.
func TestDescribeListsTheBundlesLanguages(t *testing.T) {
	p, err := plugin.New(empty, plugin.Bundle("web/main.js", "pt-BR", "en", "de"))
	if err != nil {
		t.Fatal(err)
	}

	raw, err := p.Describe()
	if err != nil {
		t.Fatal(err)
	}

	var d struct {
		UI prx.Described `json:"ui"`
	}

	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatalf("%v: %s", err, raw)
	}

	if b := d.UI.Bundle; b == nil || b.Entry != "web/main.js" || len(b.Languages) != 3 || b.Languages[0] != "de" || b.Languages[2] != "pt-BR" {
		t.Errorf("the bundle %+v in %s", b, raw)
	}
}

// An entry outside the release or no script, a language that isn't a
// tag, one named twice, and a bundle set in the ui object are refused.
func TestABundleIsNamedWithBundleAlone(t *testing.T) {
	for _, opt := range []plugin.Option{
		plugin.Bundle("../main.js"),
		plugin.Bundle("web/index.html"),
		plugin.Bundle("web/main.js", "english"),
		plugin.Bundle("web/main.js", "en", "en"),
	} {
		if _, err := plugin.New(empty, opt); !errors.Is(err, prx.ErrBundle) {
			t.Errorf("refused with %v", err)
		}
	}

	base := json.RawMessage(`{"bundle": {"entry": "web/main.js"}}`)

	p, err := plugin.New(empty, plugin.Describe(map[string]any{"name": "x", "ui": base}))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := p.Describe(); !errors.Is(err, prx.ErrBundle) {
		t.Errorf("a ui object's bundle: %v", err)
	}
}
