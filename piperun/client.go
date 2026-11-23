// Package piperun is piperun's data as an extension's server code reads
// and writes it: a typed client that acts as the person viewing the page,
// checked by piperun as their own API calls are. A write of piperun's data
// needs its scope approved at install; from a UseServer source, with
// nobody viewing, it acts as the extension itself.
//
// It is server code: use it in a UseServer body, through
// prx.UseDependency[*piperun.Client](c), or in a server function, through
// From(ctx). The browser's build has none of it.
package piperun

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/sideways-works/piperun/prx"
)

// Client is piperun's data, as the person viewing the page: every call
// takes the context of the server code it runs in, which says who that is.
type Client struct {
	// State is the extension's own records, by key.
	State State
	// Blobs is the extension's records in the blob store.
	Blobs Blobs
	// Builds is how builds went: their outputs, timings and recordings.
	Builds Builds
	// Tests is builds' test results and their history.
	Tests Tests
	// Jobs is what a job's worker did.
	Jobs Jobs
	// Repos is what the repositories hold beside their definitions.
	Repos Repos
	// Access is who is viewing and what they may do.
	Access Access
	// Runs starts, retries, stops and cancels runs and answers asks.
	Runs Runs
	// Deps is how the repositories depend on each other.
	Deps Deps
	// Services is the store services and what they hold, and the tenant's
	// services' switches and settings.
	Services Services
	// Messages sends the extension's messages to the plugins that receive
	// them, and retries and discards messages.
	Messages Messages
	// Pipelines pauses and unpauses pipelines.
	Pipelines Pipelines
	// Workers drains and undrains workers.
	Workers Workers
	// Secrets seals and removes secrets.
	Secrets Secrets
}

var shared = &Client{}

// New is the client; one serves every page of the process.
func New() *Client { return shared }

// From is the client for server code given its context.
func From(context.Context) *Client { return shared }

// Error is piperun's refusal of a call, with why.
type Error = prx.HostError

// ask makes one call that reads as the person viewing and reads its answer
// into out.
func ask(ctx context.Context, c prx.HostCall, out any) error {
	if err := prx.Transport(ctx, false).Ask(c, out); err != nil {
		return fmt.Errorf("piperun: %w", err)
	}

	return nil
}

// write makes one call that writes as the person viewing.
func write(ctx context.Context, c prx.HostCall, out any) error {
	if err := prx.Transport(ctx, true).Ask(c, out); err != nil {
		return fmt.Errorf("piperun: %w", err)
	}

	return nil
}

func body(v any) (json.RawMessage, error) {
	if v == nil {
		return nil, nil
	}

	if raw, ok := v.(json.RawMessage); ok {
		return raw, nil
	}

	raw, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("piperun: %w", err)
	}

	return raw, nil
}

// Record is one of the extension's records: its key, its value and its
// revision, and the repository it is about.
type Record struct {
	Repo  string          `json:"repo,omitempty"`
	Key   string          `json:"key"`
	Value json.RawMessage `json:"value"`
	Rev   int64           `json:"rev,omitempty"`
}

// Decode reads the record's value into out.
func (r Record) Decode(out any) error {
	if err := json.Unmarshal(r.Value, out); err != nil {
		return fmt.Errorf("piperun: record %s: %w", r.Key, err)
	}

	return nil
}

// Listing is a page of records and where the next begins.
type Listing struct {
	Records []Record `json:"records"`
	Next    string   `json:"next,omitempty"`
}

// State is the extension's own records.
type State struct{}

// Get is the record at key; a key with none is a zero record.
func (State) Get(ctx context.Context, key string) (Record, error) {
	var r Record

	return r, ask(ctx, prx.HostCall{Call: "state.get", Key: key}, &r)
}

// List is the records under prefix.
func (State) List(ctx context.Context, prefix string) ([]Record, error) {
	var rs []Record

	return rs, ask(ctx, prx.HostCall{Call: "state.list", Prefix: prefix}, &rs)
}

// Put writes value, as JSON, at key about repo: a repository the person
// viewing sees, or on its own one of the space the process serves; ""
// is the repository that pins the extension, which an installed one has
// none of.
func (State) Put(ctx context.Context, repo, key string, value any) error {
	raw, err := body(value)
	if err != nil {
		return err
	}

	return write(ctx, prx.HostCall{Call: "state.put", Repo: repo, Key: key, Body: raw}, nil)
}

