package prx

import (
	"encoding/json"
	"strings"
)

// A change keeps what shows until what it changes is ready. While its
// reads are on their way, the parts of the page that depend on what is
// pending show stale, dimmed and busy, and the rest stays as it is; then
// one patch swaps them in. A part depends on what is pending when the
// render made meanwhile, from the new cells and without the reads, draws
// it otherwise: the content a cell or a read feeds, wherever it sits and
// whichever component made it. Controls never dim.

// controls stay as they are and answer at once, whatever is pending.
var controls = map[Type]bool{
	TypeTabs: true, TypeFilters: true, TypeForm: true, TypeField: true, TypeSelect: true, TypeCheckbox: true,
	TypeCheck: true, TypeSegments: true, TypeButton: true, TypeRadios: true, TypeLink: true, TypeCopy: true,
	TypeCommand: true, TypeCrumbs: true, TypeDialog: true, TypeShell: true, TypeSideNav: true, TypeNavGroup: true,
	TypeNavItem: true, TypePills: true, TypeChips: true, TypeDownload: true,
}

// regions are the blocks a stale mark dims as a whole: a change inside
// one that can't carry the mark itself dims the nearest around it.
var regions = map[Type]bool{
	TypeStack: true, TypeSection: true, TypeGrid: true, TypeData: true, TypeTable: true, TypeList: true,
	TypeSplit: true, TypePanel: true, TypeMarkdown: true, TypeFacts: true, TypeChart: true, TypeEmpty: true,
	TypeLoading: true, TypeSkeleton: true, TypeTitle: true, TypeHeading: true, TypePara: true, TypeCallout: true,
	TypeHeader: true, TypeSpark: true, TypeBars: true, TypeImage: true, TypeTiles: true, TypeCard: true,
	TypeTab: true, TypeEmbed: true, TypeMeter: true, TypeElement: true,
}

// markStale is shown with the parts next will change marked stale, each
// tree with its cells.
func markStale(shown Node, next *Node, was, now map[string]json.RawMessage) Node {
	marked, _, _ := (stale{was, now}).in(shown, next)

	return marked
}

type stale struct{ was, now map[string]json.RawMessage }

// staleIn marks what in a changes in b, b nil for a part that goes. It
// answers a as marked, whether a change in it is left for a region around
// it to carry, and whether it marked anything.
func (st stale) in(a Node, b *Node) (Node, bool, bool) {
	region := regions[a.Type]

	if b == nil || a.Type != b.Type || b.Props.Busy {
		switch {
		case region:
			a.Props.Busy = true

			return a, false, true
		case controls[a.Type]:
			return a, false, false
		default:
			return a, true, false
		}
	}

	kids, up, marked := st.children(a, b)
	carry := up || !sameProps(withoutBusy(a.Props), withoutBusy(b.Props)) || reordered(a.Children, b.Children)

	if kids != nil {
		a.Children = kids
	}

	switch {
	case !carry || controls[a.Type]:
		return a, false, marked
	case region:
		a.Props.Busy = true

		return a, false, true
	default:
		return a, true, marked
	}
}

// children marks a's children by b's: the marked ones, nil for none,
// whether a change is left for a to carry, and whether any is marked.
func (st stale) children(a Node, b *Node) ([]Node, bool, bool) {
	next := make(map[string]*Node, len(b.Children))
	for i := range b.Children {
		next[b.Children[i].Key] = &b.Children[i]
	}

	var kids []Node

	carry, marked := false, false

	for i, c := range a.Children {
		var m Node

		var up, mk bool

		switch {
		case a.Type != TypeTabs:
			m, up, mk = st.in(c, next[c.Key])
		case c.Key[strings.LastIndexByte(c.Key, '/')+1:] != shownValue(*a.Props.Value, st.was):
			// a tab that doesn't show stays as it is
			continue
		case shownValue(*a.Props.Value, st.was) != shownValue(*b.Props.Value, st.now):
			// the tab that shows goes
			m, mk = c, true
			m.Props.Busy = true
		default:
			m, up, mk = st.in(c, next[c.Key])
		}

		carry = carry || up

		if mk {
			if kids == nil {
				kids = append([]Node(nil), a.Children...)
			}

			kids[i], marked = m, true
		}
	}

	return kids, carry, marked
}

// reordered says b adds children to a's, or orders those they share
// otherwise.
func reordered(a, b []Node) bool {
	had := make(map[string]int, len(a))
	for i, c := range a {
		had[c.Key] = i
	}

	last := -1

	for _, c := range b {
		i, ok := had[c.Key]
		if !ok || i < last {
			return true
		}

		last = i
	}

	return false
}

func withoutBusy(p Props) Props {
	p.Busy = false

	return p
}
