package plugin_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sideways-works/prx"
	"github.com/sideways-works/prx/plugin"
)

// The types a test's graph provides.
type (
	DB       struct{ log *closeLog }
	Notifier interface{ Notify(n int) string }
	Cache    struct{ log *closeLog }
	Loop     struct{}
	Other    struct{}
)

type closeLog struct {
	mu     sync.Mutex
	closed []string
	built  []string
}

func (l *closeLog) add(to *[]string, s string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	*to = append(*to, s)
}

func (d *DB) Close() error    { d.log.add(&d.log.closed, "db"); return nil }
func (c *Cache) Close() error { c.log.add(&c.log.closed, "cache"); return nil }

type dbNotifier struct{ db *DB }

var errNoDSN = errors.New("no dsn")

func (n dbNotifier) Notify(k int) string { return strings.Repeat("!", k) }

func empty(*prx.Ctx) prx.Node {
	return prx.Pages(prx.Page("p", "viewer", func(*prx.Ctx) prx.Node { return prx.None() }))
}

func TestTheGraphIsCheckedWithoutBuildingAnything(t *testing.T) {
	built := false
	newDB := func(context.Context) (*DB, error) { built = true; return &DB{}, nil }

	for _, c := range []struct {
		name string
		opts []plugin.Option
		want string
	}{
		{"missing", []plugin.Option{
			plugin.Provide[Notifier](func(db *DB) Notifier { return dbNotifier{db} }),
		}, "*plugin_test.DB, which nothing provides"},
		{"duplicate", []plugin.Option{
			plugin.Provide[*DB](newDB), plugin.Provide[*DB](newDB),
		}, "*plugin_test.DB is provided twice"},
		{"cycle", []plugin.Option{
			plugin.Provide[*Loop](func(*Other) *Loop { return nil }),
			plugin.Provide[*Other](func(*Loop) *Other { return nil }),
		}, "a cycle: *plugin_test.Loop needs *plugin_test.Other needs *plugin_test.Loop"},
		{"not a pointer or interface", []plugin.Option{
			plugin.Provide[DB](func() DB { return DB{} }),
		}, "a pointer or an interface"},
		{"a constructor of another type", []plugin.Option{
			plugin.Provide[*DB](func() *Cache { return nil }),
		}, "answers neither"},
	} {
		_, err := plugin.New(empty, c.opts...)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}

	if built {
		t.Fatal("checking the graph built a dependency")
	}
}

// orders reads its notifier in its server run alone.
func orders(c *prx.Ctx) prx.Node {
	said := prx.UseState(c, "")

	prx.UseServer(c, func(ctx context.Context) {
		n := prx.UseDependency[Notifier](ctx)
		said.Set(n.Notify(3))
		<-ctx.Done()
	})

	return prx.Text(said)
}

func ordersApp(*prx.Ctx) prx.Node { return prx.Pages(prx.Page("orders", "viewer", orders)) }

func TestDependenciesAreBuiltLazilyOnceAndClosedInReverse(t *testing.T) {
	log := &closeLog{}

	newDB := func(_ context.Context, s plugin.Secrets) (*DB, error) {
		dsn, err := s.Secret("ORDERS_DSN")
		if err != nil || dsn != "fake://orders" {
			return nil, errNoDSN
		}

		log.add(&log.built, "db")

		return &DB{log: log}, nil
	}

	newCache := func(*DB) *Cache { log.add(&log.built, "cache"); return &Cache{log: log} }
	newNotifier := func(_ context.Context, db *DB, _ *Cache) (Notifier, error) {
		log.add(&log.built, "notifier")

		return dbNotifier{db}, nil
	}

	kit, err := plugin.NewKit(ordersApp, nil, plugin.SecretMap{"ORDERS_DSN": "fake://orders"},
		plugin.Provide[Notifier](newNotifier),
		plugin.Provide[*Cache](newCache),
		plugin.Provide[*DB](newDB),
	)
	if err != nil {
		t.Fatal(err)
	}

	page, err := kit.Open(t.Context(), "orders", prx.Caller{Subject: "ann", Role: "viewer"}, "en", nil)
	if err != nil {
		t.Fatal(err)
	}

	if len(log.built) != 0 {
		t.Fatalf("a render built %v", log.built)
	}

	// two pages share the process's run and its dependencies
	ctx, cancel := context.WithCancel(context.Background())
	seen := make(chan string, 4)
	errs := make(chan error, 2)

	for range 2 {
		go func() {
			errs <- page.Source(ctx, page.Last.Servers[0], func(cells map[string]json.RawMessage) {
				seen <- string(cells["root.0"])
			})
		}()
	}

	for range 2 {
		select {
		case got := <-seen:
			if got != `"!!!"` {
				t.Fatalf("the page got %s", got)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the server run said nothing")
		}
	}

	cancel()

	for range 2 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}

	if strings.Join(log.built, " ") != "db cache notifier" {
		t.Fatalf("built %v", log.built)
	}

	if err := kit.Plugin.Close(); err != nil {
		t.Fatal(err)
	}

	if strings.Join(log.closed, " ") != "cache db" {
		t.Fatalf("closed %v, not in reverse", log.closed)
	}
}

// HostClient is a host's client as a test gives it.
type HostClient struct{}

// A type the host's package gives is one every constructor may ask for
// with no provider: the graph check finds it.
func TestAGivenTypeNeedsNoProvider(t *testing.T) {
	needs := plugin.Provide[*Other](func(*HostClient) *Other { return &Other{} })

	if _, err := plugin.New(empty, needs); !errors.Is(err, plugin.ErrGraph) {
		t.Fatalf("a type nobody gives: %v", err)
	}

	plugin.Given(func() *HostClient { return &HostClient{} })

	p, err := plugin.New(empty, needs)
	if err != nil {
		t.Fatal(err)
	}

	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
}