// PutAt writes value at key about repo, as Put, only while the record is
// at rev, 0 for one that isn't there yet.
func (State) PutAt(ctx context.Context, repo, key string, value any, rev int64) error {
	raw, err := body(value)
	if err != nil {
		return err
	}

	return write(ctx, prx.HostCall{Call: "state.put", Repo: repo, Key: key, Body: raw, Rev: &rev}, nil)
}

// Delete removes the record at key about repo, named as Put names it.
func (State) Delete(ctx context.Context, repo, key string) error {
	return write(ctx, prx.HostCall{Call: "state.delete", Repo: repo, Key: key}, nil)
}

// Wide is how far a record reaches beyond one repository: the whole
// install, or the viewer's tenant. Any page of the extension reads it;
// only an admin of that reach writes it, through a server function, and
// piperun records each write. It isn't for secrets.
type Wide string

// The reaches of a wide record.
const (
	// InstallWide is the whole install's record, which an install admin writes.
	InstallWide Wide = "install"
	// TenantWide is the viewer's tenant's record, which its admin writes.
	TenantWide Wide = "tenant"
)

// GetWide is the record at key of the install or the viewer's tenant; a
// key with none is a zero record.
func (State) GetWide(ctx context.Context, w Wide, key string) (Record, error) {
	var r Record

	return r, ask(ctx, prx.HostCall{Call: "state." + string(w) + ".get", Key: key}, &r)
}

// PutWide writes value, as JSON, at key of the install or the viewer's
// tenant.
func (State) PutWide(ctx context.Context, w Wide, key string, value any) error {
	raw, err := body(value)
	if err != nil {
		return err
	}

	return write(ctx, prx.HostCall{Call: "state." + string(w) + ".put", Key: key, Body: raw}, nil)
}

// DeleteWide removes the record at key of the install or the viewer's
// tenant.
func (State) DeleteWide(ctx context.Context, w Wide, key string) error {
	return write(ctx, prx.HostCall{Call: "state." + string(w) + ".delete", Key: key}, nil)
}

// Blobs is the extension's records in the blob store.
type Blobs struct{}

// Get is the record at key.
func (Blobs) Get(ctx context.Context, key string) (Record, error) {
	var r Record

	return r, ask(ctx, prx.HostCall{Call: "blob.get", Key: key}, &r)
}

// List is a page of at most limit records under prefix, from after on.
func (Blobs) List(ctx context.Context, prefix, after string, limit int) (Listing, error) {
	var l Listing

	return l, ask(ctx, prx.HostCall{Call: "blob.list", Prefix: prefix, After: after, Limit: limit}, &l)
}

// Builds is how builds went.
type Builds struct{}

// Item is a build as its page shows it, read into out.
func (Builds) Item(ctx context.Context, build string, out any) error {
	return ask(ctx, prx.HostCall{Call: "builds.item", Key: build}, out)
}

// Artifacts are a build's job outputs and kept files, with download links,
// read into out.
func (Builds) Artifacts(ctx context.Context, build string, out any) error {
	return ask(ctx, prx.HostCall{Call: "builds.artifacts", Key: build}, out)
}

// TimingsOf names the builds to time: a repository's, a pipeline's of it,
// at most Limit of them.
type TimingsOf struct {
	Repo     string
	Pipeline string
	Limit    int
}

// Timings are builds' timings, read into out.
func (Builds) Timings(ctx context.Context, of TimingsOf, out any) error {
	return ask(ctx, prx.HostCall{Call: "builds.timings", Repo: of.Repo, Key: of.Pipeline, Limit: of.Limit}, out)
}

// Metrics are a build's recordings summed up, read into out.
func (Builds) Metrics(ctx context.Context, build string, out any) error {
	return ask(ctx, prx.HostCall{Call: "builds.metrics", Key: build}, out)
}

// Caches are the cache reads of a repository's builds' steps, of one
// pipeline or, with "", of all, read into out.
func (Builds) Caches(ctx context.Context, repo, pipeline string, out any) error {
	return ask(ctx, prx.HostCall{Call: "builds.caches", Repo: repo, Key: pipeline}, out)
}

// Tests is builds' test results.
type Tests struct{}

