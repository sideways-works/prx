package prx_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/sideways-works/prx"
)

func TestCheckBridgeName(t *testing.T) {
	for _, ok := range []string{"notes", "search-index", "a1", strings.Repeat("a", 64)} {
		if err := prx.CheckBridgeName(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}

	for _, bad := range []string{"", "Notes", "1notes", "notes-", "notes--index", "notes.read", "notes index", strings.Repeat("a", 65)} {
		if err := prx.CheckBridgeName(bad); !errors.Is(err, prx.ErrBridge) {
			t.Errorf("%q is a bridge's name: %v", bad, err)
		}
	}
}

func TestCheckBridgeCall(t *testing.T) {
	for _, ok := range []string{"read", "history.page", "put_many", "re-index", strings.Repeat("a", 64)} {
		if err := prx.CheckBridgeCall(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}

	for _, bad := range []string{"", "Read", "../read", "read.", "read..page", "read page", strings.Repeat("a", 65)} {
		if err := prx.CheckBridgeCall(bad); !errors.Is(err, prx.ErrBridge) {
			t.Errorf("%q is a bridge's call: %v", bad, err)
		}
	}
}

func TestCheckBridges(t *testing.T) {
	if err := prx.CheckBridges(nil); err != nil {
		t.Errorf("no bridges: %v", err)
	}

	if err := prx.CheckBridges([]string{"notes", "search"}); err != nil {
		t.Errorf("two bridges: %v", err)
	}

	many := make([]string, prx.MaxBridges+1)
	for i := range many {
		many[i] = fmt.Sprintf("b%d", i)
	}

	for what, names := range map[string][]string{
		"twice":    {"notes", "notes"},
		"a name":   {"Notes"},
		"prx's":    {"prx-notes"},
		"too many": many,
	} {
		if err := prx.CheckBridges(names); !errors.Is(err, prx.ErrBridge) {
			t.Errorf("%s: %v", what, err)
		}
	}
}
