package hosttest

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/sideways-works/prx"
)

// Bridges is a host that offers named bridges to a plugin's own UI
// (hosting's "Named bridges"). Its bridges are its own, so the host names
// the calls the kit makes of them. The plugin is the reference plugin, or,
// when the host's bridges need what the reference plugin doesn't describe,
// a plugin of the host's own for tests with the reference plugin's own UI
// and its two accesses, granted alike.
type Bridges interface {
	// Offered names the bridges the host declares in the bridge's
	// handshake with the plugin's own UI, mounted as Frame says.
	Offered(tb testing.TB) []string
	// Probe is a call of one of the offered bridges, of the host's
	// choosing, that [Writer] may make.
	Probe(tb testing.TB) BridgeCall
	// Forbidden is a call of an offered bridge that [Writer] may make and
	// [Reader] may not, as the host grants the plugin's accesses, and
	// whether the host has one: ok false when every viewer may make every
	// call of its bridges.
	Forbidden(tb testing.TB) (c BridgeCall, ok bool)
	// Ungranted is a call of an offered bridge that needs what the
	// plugin wasn't granted, which no viewer may make, and
	// whether the host has one: ok false when every call of its bridges
	// needs no more than any plugin offered them holds.
	Ungranted(tb testing.TB) (c BridgeCall, ok bool)
	// Bridge makes c for as, as the plugin's own UI makes it:
	// through the host's own path from its bridge handler, with the
	// viewer's identity the host adds, and the bridge's name checked
	// against those it offers. It answers the call's answer, or the code
	// of the refusal.
	Bridge(tb testing.TB, as Viewer, c BridgeCall) Bridged
}

// BridgeCall is a call of a host's named bridge: the bridge's name, the
// call's and what it sends.
type BridgeCall struct {
	Bridge string
	Op     string
	Args   json.RawMessage
}

// Bridged is how the host answered a call of a bridge: its answer, or the
// code of the refusal.
type Bridged struct {
	Answer json.RawMessage
	Code   prx.BridgeCode
}

// UnofferedBridge is a bridge's name no host offers: the kit calls it to
// see the host refuse a bridge it doesn't offer.
const UnofferedBridge = "prx-conformance-unoffered"

// bridges checks a host's named bridges, when it offers them.
func bridges(h Host) func(*testing.T) {
	return func(t *testing.T) {
		b, ok := h.(Bridges)
		if !ok {
			skip(t, "a host's named bridges are offered in the handshake and checked on every call", "Bridges")
		}

		t.Run("an offered bridge's call is answered", func(t *testing.T) { bridgeOffered(b)(t) })
		t.Run("an unoffered bridge's call is unoffered", func(t *testing.T) { bridgeUnoffered(b)(t) })
		t.Run("a call the viewer may not make is refused, viewer after viewer", func(t *testing.T) { bridgeCaller(b)(t) })
		t.Run("a call beyond what the plugin was granted is refused", func(t *testing.T) { bridgeUngranted(b)(t) })
	}
}

// probe is the host's probe, checked to be a call of an offered bridge.
func probe(tb testing.TB, b Bridges) BridgeCall {
	tb.Helper()

	c := b.Probe(tb)
	offered(tb, b, c, "the probe")

	return c
}

// offered checks the bridges the host offers, and that c, what names it,
// is a call of one of them.
func offered(tb testing.TB, b Bridges, c BridgeCall, what string) {
	tb.Helper()

	names := b.Offered(tb)
	if err := prx.CheckBridges(names); err != nil {
		tb.Fatalf("the bridges the host offers, %v: %v", names, err)
	}

	if !slices.Contains(names, c.Bridge) {
		tb.Fatalf("%s calls the bridge %q, which the host doesn't offer (%v)", what, c.Bridge, names)
	}

	if err := prx.CheckBridgeCall(c.Op); err != nil {
		tb.Fatalf("%s: %v", what, err)
	}
}

func bridgeOffered(b Bridges) func(testing.TB) {
	return func(tb testing.TB) {
		tb.Helper()

		c := probe(tb, b)
		if got := b.Bridge(tb, Writer, c); got.Code != "" {
			tb.Errorf("the probe %s.%s for %s is refused as %s, want answered", c.Bridge, c.Op, Writer, got.Code)
		}
	}
}

func bridgeUnoffered(b Bridges) func(testing.TB) {
	return func(tb testing.TB) {
		tb.Helper()

		c := probe(tb, b)
		if slices.Contains(b.Offered(tb), UnofferedBridge) {
			tb.Fatalf("the host offers %s, which the kit keeps for a bridge no host offers", UnofferedBridge)
		}

		c.Bridge = UnofferedBridge
		if got := b.Bridge(tb, Writer, c); got.Code != prx.BridgeUnoffered {
			tb.Errorf("a call of %s, which the host doesn't offer: %+v, want refused as %s", UnofferedBridge, got, prx.BridgeUnoffered)
		}
	}
}

// bridgeCaller makes the forbidden call for each viewer in turn, twice,
// so a host that decided once for the bridge or the call, or for the
// first viewer, fails.
func bridgeCaller(b Bridges) func(testing.TB) {
	return func(tb testing.TB) {
		tb.Helper()

		c, ok := b.Forbidden(tb)
		if !ok {
			tb.Skip("unchecked: a call the viewer may not make is refused (the host names none: Bridges.Forbidden)")
		}

		offered(tb, b, c, "the forbidden call")

		for turn := 1; turn <= 2; turn++ {
			if got := b.Bridge(tb, Writer, c); got.Code != "" {
				tb.Errorf("%s.%s for %s, turn %d: refused as %s, want answered", c.Bridge, c.Op, Writer, turn, got.Code)
			}

			if got := b.Bridge(tb, Reader, c); got.Code != prx.BridgeRefused {
				tb.Errorf("%s.%s for %s, who may not make it, turn %d: %+v, want refused as %s", c.Bridge, c.Op, Reader, turn, got, prx.BridgeRefused)
			}
		}
	}
}

func bridgeUngranted(b Bridges) func(testing.TB) {
	return func(tb testing.TB) {
		tb.Helper()

		c, ok := b.Ungranted(tb)
		if !ok {
			tb.Skip("unchecked: a call beyond what the plugin was granted is refused (the host names none: Bridges.Ungranted)")
		}

		offered(tb, b, c, "the ungranted call")

		for _, as := range []Viewer{Writer, Reader} {
			if got := b.Bridge(tb, as, c); got.Code != prx.BridgeRefused {
				tb.Errorf("%s.%s, which the plugin wasn't granted, for %s: %+v, want refused as %s", c.Bridge, c.Op, as, got, prx.BridgeRefused)
			}
		}
	}
}
