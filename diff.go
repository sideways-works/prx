package prx

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
)

// Op is one change a patch makes, applied in order:
//   - cell sets a cell's value (V), or drops the cell when V is absent;
//   - replace puts Node in place of the element at Key;
//   - children reorders the element at Key's children to Order, the keys
//     it held before and Add's new elements.
type Op struct {
	Op    string          `json:"op"`
	ID    string          `json:"id,omitempty"`
	V     json.RawMessage `json:"v,omitempty"`
	Key   string          `json:"key,omitempty"`
	Node  *Node           `json:"node,omitempty"`
	Order []string        `json:"order,omitempty"`
	Add   []Node          `json:"add,omitempty"`
}

// The ops.
const (
	OpCell     = "cell"
	OpReplace  = "replace"
	OpChildren = "children"
)

// Diff is what turns the page from one render into the next: the cells
// whose values changed, by name, then the elements whose own props
// changed, replaced whole, and the children moved, added or removed, by
// key. An element that moves keeps its place in the page's tree.
func Diff(oldTree, newTree *Node, oldCells, newCells map[string]json.RawMessage) []Op {
	var ops []Op

	for _, name := range slices.Sorted(maps.Keys(newCells)) {
		if old, ok := oldCells[name]; !ok || !sameJSON(old, newCells[name]) {
			ops = append(ops, Op{Op: OpCell, ID: name, V: newCells[name]})
		}
	}

	for _, name := range slices.Sorted(maps.Keys(oldCells)) {
		if _, ok := newCells[name]; !ok {
			ops = append(ops, Op{Op: OpCell, ID: name})
		}
	}

	return diffNode(oldTree, newTree, ops)
}

func diffNode(a, b *Node, ops []Op) []Op {
	if a.Key != b.Key || a.Type != b.Type || !sameProps(a.Props, b.Props) {
		n := *b

		return append(ops, Op{Op: OpReplace, Key: a.Key, Node: &n})
	}

	before := make(map[string]*Node, len(a.Children))
	for i := range a.Children {
		before[a.Children[i].Key] = &a.Children[i]
	}

	order := make([]string, 0, len(b.Children))
	moved := len(a.Children) != len(b.Children)

	var added []Node

	for i := range b.Children {
		k := b.Children[i].Key
		order = append(order, k)

		if _, ok := before[k]; !ok {
			added = append(added, b.Children[i])
		}

		if !moved && a.Children[i].Key != k {
			moved = true
		}
	}

	if moved {
		ops = append(ops, Op{Op: OpChildren, Key: a.Key, Order: order, Add: added})
	}

	for i := range b.Children {
		if old, ok := before[b.Children[i].Key]; ok {
			ops = diffNode(old, &b.Children[i], ops)
		}
	}

	return ops
}

func sameProps(a, b Props) bool {
	x, errA := json.Marshal(a)
	y, errB := json.Marshal(b)

	return errA == nil && errB == nil && bytes.Equal(x, y)
}

func sameJSON(a, b json.RawMessage) bool {
	var x, y bytes.Buffer
	if json.Compact(&x, a) != nil || json.Compact(&y, b) != nil {
		return false
	}

	return bytes.Equal(x.Bytes(), y.Bytes())
}

// Limits on a tree the host takes from a plugin.
const (
	MaxNodes = 5000
	MaxDepth = 32
)

var (
	errTree    = errors.New("the tree isn't one the host draws")
	errUnknown = errors.New("an element the host doesn't have")
)

// Validate says why a tree isn't one the host draws: an element outside
// the vocabulary, keys missing or used twice, a link that isn't a path in
// the host or an https address, a value that isn't a key, cell or scalar,
// or a tree too large or too deep.
func Validate(n *Node) error {
	seen := map[string]bool{}
	count := 0

	return validate(n, 0, seen, &count)
}

func validate(n *Node, depth int, seen map[string]bool, count *int) error {
	*count++

	switch {
	case *count > MaxNodes:
		return fmt.Errorf("%w: more than %d elements", errTree, MaxNodes)
	case depth > MaxDepth:
		return fmt.Errorf("%w: deeper than %d", errTree, MaxDepth)
	case !slices.Contains(Types, n.Type):
		return fmt.Errorf("%w: %w %q", errTree, errUnknown, n.Type)
	case n.Key == "" || len(n.Key) > 1024 || seen[n.Key]:
		return fmt.Errorf("%w: element %q: every element has a key of its own", errTree, n.Key)
	case n.Props.Href != "" && !safeHref(n.Props.Href):
		return fmt.Errorf("%w: link %q: a path in the host or an https address", errTree, n.Props.Href)
	case n.Type == TypeLogo && !pluginName.MatchString(n.Props.Name):
		return fmt.Errorf("%w: logo %q: a plugin's name", errTree, n.Props.Name)
	case n.Props.Icon != "" && !slices.Contains(Icons, n.Props.Icon):
		return fmt.Errorf("%w: icon %q: one of %s", errTree, n.Props.Icon, strings.Join(Icons, ", "))
	case n.Props.Size < 0 || n.Props.Size > 8:
		return fmt.Errorf("%w: element %q: a size from 0 to 8 rem", errTree, n.Key)
	case n.Props.Space != "" && !slices.Contains(Spaces, n.Props.Space):
		return fmt.Errorf("%w: element %q: space %q: one of %s", errTree, n.Key, n.Props.Space, strings.Join(Spaces, ", "))
	case slices.ContainsFunc(n.Props.Look, func(l string) bool { return !slices.Contains(Looks, l) }):
		return fmt.Errorf("%w: element %q: looks are %s", errTree, n.Key, strings.Join(Looks, ", "))
	case (n.Type == TypeElement || n.Type == TypeEmbed) && CheckTag("", n.Props.Name) != nil:
		return fmt.Errorf("%w: element %q: %w", errTree, n.Key, CheckTag("", n.Props.Name))
	case n.Type == TypeElement && len(n.Children) > 0:
		return fmt.Errorf("%w: element %q: the plugin's own element holds no children of prx's", errTree, n.Key)
	case n.Type != TypeElement && len(n.Props.Fields) > 0:
		return fmt.Errorf("%w: element %q: fields are the plugin's own element's alone", errTree, n.Key)
	}

	seen[n.Key] = true

	if err := checkParts(n.Props.Start, n.Props.Parts); err != nil {
		return fmt.Errorf("%w: element %q: %w", errTree, n.Key, err)
	}

	if err := checkValues(n.Props); err != nil {
		return fmt.Errorf("%w: element %q: %w", errTree, n.Key, err)
	}

	for i := range n.Children {
		if err := validate(&n.Children[i], depth+1, seen, count); err != nil {
			return err
		}
	}

	return nil
}

