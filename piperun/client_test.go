package piperun_test

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/sideways-works/piperun/prx"
	"github.com/sideways-works/piperun/prx/piperun"
)

// viewerHost answers host calls as a gateway would for one viewer: the
// repositories they see, and records of their own tenant only.
type viewerHost struct {
	tenant string
	calls  *[]prx.HostCall
}

func (h viewerHost) Ask(c prx.HostCall, out any) error {
	*h.calls = append(*h.calls, c)

	var v any

	switch c.Call {
	case "access.repos":
		v = []string{h.tenant + "-web"}
	case "access.tenant":
		v = h.tenant
	case "repos.caches", "builds.caches", "state.put", "state.delete":
		if !strings.HasPrefix(c.Repo, h.tenant+"-") {
			return &prx.HostError{Call: c.Call, Why: "no repository " + c.Repo + " that you see"}
		}

		if c.Call == "repos.caches" {
			v = []string{"go-mod"}
		}
	case piperun.CallWrite:
		v = nil
	default:
		return &prx.HostError{Call: c.Call, Why: "no such call"}
	}

	if out == nil || v == nil {
		return nil
	}

	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("the answer: %w", err)
	}

	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("the answer: %w", err)
	}

	return nil
}

// repos lists what the viewer sees and another tenant's caches, from a
// server function, and keeps a note from a UseServer function.
func repos(ctx context.Context) prx.Future[string] {
	return prx.ServerCall(ctx, "px.repos", "", nil, func(ctx context.Context) prx.Future[string] {
		seen, err := piperun.From(ctx).Access.Repos(ctx)
		if err != nil {
			return prx.Reject[string](err)
		}

		var caches []string

		err = piperun.From(ctx).Repos.Caches(ctx, "other-web", &caches)

		return prx.Resolve(strings.Join(seen, ",") + " | " + errText(err))
	})
}

func errText(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}

func page(c *prx.Ctx) prx.Node {
	shown := repos(c)

	keep := prx.UseServer(c, func(ctx context.Context) error {
		return prx.UseDependency[*piperun.Client](ctx).State.Put(ctx, "acme-web", "notes/1", map[string]string{"by": c.Caller().Subject})
	})

	return prx.Stack(
		prx.Text(prx.Plain(shown.Value())).Keyed("repos"),
		prx.Button(prx.Plain("keep"), prx.OnClick(keep)).Keyed("keep"),
	)
}

type clientDeps struct{}

func (clientDeps) Get(context.Context, reflect.Type) (any, error) { return piperun.New(), nil }

func call(t *testing.T, rt *prx.Runtime, c prx.Call, host prx.Host) prx.Answer {
	t.Helper()

	in, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}

	out, err := rt.Handle(context.Background(), prx.CallUI, in, host)
	if err != nil {
		t.Fatal(err)
	}

	var a prx.Answer
	if err := json.Unmarshal(out, &a); err != nil {
		t.Fatal(err)
	}

	return a
}

// The client acts as the person viewing: each call goes through the
// page's host, which the gateway checks as them, so another tenant's
// repository is refused; a write goes from server code alone.
func TestTheClientActsAsTheViewer(t *testing.T) {
	rt := &prx.Runtime{App: func(*prx.Ctx) prx.Node { return prx.Pages(prx.Page("p", "viewer", page)) }, Deps: clientDeps{}}

	var calls []prx.HostCall

	host := viewerHost{tenant: "acme", calls: &calls}

	a := call(t, rt, prx.Call{Page: "p", Caller: prx.Caller{Subject: "ada"}}, host)

	shown, _ := prx.Find(&a.Tree, "root/repos")
	if got := shown.Props.Text.Plain; got != "acme-web | piperun: repos.caches: no repository other-web that you see" {
		t.Fatalf("the client read %q", got)
	}

	calls = nil

	e := prx.Input{Key: "root/keep", Action: "@click"}
	call(t, rt, prx.Call{Page: "p", Caller: prx.Caller{Subject: "ada"}, State: a.State, Data: a.Data, Event: &e}, host)

	// the write comes first, and the page reads anew after it
	if len(calls) == 0 || calls[0].Call != "state.put" || string(calls[0].Body) != `{"by":"ada"}` {
		t.Fatalf("the write went %+v", calls)
	}
}

