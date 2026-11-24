package plugmanifest

import (
	"encoding/json"
	"fmt"
	"math"

	"go.yaml.in/yaml/v3"
)

// MaxSpec bounds a spec's bytes as JSON.
const MaxSpec = 64 << 10

// maxSpecDepth bounds how deeply a spec's mappings and lists nest.
const maxSpecDepth = 100

// SpecJSON is a spec, the mapping a plugin's kind gives meaning to, as
// JSON. What JSON can't say is refused: an anchor, an alias or a tag of its
// own, a key that is no string, a key twice, a number that is no finite
// one; so is a spec over MaxSpec.
func SpecJSON(n *yaml.Node) (json.RawMessage, error) {
	if n.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("line %d: a mapping, such as spec: {port: 8080}", n.Line) //nolint:err113 // says what it takes
	}

	v, err := specValue(n, 0)
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("as JSON: %w", err)
	}

	if len(data) > MaxSpec {
		return nil, fmt.Errorf("%d bytes as JSON, more than %d", len(data), MaxSpec) //nolint:err113 // says the bound
	}

	return data, nil
}

func specValue(n *yaml.Node, depth int) (any, error) {
	switch {
	case depth > maxSpecDepth:
		return nil, fmt.Errorf("line %d: nested more than %d deep", n.Line, maxSpecDepth) //nolint:err113 // says the bound
	case n.Kind == yaml.AliasNode || n.Anchor != "":
		return nil, fmt.Errorf("line %d: an anchor or alias, which JSON has no form of; write the value out", n.Line) //nolint:err113 // says why
	}

	switch n.Kind {
	case yaml.MappingNode:
		return specMapping(n, depth)
	case yaml.SequenceNode:
		out := make([]any, 0, len(n.Content))

		for _, c := range n.Content {
			v, err := specValue(c, depth+1)
			if err != nil {
				return nil, err
			}

			out = append(out, v)
		}

		return out, nil
	case yaml.ScalarNode:
		return specScalar(n)
	default:
		return nil, fmt.Errorf("line %d: no mapping, list or scalar", n.Line) //nolint:err113 // says why
	}
}

func specMapping(n *yaml.Node, depth int) (map[string]any, error) {
	out := make(map[string]any, len(n.Content)/2)

	for i := 0; i+1 < len(n.Content); i += 2 {
		k := n.Content[i]

		if k.Kind != yaml.ScalarNode || k.ShortTag() != "!!str" || k.Anchor != "" {
			return nil, fmt.Errorf("line %d: key %q is no string; JSON keys are strings, so quote it", k.Line, k.Value) //nolint:err113 // says why
		}

		if _, ok := out[k.Value]; ok {
			return nil, fmt.Errorf("line %d: key %q is there twice", k.Line, k.Value) //nolint:err113 // says why
		}

		v, err := specValue(n.Content[i+1], depth+1)
		if err != nil {
			return nil, err
		}

		out[k.Value] = v
	}

	return out, nil
}

func specScalar(n *yaml.Node) (any, error) {
	switch n.ShortTag() {
	case "!!str", "!!timestamp":
		return n.Value, nil
	case "!!null":
		return nil, nil //nolint:nilnil // JSON's null
	case "!!bool":
		var b bool
		if err := n.Decode(&b); err != nil {
			return nil, fmt.Errorf("line %d: %w", n.Line, err)
		}

		return b, nil
	case "!!int":
		var i int64
		if err := n.Decode(&i); err != nil {
			return nil, fmt.Errorf("line %d: %s is no 64-bit integer", n.Line, n.Value) //nolint:err113 // says why
		}

		return i, nil
	case "!!float":
		var f float64
		if err := n.Decode(&f); err != nil {
			return nil, fmt.Errorf("line %d: %w", n.Line, err)
		}

		if math.IsInf(f, 0) || math.IsNaN(f) {
			return nil, fmt.Errorf("line %d: %s is no finite number, which JSON has no form of", n.Line, n.Value) //nolint:err113 // says why
		}

		return f, nil
	}

	return nil, fmt.Errorf("line %d: tag %s, which JSON has no form of", n.Line, n.Tag) //nolint:err113 // says why
}
