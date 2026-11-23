package piperun

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/sideways-works/piperun/prx"
)

// CallWrite is the host call that makes one of piperun's write operations,
// named by its operation id in the call's key.
const CallWrite = "write"

// CallPipelinePause reads whether a pipeline is paused.
const CallPipelinePause = "pipelines.pause"

// The operations' path parameters and body fields the writes fill in.
const (
	pRepo     = "repo"
	pPipeline = "pipeline"
	pBuild    = "build"
	pNode     = "node"
	pName     = "name"
	pWhy      = "why"
	pReason   = "reason"
)

// WriteCall is one write: the operation's path parameters and query, its
// body, and why the extension makes it.
type WriteCall struct {
	Params map[string]string `json:"params,omitempty"`
	Query  map[string]string `json:"query,omitempty"`
	Body   json.RawMessage   `json:"body,omitempty"`
	Why    string            `json:"why"`
}

// Write makes one of piperun's write operations by its id in the API
// contract (pausePipeline, retryBuild), its answer read into out. The
// extension needs the operation's scope approved at install. From a page
// the write acts as the person viewing and is never more than they may do;
// from a UseServer source, with nobody viewing, it acts as the extension in
// the space it serves. Every write is recorded with who, the scope and why.
func (*Client) Write(ctx context.Context, operation string, w WriteCall, out any) error {
	raw, err := json.Marshal(w)
	if err != nil {
		return fmt.Errorf("piperun: %w", err)
	}

	return write(ctx, prx.HostCall{Call: CallWrite, Key: operation, Body: raw}, out)
}

func writeOp(ctx context.Context, operation string, params map[string]string, body any, why string, out any) error {
	raw, err := json.Marshal(body)
	if body == nil {
		raw, err = nil, nil
	}

	if err != nil {
		return fmt.Errorf("piperun: %w", err)
	}

	return shared.Write(ctx, operation, WriteCall{Params: params, Body: raw, Why: why}, out)
}

// Pause is whether a pipeline is paused, by whom, through which extension,
// when and why.
type Pause struct {
	Repo     string    `json:"repo"`
	Pipeline string    `json:"pipeline"`
	Paused   bool      `json:"paused"`
	By       string    `json:"by,omitempty"`
	Via      string    `json:"via,omitempty"`
	At       time.Time `json:"at,omitzero"`
	Why      string    `json:"why,omitempty"`
}

// Pipelines pauses and unpauses pipelines: pipelines:write.
type Pipelines struct{}

// Paused is whether a pipeline is paused.
func (Pipelines) Paused(ctx context.Context, repo, pipeline string) (Pause, error) {
	var p Pause

	return p, ask(ctx, prx.HostCall{Call: CallPipelinePause, Repo: repo, Key: pipeline}, &p)
}

// Pause pauses a pipeline: its triggers fire nothing and nobody starts it.
func (Pipelines) Pause(ctx context.Context, repo, pipeline, why string) (Pause, error) {
	var p Pause

	return p, writeOp(ctx, "pausePipeline", map[string]string{pRepo: repo, pPipeline: pipeline}, map[string]string{pWhy: why}, why, &p)
}

// Unpause unpauses a pipeline.
func (Pipelines) Unpause(ctx context.Context, repo, pipeline, why string) error {
	raw, err := json.Marshal(WriteCall{Params: map[string]string{pRepo: repo, pPipeline: pipeline}, Query: map[string]string{pWhy: why}, Why: why})
	if err != nil {
		return fmt.Errorf("piperun: %w", err)
	}

	return write(ctx, prx.HostCall{Call: CallWrite, Key: "unpausePipeline", Body: raw}, nil)
}

// build names a build's path parameters.
func build(repo, pipeline, b string) map[string]string {
	return map[string]string{pRepo: repo, pPipeline: pipeline, pBuild: b}
}

// Retry runs a build's jobs again, those named or the failed ones, its
// answer read into out: runs:write.
func (Runs) Retry(ctx context.Context, repo, pipeline, b string, jobs []string, why string, out any) error {
	return writeOp(ctx, "retryBuild", build(repo, pipeline, b), map[string]any{"jobs": jobs}, why, out)
}

// Stop stops a build: runs:write.
func (Runs) Stop(ctx context.Context, repo, pipeline, b, why string) error {
	return writeOp(ctx, "stopBuild", build(repo, pipeline, b), map[string]string{pReason: why}, why, nil)
}

// Cancel cancels a waiting task's next attempt: runs:write.
func (Runs) Cancel(ctx context.Context, repo, pipeline, b, node, why string) error {
	p := build(repo, pipeline, b)
	p[pNode] = node

	return writeOp(ctx, "cancelTask", p, map[string]string{pReason: why}, why, nil)
}

