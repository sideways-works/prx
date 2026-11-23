package prx_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/sideways-works/piperun/prx"
)

// double and odd are server functions as the plugin's build leaves them:
// the body wrapped in prx.ServerCall, registered by name. In the browser's
// build the body is nil.
func double(ctx context.Context, n int) prx.Future[int] {
	return prx.ServerCall(ctx, "fx-double", "fx:double", []any{n}, func(context.Context) prx.Future[int] {
		if n < 0 {
			return prx.Reject[int](errNegative)
		}

		return prx.Resolve(n * 2)
	})
}

var (
	errOdd      = errors.New("odd")
	errNegative = errors.New("a negative number")
)

func odd(ctx context.Context, n int) prx.Future[bool] {
	return prx.ServerCall(ctx, "fx-odd", "", []any{n}, func(context.Context) prx.Future[bool] {
		if n%2 == 1 {
			return prx.Reject[bool](errOdd)
		}

		return prx.Resolve(true)
	})
}

// registered registers them as the build's generated code does.
var registered = register()

func register() bool {
	prx.RegisterServerFunc("fx-double", "fx:double", func(ctx context.Context, args []json.RawMessage) (any, error) {
		var n int
		if err := prx.DecodeArgs(args, &n); err != nil {
			return nil, err
		}

		return double(ctx, n).Await()
	})
	prx.RegisterServerFunc("fx-odd", "", func(ctx context.Context, args []json.RawMessage) (any, error) {
		var n int
		if err := prx.DecodeArgs(args, &n); err != nil {
			return nil, err
		}

		return odd(ctx, n).Await()
	})

	return true
}

// doubler renders a server function's answer for its count.
func doubler(c *prx.Ctx) prx.Node {
	n := prx.UseState(c, 1)
	twice := double(c, n.Get())
	even := odd(c, n.Get())

	shown := prx.Text(prx.Plain(strconv.Itoa(twice.Value()))).Keyed("twice")
	if err := twice.Err(); err != nil {
		shown = prx.Text(prx.Plain("failed: " + err.Error())).Keyed("twice")
	}

	why := ""
	if even.Err() != nil {
		why = even.Err().Error()
	}

	return prx.Stack(
		prx.Button(prx.Plain("next"), prx.OnClick(func() { n.Set(n.Get() + 1) })).Keyed("next"),
		prx.Button(prx.Plain("minus"), prx.OnClick(func() { n.Set(-1) })).Keyed("minus"),
		prx.Suspense(prx.Skeleton.Lines(1), shown, twice),
		prx.Text(prx.Plain(why)).Keyed("odd"),
	)
}

func holds(access ...string) fakeHost { return fakeHost{holds: access} }

// Natively a server function runs at once, its future settled, and a
// render keeps its answer for the browser; in the browser the same call
// is pending until the server's answer comes, and then renders the same.
func TestAServerFunctionSettlesNativelyAndLaterInTheBrowser(t *testing.T) {
	if !registered {
		t.Fatal("the server functions aren't registered")
	}

	rt := &prx.Runtime{App: app(prx.Page("doubler", "viewer", doubler))}
	host := holds("fx:double")

	first := handleWith(t, rt, prx.CallUI, prx.Call{Page: "doubler"}, host)
	if tw, _ := prx.Find(&first.Tree, "root/twice"); tw.Props.Text.Plain != "2" {
		t.Fatalf("natively the future isn't settled: %+v", tw.Props.Text)
	}

	if string(first.Data[`fx-double[1]`]) != "2" || first.DataErrors[`fx-odd[1]`] != errOdd.Error() {
		t.Fatalf("the render kept %s and %v for the browser", first.Data, first.DataErrors)
	}

	bp, out := prx.StartPage(rt.App, prx.WorkerIn{Page: "doubler", Cells: first.State, Data: first.Data, DataErrors: first.DataErrors}, nil)
	if len(out.Needs) > 0 || string(mustJSON(t, out.Tree)) != string(mustJSON(t, first.Tree)) {
		t.Fatalf("the browser needs %v or renders otherwise", out.Needs)
	}

	e := prx.Input{Key: "root/next", Action: "@click"}
	server := handleWith(t, rt, prx.CallUI, prx.Call{Page: "doubler", State: first.State, Event: &e}, host)

	w := bp.Handle(prx.WorkerIn{Op: prx.WorkerEvent, Event: &e})
	if !w.Pending || len(w.Needs) != 2 || w.Needs[0].Read != "fx-double" {
		t.Fatalf("the browser's future isn't pending on the server: %+v", w)
	}

	for _, need := range w.Needs {
		a := handleWith(t, rt, prx.CallRead, prx.Call{Page: "doubler", Read: need.Read, Args: need.Args}, host)
		w = bp.Handle(prx.WorkerIn{Op: prx.WorkerData, ID: need.ID, Value: a.Value, Error: a.Error})
	}

	if w.Pending || string(mustJSON(t, bp.Tree())) != string(mustJSON(t, server.Tree)) {
		t.Fatalf("settled, the browser renders\n%s\nnot the server's\n%s", mustJSON(t, bp.Tree()), mustJSON(t, server.Tree))
	}

	if tw, _ := prx.Find(&server.Tree, "root/twice"); tw.Props.Text.Plain != "4" {
		t.Fatalf("the server renders %+v", tw.Props.Text)
	}
}

