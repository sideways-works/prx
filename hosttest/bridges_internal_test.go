package hosttest

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sideways-works/prx"
)

// bridgeHost offers one bridge, notes, whose read call any viewer makes,
// whose write call needs Write, and whose purge call needs an access the
// reference plugin wasn't granted. It checks each call as hosting says,
// but for the one check lax names, which it skips.
type bridgeHost struct {
	Host

	lax string
	// decided is the first viewer's answer, kept by a host that decides
	// once ("once")
	decided *Bridged
}

// notesNeeds is the access each of notes' calls needs.
var notesNeeds = map[string]string{"read": Read, "write": Write, "purge": "conformance:purge"} //nolint:gochecknoglobals // a table to read

func (*bridgeHost) Offered(testing.TB) []string { return []string{"notes"} }

func (*bridgeHost) Probe(testing.TB) BridgeCall {
	return BridgeCall{Bridge: "notes", Op: "write", Args: json.RawMessage(`{"id":"a"}`)}
}

func (h *bridgeHost) Ungranted(testing.TB) (BridgeCall, bool) {
	return BridgeCall{Bridge: "notes", Op: "purge"}, h.lax != "unnamed"
}

func (h *bridgeHost) Bridge(_ testing.TB, as Viewer, c BridgeCall) Bridged {
	if c.Bridge != "notes" && h.lax != "unoffered" {
		return Bridged{Code: prx.BridgeUnoffered}
	}

	if h.lax == "once" && h.decided != nil {
		return *h.decided
	}

	need, ok := notesNeeds[c.Op]
	if !ok {
		return Bridged{Code: prx.BridgeRefused}
	}

	// the plugin holds Read and Write, granted as the kit's viewers hold
	// them; a lax host lets the viewer's grants stand for the plugin's
	granted := need == Read || need == Write || h.lax == "widen"
	viewer := need == Read || (need == Write && as == Writer) || (h.lax == "caller" && granted) || (h.lax == "widen" && as == Writer)

	answer := Bridged{Answer: json.RawMessage(`{}`)}
	if !granted || !viewer {
		answer = Bridged{Code: prx.BridgeRefused}
	}

	if h.lax == "once" {
		h.decided = &answer
	}

	return answer
}

// A host that offers bridges and checks each call as hosting says passes
// the checks.
func TestTheBridgeChecksPassAConformingHost(t *testing.T) {
	bridges(&bridgeHost{})(t)
}

// A host that skips one of its checks of a bridge's call fails the kit.
func TestTheBridgeChecksFailALaxHost(t *testing.T) {
	for lax, c := range map[string]struct {
		check func(Bridges) func(testing.TB)
		says  string
	}{
		"unoffered": {check: bridgeUnoffered, says: string(prx.BridgeUnoffered)},
		"caller":    {check: bridgeCaller, says: "who may not make it"},
		"once":      {check: bridgeCaller, says: "turn"},
		"widen":     {check: bridgeUngranted, says: "wasn't granted"},
	} {
		failed, said := failure(c.check(&bridgeHost{lax: lax}))
		if !failed || !strings.Contains(said, c.says) {
			t.Errorf("the kit passes a host that skips the %s check, or fails it for another reason: %s", lax, said)
		}

		if failed, said := failure(c.check(&bridgeHost{})); failed {
			t.Errorf("the %s check fails a host that conforms: %s", lax, said)
		}
	}
}

// A host that offers no bridges has the checks skipped, and one that names
// no ungranted call has that check skipped.
func TestTheBridgeChecksSkipAHostWithoutBridges(t *testing.T) {
	t.Run("skipped", func(t *testing.T) {
		bridges(counterHost{})(t)
		t.Error("the checks ran for a host that offers no bridges")
	})

	t.Run("ungranted skipped", func(t *testing.T) {
		bridgeUngranted(&bridgeHost{lax: "unnamed"})(t)
		t.Error("the ungranted check ran for a host that names no ungranted call")
	})
}