// In the browser the client isn't there: a closure that uses it goes to
// the server.
func TestTheClientIsTheServers(t *testing.T) {
	app := func(*prx.Ctx) prx.Node { return prx.Pages(prx.Page("p", "viewer", page)) }
	rt := &prx.Runtime{App: app, Deps: clientDeps{}}

	var calls []prx.HostCall

	a := call(t, rt, prx.Call{Page: "p"}, viewerHost{tenant: "acme", calls: &calls})

	bp, out := prx.StartPage(app, prx.WorkerIn{Page: "p", Cells: a.State, Data: a.Data, DataErrors: a.DataErrors}, nil)
	if out.Error != "" || len(out.Needs) > 0 {
		t.Fatalf("the browser started with %+v", out)
	}

	e := prx.Input{Key: "root/keep", Action: "@click"}
	if w := bp.Handle(prx.WorkerIn{Op: prx.WorkerEvent, Event: &e}); w.Send == nil {
		t.Fatalf("the browser kept server code: %+v", w)
	}
}

func pausePage(c *prx.Ctx) prx.Node {
	pause := prx.UseServer(c, func(ctx context.Context) error {
		_, err := prx.UseDependency[*piperun.Client](ctx).Pipelines.Pause(ctx, "web", "main", "the release froze")

		return err
	})

	unpause := prx.UseServer(c, func(ctx context.Context) error {
		return prx.UseDependency[*piperun.Client](ctx).Pipelines.Unpause(ctx, "web", "main", "the release shipped")
	})

	return prx.Stack(
		prx.Button(prx.Plain("pause"), prx.OnClick(pause)).Keyed("pause"),
		prx.Button(prx.Plain("unpause"), prx.OnClick(unpause)).Keyed("unpause"),
	)
}

// A write of piperun's data names its operation, its path's parameters,
// its body and why, for the gateway to make as the API would; a render
// writes nothing.
func TestTheClientWritesThroughTheAPIsOperations(t *testing.T) {
	rt := &prx.Runtime{App: func(*prx.Ctx) prx.Node { return prx.Pages(prx.Page("p", "viewer", pausePage)) }, Deps: clientDeps{}}

	var calls []prx.HostCall

	host := viewerHost{tenant: "acme", calls: &calls}
	a := call(t, rt, prx.Call{Page: "p"}, host)

	if len(calls) > 0 {
		t.Fatalf("the render called %+v", calls)
	}

	for _, c := range []struct{ key, op, want string }{
		{"root/pause", "pausePipeline", `{"params":{"pipeline":"main","repo":"web"},"body":{"why":"the release froze"},"why":"the release froze"}`},
		{"root/unpause", "unpausePipeline", `{"params":{"pipeline":"main","repo":"web"},"query":{"why":"the release shipped"},"why":"the release shipped"}`},
	} {
		calls = nil
		e := prx.Input{Key: c.key, Action: "@click"}
		call(t, rt, prx.Call{Page: "p", State: a.State, Data: a.Data, Event: &e}, host)

		if len(calls) == 0 || calls[0].Call != piperun.CallWrite || calls[0].Key != c.op || string(calls[0].Body) != c.want {
			t.Errorf("%s went %+v", c.key, calls)
		}
	}
}

// recordsPage keeps and drops a record about the repository its props
// name, and reads that repository's cache reads.
func recordsPage(c *prx.Ctx) prx.Node {
	repo := c.Prop("repo")

	keep := prx.UseServer(c, func(ctx context.Context) error {
		return piperun.From(ctx).State.Put(ctx, repo, "notes/1", true)
	})
	drop := prx.UseServer(c, func(ctx context.Context) error {
		return piperun.From(ctx).State.Delete(ctx, repo, "notes/1")
	})
	caches := prx.UseServer(c, func(ctx context.Context) error {
		return piperun.From(ctx).Builds.Caches(ctx, repo, "main", nil)
	})

	return prx.Stack(
		prx.Button(prx.Plain("keep"), prx.OnClick(keep)).Keyed("keep"),
		prx.Button(prx.Plain("drop"), prx.OnClick(drop)).Keyed("drop"),
		prx.Button(prx.Plain("caches"), prx.OnClick(caches)).Keyed("caches"),
	)
}