// A future that failed shows why, the same on both sides; one whose
// access the caller lacks fails, on the server and through the browser's
// read alike.
func TestAFailedServerFunctionShowsWhyInBothRuntimes(t *testing.T) {
	rt := &prx.Runtime{App: app(prx.Page("doubler", "viewer", doubler))}
	host := holds("fx:double")
	first := handleWith(t, rt, prx.CallUI, prx.Call{Page: "doubler"}, host)

	e := prx.Input{Key: "root/minus", Action: "@click"}
	server := handleWith(t, rt, prx.CallUI, prx.Call{Page: "doubler", State: first.State, Event: &e}, host)

	if tw, _ := prx.Find(&server.Tree, "root/twice"); tw.Props.Text.Plain != "failed: a negative number" {
		t.Fatalf("the server shows %+v", tw.Props.Text)
	}

	bp, _ := prx.StartPage(rt.App, prx.WorkerIn{Page: "doubler", Cells: first.State, Data: first.Data, DataErrors: first.DataErrors}, nil)

	w := bp.Handle(prx.WorkerIn{Op: prx.WorkerEvent, Event: &e})
	for _, need := range w.Needs {
		a := handleWith(t, rt, prx.CallRead, prx.Call{Page: "doubler", Read: need.Read, Args: need.Args}, host)
		bp.Handle(prx.WorkerIn{Op: prx.WorkerData, ID: need.ID, Value: a.Value, Error: a.Error})
	}

	if string(mustJSON(t, bp.Tree())) != string(mustJSON(t, server.Tree)) {
		t.Fatalf("the browser shows a failure otherwise:\n%s\n%s", mustJSON(t, bp.Tree()), mustJSON(t, server.Tree))
	}

	refused := handleWith(t, rt, prx.CallUI, prx.Call{Page: "doubler"}, fakeHost{})
	if tw, _ := prx.Find(&refused.Tree, "root/twice"); !strings.Contains(fmt.Sprint(tw.Props.Text.Plain), "fx:double") {
		t.Fatalf("a caller without fx:double got %+v", tw.Props.Text)
	}
}

// A server function called outside any page runs its body, and a call
// with a body the browser's build left out fails.
func TestAServerFunctionOutsideAPage(t *testing.T) {
	if v, err := double(context.Background(), 3).Await(); v != 6 || err != nil {
		t.Fatalf("outside a page: %d, %v", v, err)
	}

	f := prx.ServerCall[int](context.Background(), "fx-none", "", nil, nil)
	if f.Err() == nil {
		t.Fatal("a stub outside a page settled")
	}
}

// A future pending in the browser counts as pending; a failure with
// ErrPending is one.
func TestAPendingFuture(t *testing.T) {
	f := prx.Reject[int](prx.ErrPending)
	if !f.Pending() || !f.Loading() || f.Ready() || f.Err() != nil {
		t.Fatalf("a pending future: %+v", f)
	}

	if _, err := f.Await(); !errors.Is(err, prx.ErrPending) {
		t.Fatalf("awaiting a pending future: %v", err)
	}

	if v, err := prx.Settle(3, nil).Await(); v != 3 || err != nil {
		t.Fatal("a settled future")
	}
}
