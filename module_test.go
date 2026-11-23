package prx_test

import (
	"os"
	"strings"
	"testing"
)

// Plugins build prx from a copy, with no network: it needs nothing but
// the standard library.
func TestTheModuleNeedsNothingElse(t *testing.T) {
	data, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}

	mod := string(data)
	if !strings.HasPrefix(mod, "module github.com/sideways-works/piperun/prx\n") {
		t.Fatalf("go.mod names another module:\n%s", mod)
	}

	for _, word := range []string{"require", "replace", "tool"} {
		if strings.Contains(mod, word) {
			t.Fatalf("go.mod says %s:\n%s", word, mod)
		}
	}
}
