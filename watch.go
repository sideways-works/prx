package prx

import (
	"context"
	"encoding/json"
	"slices"
	"sync"
)

// Source is something of piperun's a page can watch: the gateway holds
// the subscription for the open page, checked as its viewer.
type Source struct {
	Kind  string `json:"kind"`
	Repo  string `json:"repo,omitempty"`
	Build string `json:"build,omitempty"`
	Job   string `json:"job,omitempty"`
}

// The kinds of sources.
const (
	SourceBuilds = "builds"
	SourceLog    = "log"
)

// Builds are the builds of a repository: one changes when it starts,
// moves or ends, and when one of its jobs is claimed, ends a step or ends.
func Builds(repo string) Source { return Source{Kind: SourceBuilds, Repo: repo} }

// JobLog is a job's log of a build, from its first attempt's first line:
// each change is lines of one attempt, {"attempt", "offset", "next",
// "lines"}, keyed by the attempt's number.
func JobLog(build, job string) Source { return Source{Kind: SourceLog, Build: build, Job: job} }

// ID names a source.
func (s Source) ID() string { return s.Kind + ":" + s.Repo + ":" + s.Build + ":" + s.Job }

// Change is one thing a watched source saw: the record's key and its
// value, or that it went.
type Change struct {
	Source Source          `json:"source"`
	Key    string          `json:"key"`
	Value  json.RawMessage `json:"value,omitempty"`
	Gone   bool            `json:"gone,omitempty"`
	Rev    int64           `json:"rev,omitempty"`
}

type runKey struct{}

// effectRun is one run of an effect on the server: the changes delivered
// to it, and what it watches.
type effectRun struct {
	id     string
	events map[string][]Change

	mu      sync.Mutex
	watched []Source
}

func (r *effectRun) watch(src Source) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !slices.Contains(r.watched, src) {
		r.watched = append(r.watched, src)
	}
}

func (r *effectRun) watching() []Source {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]Source{}, r.watched...)
}

// Watch is a source's changes, for an effect to range over. On the server
// the gateway holds the subscription, and each run of the effect gets the
// changes since the last, the channel closing after them; the plugin may
// rest in between. In the browser the server delivers them, and the
// channel closes when the effect ends.
func Watch(ctx context.Context, src Source) <-chan Change {
	run, _ := ctx.Value(runKey{}).(*effectRun) //nolint:errcheck // none outside an effect
	if run == nil {
		ch := make(chan Change)

		go func() {
			<-ctx.Done()
			close(ch)
		}()

		return ch
	}

	run.watch(src)

	evs := run.events[src.ID()]
	ch := make(chan Change, len(evs))

	for _, e := range evs {
		ch <- e
	}

	close(ch)

	return ch
}
