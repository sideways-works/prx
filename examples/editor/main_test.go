package main

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/sideways-works/prx"
	"github.com/sideways-works/prx/plugin"
)

// describe names the bundle, with the languages src/locales ships, and the
// element with its access and its mount at the file view's editor.
func TestDescribeNamesTheEditor(t *testing.T) {
	p, err := plugin.New(app, options()...)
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
		t.Fatal(err)
	}

	if err := d.UI.CheckElements("prx-editor"); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir("src/locales")
	if err != nil {
		t.Fatal(err)
	}

	shipped := make([]string, 0, len(entries))

	for _, e := range entries {
		if lang, ok := strings.CutSuffix(e.Name(), ".json"); ok {
			shipped = append(shipped, lang)
		}
	}

	if b := d.UI.Bundle; b == nil || b.Entry != Entry || !slices.Equal(b.Languages, slices.Sorted(slices.Values(shipped))) {
		t.Errorf("the bundle is %+v, its locales %v", b, shipped)
	}

	i := slices.IndexFunc(d.UI.Mounts, func(m prx.MountInfo) bool { return m.Element == Tag })
	if i < 0 || d.UI.Mounts[i].Point != Point || !slices.Equal(d.UI.Mounts[i].Props, []string{"fontSize", "path", "readOnly", "repo"}) {
		t.Errorf("the mounts are %+v", d.UI.Mounts)
	}

	if e := d.UI.Elements; len(e) != 1 || e[0].Access != Read {
		t.Errorf("the elements are %+v", e)
	}
}