// pluginName is a plugin's name, as a logo names it.
var pluginName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)

// safeHref is a path in the host (not another host's, //…) or an https
// address.
func safeHref(h string) bool {
	if strings.ContainsAny(h, "\\\x00\r\n\t ") {
		return false
	}

	return strings.HasPrefix(h, "/") && !strings.HasPrefix(h, "//") || strings.HasPrefix(h, "https://")
}

// MaxParts bounds a bar's parts.
const MaxParts = 8

var (
	errParts = errors.New("a bar's parts are at most 8, each of a kind of lower-case letters and a finite length of 0 or more, from a finite start")
	partKind = regexp.MustCompile(`^[a-z]{1,16}$`)
)

func checkParts(start float64, parts []Part) error {
	if len(parts) > MaxParts || math.IsNaN(start) || math.IsInf(start, 0) {
		return errParts
	}

	for _, p := range parts {
		if !partKind.MatchString(p.Kind) || math.IsNaN(p.Value) || math.IsInf(p.Value, 0) || p.Value < 0 {
			return errParts
		}
	}

	return nil
}

func checkValues(p Props) error {
	vs := make([]*Value, 0, 7+len(p.Columns)+2*len(p.Options)+len(p.Series)+len(p.Heads))
	vs = append(vs, p.Text, p.Hint, p.Value, p.Pages, p.Placeholder, p.Count, p.Short)

	for i := range p.Heads {
		vs = append(vs, &p.Heads[i].Label)
	}

	for i := range p.Columns {
		vs = append(vs, &p.Columns[i])
	}

	for i := range p.Options {
		vs = append(vs, &p.Options[i].Label, p.Options[i].Hint)
	}

	for i := range p.Series {
		vs = append(vs, &p.Series[i].Label)
	}

	for name, v := range p.Fields {
		if !propName.MatchString(name) {
			return fmt.Errorf("%w: field %q", errValue, name)
		}

		vs = append(vs, &v)
	}

	for _, v := range vs {
		if v != nil && !scalar(*v, 0) {
			return errValue
		}
	}

	return nil
}

func scalar(v Value, depth int) bool {
	if depth > 2 {
		return false
	}

	for _, a := range v.Args {
		if !scalar(a, depth+1) {
			return false
		}
	}

	switch v.Plain.(type) {
	case nil, string, bool, float64, int, int64:
		return true
	default:
		return false
	}
}

// Apply applies a patch's ops to a tree and its cells, as a page does:
// the tree and cells answered are new, the ones given stay as they were.
func Apply(tree Node, cells map[string]json.RawMessage, ops []Op) (Node, map[string]json.RawMessage) {
	cs := maps.Clone(cells)
	if cs == nil {
		cs = map[string]json.RawMessage{}
	}

	for _, o := range ops {
		switch o.Op {
		case OpCell:
			if len(o.V) == 0 {
				delete(cs, o.ID)
			} else {
				cs[o.ID] = o.V
			}
		case OpReplace:
			if o.Node != nil {
				tree = at(tree, o.Key, func(Node) Node { return *o.Node })
			}
		case OpChildren:
			tree = at(tree, o.Key, func(n Node) Node {
				had := map[string]Node{}
				for _, c := range n.Children {
					had[c.Key] = c
				}

				for _, c := range o.Add {
					had[c.Key] = c
				}

				kids := make([]Node, 0, len(o.Order))

				for _, k := range o.Order {
					if c, ok := had[k]; ok {
						kids = append(kids, c)
					}
				}

				n.Children = kids

				return n
			})
		}
	}

	return tree, cs
}

// at is the tree with the element at key changed by f.
func at(n Node, key string, f func(Node) Node) Node {
	if n.Key == key {
		return f(n)
	}

	for i, c := range n.Children {
		if key == c.Key || strings.HasPrefix(key, c.Key+"/") {
			kids := slices.Clone(n.Children)
			kids[i] = at(c, key, f)
			n.Children = kids

			return n
		}
	}

	return n
}
