package prx

import "testing"

// An element's event reaches its handler with its name and value.
func TestAnElementsEventReachesItsHandler(t *testing.T) {
	var got ElementEvent

	n := Element("acme-editor", Plain("Editor"), nil).OnElement(OnElement(func(e ElementEvent) { got = e }))
	if n.Props.On == "" {
		t.Fatalf("no action: %+v", n.Props)
	}

	if err := n.on.run(Input{Action: n.Props.On, Value: `{"dirty":true}`, Values: map[string]string{ElementEventName: "change"}}); err != nil {
		t.Fatal(err)
	}

	if got.Name != "change" || string(got.Value) != `{"dirty":true}` {
		t.Errorf("the handler got %+v", got)
	}
}
