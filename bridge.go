package prx

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// A host's named bridges are calls of its own that a plugin's own UI makes
// through @sideways-works/prx/bridge (bridge(name).call(op, args)). The
// host declares the names it offers in the bridge's handshake, and checks
// on every call that the plugin was granted what the call needs and that
// the viewer may make it, so a bridge never reaches past what the plugin
// declared and was granted. A call of a bridge the host doesn't offer is
// [BridgeUnoffered], in the browser and on the host.

// BridgeCode is why a host's bridge didn't answer a call of a plugin's own
// UI, as the bridge's error carries it.
type BridgeCode string

// The codes of a named bridge's call.
const (
	// BridgeRefused is a call the host refused: the plugin wasn't granted
	// what it needs, the viewer may not make it, or what it sent doesn't
	// check.
	BridgeRefused BridgeCode = "refused"
	// BridgeUnoffered is a call of a bridge the host doesn't offer the UI.
	BridgeUnoffered BridgeCode = "unoffered"
	// BridgeFailed is anything else: the host failed the call.
	BridgeFailed BridgeCode = "failed"
)

// MaxBridges is the most bridges a host offers one UI.
const MaxBridges = 32

// ErrBridge is a bridge's name or call that doesn't check.
var ErrBridge = errors.New("prx: bridge")

var (
	bridgeNameRE = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	bridgeCallRE = regexp.MustCompile(`^[a-z][a-z0-9]*([._-][a-z0-9]+)*$`)
)

// maxBridgeWord bounds a bridge's name and a call's, in characters.
const maxBridgeWord = 64

// CheckBridgeName says why name can't be a bridge's, or nil: lower-case
// words joined by dashes, at most 64 characters.
func CheckBridgeName(name string) error {
	if len(name) > maxBridgeWord || !bridgeNameRE.MatchString(name) {
		return fmt.Errorf("%w: name %q: lower-case words joined by dashes, at most %d characters", ErrBridge, name, maxBridgeWord)
	}

	return nil
}

// CheckBridgeCall says why op can't be a call of a bridge, or nil:
// lower-case words joined by dots, dashes or underscores, at most 64
// characters.
func CheckBridgeCall(op string) error {
	if len(op) > maxBridgeWord || !bridgeCallRE.MatchString(op) {
		return fmt.Errorf("%w: call %q: lower-case words joined by dots, dashes or underscores, at most %d characters", ErrBridge, op, maxBridgeWord)
	}

	return nil
}

// ReservedBridgePrefix starts the names prx keeps for bridges no host
// offers, such as the conformance kit's.
const ReservedBridgePrefix = "prx-"

// CheckBridges says why names can't be the bridges a host offers one UI,
// or nil: at most [MaxBridges], each a bridge's name, named once and
// outside [ReservedBridgePrefix].
func CheckBridges(names []string) error {
	if len(names) > MaxBridges {
		return fmt.Errorf("%w: a host offers one UI at most %d bridges", ErrBridge, MaxBridges)
	}

	seen := make(map[string]bool, len(names))

	for _, n := range names {
		if err := CheckBridgeName(n); err != nil {
			return err
		}

		if strings.HasPrefix(n, ReservedBridgePrefix) {
			return fmt.Errorf("%w: name %q: prx keeps the prefix %s", ErrBridge, n, ReservedBridgePrefix)
		}

		if seen[n] {
			return fmt.Errorf("%w: name %q: offered twice", ErrBridge, n)
		}

		seen[n] = true
	}

	return nil
}
