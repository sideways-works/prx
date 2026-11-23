package prx

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var (
	errSameKey = errors.New("two elements among siblings have one key")
	errBadKey  = errors.New("a key is letters, digits, - and _")
)

// finish keys every element in the tree, each by its parents' keys, and
// answers which component takes the events under each mounted key.
func finish(n *Node) (map[string]string, error) {
	owners := map[string]string{}

	if n.Key == "" {
		n.Key = rootKey
	}

	if !keyRE(n.Key) {
		return nil, fmt.Errorf("%w: %q", errBadKey, n.Key)
	}

	return owners, keyChildren(n, owners)
}

func keyChildren(n *Node, owners map[string]string) error {
	if n.owner != "" {
		owners[n.Key] = n.owner
	}

	seen := map[string]bool{}

	// keying changes children in place: a tree shown twice is copied first
	n.Children = append([]Node(nil), n.Children...)

	for i := range n.Children {
		c := &n.Children[i]

		local := c.Key
		if local == "" {
			local = strconv.Itoa(i)
		} else if !keyRE(local) {
			return fmt.Errorf("%w: %q", errBadKey, local)
		}

		if seen[local] {
			return fmt.Errorf("%w: %q under %q", errSameKey, local, n.Key)
		}

		seen[local] = true
		c.Key = n.Key + "/" + local

		if err := keyChildren(c, owners); err != nil {
			return err
		}
	}

	return nil
}

// keyRE says whether a key a component gave is one: letters, digits, -
// and _, at most 64.
func keyRE(k string) bool {
	if k == "" || len(k) > 64 {
		return false
	}

	return !strings.ContainsFunc(k, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' && r != '_'
	})
}

// Find is the element at key in a tree.
func Find(n *Node, key string) (*Node, bool) {
	if n.Key == key {
		return n, true
	}

	for i := range n.Children {
		c := &n.Children[i]
		if under(key, c.Key) {
			return Find(c, key)
		}
	}

	return nil, false
}

// Sends says whether an element sends action when used: its own action,
// a form's submit, a table's page or a tab's choice, or a data table's
// select-all box.
func (n Node) Sends(action string) bool {
	return action != "" && (n.Props.On == action || n.Props.Select == action)
}

// Busy dims content, after a moment, while its new answer is on its way:
// a deferred search's old results, say.
func (n Node) Busy(on bool) Node {
	n.Props.Busy = on

	return n
}

// skeletons make placeholders the size of what comes.
type skeletons struct{}

// Skeleton makes placeholders the size of what comes: rows of a table or
// list, lines of words, or a block.
var Skeleton skeletons

// Rows are n rows of a table or a list.
func (skeletons) Rows(n int) Node { return el(TypeSkeleton, Props{Shape: "rows", Cols: n}) }

// Lines are n lines of words.
func (skeletons) Lines(n int) Node { return el(TypeSkeleton, Props{Shape: "lines", Cols: n}) }

// Block is a block n rem high.
func (skeletons) Block(n int) Node { return el(TypeSkeleton, Props{Shape: "block", Cols: n}) }