// A record's write and a build's cache reads name their repository, which
// piperun checks as the person viewing: their own tenant's is written and
// read, another's refused.
func TestTheClientNamesTheRepository(t *testing.T) {
	rt := &prx.Runtime{App: func(*prx.Ctx) prx.Node { return prx.Pages(prx.Page("p", "viewer", recordsPage)) }, Deps: clientDeps{}}

	var calls []prx.HostCall

	host := viewerHost{tenant: "acme", calls: &calls}

	for _, repo := range []string{"acme-web", "other-web"} {
		page := prx.Call{Page: "p", Props: map[string]string{"repo": repo}}
		a := call(t, rt, page, host)

		for _, c := range []struct{ key, call string }{{"root/keep", "state.put"}, {"root/drop", "state.delete"}, {"root/caches", "builds.caches"}} {
			calls = nil
			e := prx.Input{Key: c.key, Action: "@click"}
			page.State, page.Data, page.Event = a.State, a.Data, &e
			got := call(t, rt, page, host)

			if len(calls) == 0 || calls[0].Call != c.call || calls[0].Repo != repo {
				t.Fatalf("%s for %s went %+v", c.key, repo, calls)
			}

			if c.call == "builds.caches" && calls[0].Key != "main" {
				t.Errorf("the cache reads name the pipeline %q", calls[0].Key)
			}

			if refused := got.Problem != nil; refused != (repo == "other-web") {
				t.Errorf("%s for %s: problem %+v", c.key, repo, got.Problem)
			}
		}
	}
}

func widePage(c *prx.Ctx) prx.Node {
	reach := piperun.Wide(c.Prop("reach"))

	keep := prx.UseServer(c, func(ctx context.Context) error {
		return piperun.From(ctx).State.PutWide(ctx, reach, "settings", map[string]string{"bucket": "b"})
	})
	drop := prx.UseServer(c, func(ctx context.Context) error {
		return piperun.From(ctx).State.DeleteWide(ctx, reach, "settings")
	})
	read := prx.UseServer(c, func(ctx context.Context) error {
		_, err := piperun.From(ctx).State.GetWide(ctx, reach, "settings")

		return err
	})

	return prx.Stack(
		prx.Button(prx.Plain("keep"), prx.OnClick(keep)).Keyed("keep"),
		prx.Button(prx.Plain("drop"), prx.OnClick(drop)).Keyed("drop"),
		prx.Button(prx.Plain("read"), prx.OnClick(read)).Keyed("read"),
	)
}

// A wide record's calls name its reach in the call, so a gateway that
// knows none refuses them rather than taking them for a repository's.
func TestTheClientNamesAWideRecordsReach(t *testing.T) {
	rt := &prx.Runtime{App: func(*prx.Ctx) prx.Node { return prx.Pages(prx.Page("p", "viewer", widePage)) }, Deps: clientDeps{}}

	var calls []prx.HostCall

	host := viewerHost{tenant: "acme", calls: &calls}

	for _, reach := range []piperun.Wide{piperun.InstallWide, piperun.TenantWide} {
		page := prx.Call{Page: "p", Props: map[string]string{"reach": string(reach)}}
		a := call(t, rt, page, host)

		for key, want := range map[string]string{"root/keep": ".put", "root/drop": ".delete", "root/read": ".get"} {
			calls = nil
			e := prx.Input{Key: key, Action: "@click"}
			page.State, page.Data, page.Event = a.State, a.Data, &e
			call(t, rt, page, host)

			if len(calls) == 0 || calls[0].Call != "state."+string(reach)+want || calls[0].Key != "settings" || calls[0].Repo != "" {
				t.Errorf("%s for %s went %+v", key, reach, calls)
			}
		}
	}
}
