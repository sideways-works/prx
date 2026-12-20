package hosttest

import (
	"encoding/json"
	"strconv"
	"testing"

	"github.com/sideways-works/prx"
)

// counterHost opens a counter page whose bumps it counts, and answers
// again from the count it holds, or from scratch.
type counterHost struct {
	Host

	scratch bool
}

func (h counterHost) Open(testing.TB, string, Viewer, map[string]string) (Page, bool) {
	return &counterPage{scratch: h.scratch}, true
}

type counterPage struct {
	scratch bool
	n       int
}

func (*counterPage) Tree() prx.Node {
	return prx.Stack(
		prx.Text(prx.Plain("")).Keyed("root/"+KeyCount),
		prx.Button(prx.Plain("Add"), prx.OnClick(func() {})).Keyed("root/"+KeyAdd),
		prx.Button(prx.Plain("Bump"), prx.OnClick(func() {})).Keyed("root/"+KeyBump),
	)
}

func (p *counterPage) Cell(string) json.RawMessage { return json.RawMessage(strconv.Itoa(p.n)) }

func (p *counterPage) Event(testing.TB, prx.Input) Outcome {
	p.n++

	return Outcome{}
}

func (*counterPage) Props(testing.TB, map[string]string) {}

func (p *counterPage) Again(testing.TB) {
	if p.scratch {
		p.n = 0
	}
}

// A host that renders again from the cells it holds passes; one that
// renders the page from scratch fails the kit.
func TestTheAgainCheckFailsAHostThatRendersFromScratch(t *testing.T) {
	again(counterHost{})(t)

	if !fails(again(counterHost{scratch: true})) {
		t.Error("the kit passes a host that renders again from scratch")
	}
}
