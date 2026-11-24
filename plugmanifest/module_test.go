package plugmanifest_test

import (
	"os"
	"strings"
	"testing"
)

// Plugin repositories import the module for their release checks: it needs
// YAML and nothing else, not even plugkit.
func TestTheModuleNeedsYAMLAlone(t *testing.T) {
	data, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}

	var requires []string

	for line := range strings.Lines(string(data)) {
		if f := strings.Fields(line); len(f) == 3 && f[0] == "require" {
			requires = append(requires, f[1])
		}
	}

	if mod := string(data); !strings.HasPrefix(mod, "module github.com/sideways-works/piperun/prx/plugmanifest\n") ||
		strings.Contains(mod, "replace") || len(requires) != 1 || requires[0] != "go.yaml.in/yaml/v3" {
		t.Fatalf("go.mod:\n%s", mod)
	}

	sum, err := os.ReadFile("go.sum")
	if err != nil || !strings.Contains(string(sum), "go.yaml.in/yaml/v3 ") {
		t.Fatalf("go.sum: %v\n%s", err, sum)
	}
}
