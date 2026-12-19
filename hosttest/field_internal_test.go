package hosttest

import (
	"encoding/json"
	"testing"

	"github.com/sideways-works/prx"
)

// treeHost opens every page as one tree.
type treeHost struct {
	Host

	tree prx.Node
}

func (h treeHost) Open(testing.TB, string, Viewer, map[string]string) (Page, bool) {
	return treePage(h), true
}

type treePage treeHost

func (p treePage) Tree() prx.Node                    { return p.tree }
func (treePage) Cell(string) json.RawMessage         { return nil }
func (treePage) Event(testing.TB, prx.Input) Outcome { return Outcome{} }
func (treePage) Props(testing.TB, map[string]string) {}

// A host that passes the Markdown field on passes; one that drops its
// kind, as a host that keeps only the props it knows does, fails the kit.
func TestTheMarkdownFieldCheckFailsAHostThatDropsTheKind(t *testing.T) {
	field := prx.Field("notes", prx.Plain("Notes")).Markdown().Keyed("root/form/" + KeyMarkdownField)

	markdownField(treeHost{tree: prx.Stack(field)})(t)

	plain := field
	plain.Props.Input = ""

	for name, tree := range map[string]prx.Node{
		"drops its kind": prx.Stack(plain),
		"drops it":       prx.Stack(),
		"makes it text":  prx.Stack(prx.Text(prx.Plain("Notes")).Keyed("root/form/" + KeyMarkdownField)),
	} {
		if !fails(markdownField(treeHost{tree: tree})) {
			t.Errorf("the kit passes a host that %s", name)
		}
	}
}
