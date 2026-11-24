package plugmanifest_test

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// Plugin repositories import the module for their release checks: it needs
// plugkit, whose extension type it fills, and YAML, nothing else.
func TestTheModuleNeedsPlugkitAndYAMLAlone(t *testing.T) {
	data, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}

	var requires []string

	for line := range strings.Lines(string(data)) {
		if f := strings.Fields(line); len(f) == 2 && strings.Contains(f[0], ".") {
			requires = append(requires, f[0])
		}
	}

	slices.Sort(requires)

	if mod := string(data); !strings.HasPrefix(mod, "module github.com/sideways-works/piperun/prx/plugmanifest\n") ||
		strings.Contains(mod, "replace") || !slices.Equal(requires, []string{"github.com/sideways-works/plugkit", "go.yaml.in/yaml/v3"}) {
		t.Fatalf("go.mod requires %v:\n%s", requires, mod)
	}

	sum, err := os.ReadFile("go.sum")
	if err != nil || !strings.Contains(string(sum), "github.com/sideways-works/plugkit ") {
		t.Fatalf("go.sum: %v\n%s", err, sum)
	}
}