// Results are a build's test results, read into out.
func (Tests) Results(ctx context.Context, build string, out any) error {
	return ask(ctx, prx.HostCall{Call: "tests.results", Key: build}, out)
}

// History is the space's history of the tests about names, read into out.
func (Tests) History(ctx context.Context, about, out any) error {
	raw, err := body(about)
	if err != nil {
		return err
	}

	return ask(ctx, prx.HostCall{Call: "tests.history", Body: raw}, out)
}

// Jobs is what jobs' workers did.
type Jobs struct{}

// Moment is what a job's worker did around the moment about names, read
// into out.
func (Jobs) Moment(ctx context.Context, about, out any) error {
	raw, err := body(about)
	if err != nil {
		return err
	}

	return ask(ctx, prx.HostCall{Call: "jobs.moment", Body: raw}, out)
}

// Repos is what repositories hold.
type Repos struct{}

// File is a file beside a repository's definition, read into out.
func (Repos) File(ctx context.Context, repo, path string, out any) error {
	return ask(ctx, prx.HostCall{Call: "repos.file", Repo: repo, Key: path}, out)
}

// Caches are a repository's kept caches, with download links, read into
// out.
func (Repos) Caches(ctx context.Context, repo string, out any) error {
	return ask(ctx, prx.HostCall{Call: "repos.caches", Repo: repo}, out)
}

// Access is who is viewing.
type Access struct{}

// Repos are the repositories the person viewing sees.
func (Access) Repos(ctx context.Context) ([]string, error) {
	var rs []string

	return rs, ask(ctx, prx.HostCall{Call: "access.repos"}, &rs)
}

// Tenant is the tenant of the person viewing.
func (Access) Tenant(ctx context.Context) (string, error) {
	var t string

	return t, ask(ctx, prx.HostCall{Call: "access.tenant"}, &t)
}

// May says whether the person viewing holds an access: a role, a core
// permission, the extension's own or a contract's.
func (Access) May(ctx context.Context, access string) (bool, error) {
	var ok bool

	return ok, ask(ctx, prx.HostCall{Call: "access.may", Key: access}, &ok)
}

// Runs starts and controls runs: runs:write.
type Runs struct{}

// Start starts the runs req names, its answer read into out.
func (Runs) Start(ctx context.Context, req, out any) error {
	raw, err := body(req)
	if err != nil {
		return err
	}

	return write(ctx, prx.HostCall{Call: "runs.start", Body: raw}, out)
}

// Deps is how repositories depend on each other.
type Deps struct{}

// Graph is the repositories' dependencies, read into out.
func (Deps) Graph(ctx context.Context, out any) error {
	return ask(ctx, prx.HostCall{Call: "deps.graph"}, out)
}

// Services is the store services.
type Services struct{}

// Stores are the installed store services, read into out.
func (Services) Stores(ctx context.Context, out any) error {
	return ask(ctx, prx.HostCall{Call: "services.stores"}, out)
}

// Fetch asks a store what req names, its answer read into out.
func (Services) Fetch(ctx context.Context, req, out any) error {
	return withBody(ctx, "services.fetch", req, out)
}

// Pulls are what req names was pulled, read into out.
func (Services) Pulls(ctx context.Context, req, out any) error {
	return withBody(ctx, "services.pulls", req, out)
}

// Link is a signed link to what req names, read into out.
func (Services) Link(ctx context.Context, req, out any) error {
	return withBody(ctx, "services.link", req, out)
}

// Purge removes what req names from its store: artifacts:write.
func (Services) Purge(ctx context.Context, req any) error {
	raw, err := body(req)
	if err != nil {
		return err
	}

	return write(ctx, prx.HostCall{Call: "services.purge", Body: raw}, nil)
}

func withBody(ctx context.Context, call string, req, out any) error {
	raw, err := body(req)
	if err != nil {
		return err
	}

	return ask(ctx, prx.HostCall{Call: call, Body: raw}, out)
}

// Messages sends the extension's messages.
type Messages struct{}

// Send sends a message of the contract meta, idempotent by its id:
// messages:write.
func (Messages) Send(ctx context.Context, meta, message, id string, value any) error {
	raw, err := body(value)
	if err != nil {
		return err
	}

	return write(ctx, prx.HostCall{Call: "send", Meta: meta, Message: message, ID: id, Body: raw}, nil)
}