// Answer answers a job's ask, as the API's answer request: runs:write.
func (Runs) Answer(ctx context.Context, repo, pipeline, b, node string, answer any, why string) error {
	p := build(repo, pipeline, b)
	p[pNode] = node

	return writeOp(ctx, "answerAsk", p, answer, why, nil)
}

// Workers drains and undrains workers: workers:write. Draining is an
// install admin's, so only a page of a person who may do it drains.
type Workers struct{}

// Drain makes a worker claim nothing new until undrained.
func (Workers) Drain(ctx context.Context, name, why string) error {
	return writeOp(ctx, "drainWorker", map[string]string{pName: name}, map[string]string{pReason: why}, why, nil)
}

// Undrain makes a worker take work again.
func (Workers) Undrain(ctx context.Context, name, why string) error {
	return writeOp(ctx, "undrainWorker", map[string]string{pName: name}, nil, why, nil)
}

// Secrets seals and removes secrets: secrets:write. A value is the API's
// secret value: {"value": ..., "for": ...}.
type Secrets struct{}

// SetRepo seals a repository's secret.
func (Secrets) SetRepo(ctx context.Context, repo, name string, value any, why string) error {
	return writeOp(ctx, "setSecret", map[string]string{pRepo: repo, pName: name}, value, why, nil)
}

// DeleteRepo removes a repository's secret.
func (Secrets) DeleteRepo(ctx context.Context, repo, name, why string) error {
	return writeOp(ctx, "deleteSecret", map[string]string{pRepo: repo, pName: name}, nil, why, nil)
}

// SetPipeline seals a pipeline's secret.
func (Secrets) SetPipeline(ctx context.Context, repo, pipeline, name string, value any, why string) error {
	return writeOp(ctx, "setPipelineSecret", map[string]string{pRepo: repo, pPipeline: pipeline, pName: name}, value, why, nil)
}

// DeletePipeline removes a pipeline's secret.
func (Secrets) DeletePipeline(ctx context.Context, repo, pipeline, name, why string) error {
	return writeOp(ctx, "deletePipelineSecret", map[string]string{pRepo: repo, pPipeline: pipeline, pName: name}, nil, why, nil)
}

// SetTenant seals the tenant's own secret.
func (Secrets) SetTenant(ctx context.Context, name string, value any, why string) error {
	return writeOp(ctx, "setTenantSecret", map[string]string{pName: name}, value, why, nil)
}

// DeleteTenant removes the tenant's own secret.
func (Secrets) DeleteTenant(ctx context.Context, name, why string) error {
	return writeOp(ctx, "deleteTenantSecret", map[string]string{pName: name}, nil, why, nil)
}

// SetTeam seals a team's secret.
func (Secrets) SetTeam(ctx context.Context, team, name string, value any, why string) error {
	return writeOp(ctx, "setTeamSecret", map[string]string{"team": team, pName: name}, value, why, nil)
}

// DeleteTeam removes a team's secret.
func (Secrets) DeleteTeam(ctx context.Context, team, name, why string) error {
	return writeOp(ctx, "deleteTeamSecret", map[string]string{"team": team, pName: name}, nil, why, nil)
}

// Switch switches one of the tenant's services, as the API's service
// switch: services:write.
func (Services) Switch(ctx context.Context, name string, req any, why string) error {
	return writeOp(ctx, "switchService", map[string]string{pName: name}, req, why, nil)
}

// Settings sets one of the tenant's services' settings, as the API's
// settings request: services:write.
func (Services) Settings(ctx context.Context, name string, req any, why string) error {
	return writeOp(ctx, "setServiceSettings", map[string]string{pName: name}, req, why, nil)
}

// Retry sends a message between plugins again: messages:write.
func (Messages) Retry(ctx context.Context, meta, id, group, why string) error {
	return writeOp(ctx, "retryMessage", map[string]string{"meta": meta, "id": id, "group": group}, map[string]string{pWhy: why}, why, nil)
}

// Discard gives up a message between plugins: messages:write.
func (Messages) Discard(ctx context.Context, meta, id, group, why string) error {
	return writeOp(ctx, "discardMessage", map[string]string{"meta": meta, "id": id, "group": group}, map[string]string{pWhy: why}, why, nil)
}

// SaveMatcher saves a test matcher, as the API's matcher: tests:write.
func (Tests) SaveMatcher(ctx context.Context, id string, matcher any, why string) error {
	return writeOp(ctx, "saveTestMatcher", map[string]string{"id": id}, matcher, why, nil)
}

// DeleteMatcher removes a test matcher: tests:write.
func (Tests) DeleteMatcher(ctx context.Context, id, why string) error {
	return writeOp(ctx, "deleteTestMatcher", map[string]string{"id": id}, nil, why, nil)
}
