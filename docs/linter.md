# The linter

`prx/lint` holds the rules that keep your code where it can run. The
plugin's build and a host's plugin build run them and refuse a build
they find anything in; run them earlier, in your editor and your tests.

The rules:

- a server function takes a context first and answers `prx.Future[T]`, its
  arguments and `T` carried by JSON, on no receiver that holds state;
- `prx.UseDependency`, a host's client and the plugin's secrets are used
  in server code alone;
- code that may run in the browser uses nothing of a server-only package
  (`database/sql`, `net`, `net/http`, `os/exec`, `crypto/tls`, the host's
  client and the like), named with the chain of imports that brings it.

A host's client package says it is server code with a line of its own,
`//prx:server-only`, in one of its files. The linter then treats the whole
package as server-only, as it treats `net/http`.

Pedantic, every function of a package that imports `prx` says where it
runs: `// prx:use-server` or `// prx:use-client`, first in its
body. A use-client function that uses server code, or calls a server
function and drops its future, fails. Keep constructors and what only they
call in a `server/` package ([writing pages](writing-pages.md) has the
layout).

As a golangci-lint module plugin, build golangci-lint with it once, from a
`.custom-gcl.yml` beside your `go.mod`:

```yaml
version: v2.14.0
plugins:
  - module: github.com/sideways-works/prx/lint
    import: github.com/sideways-works/prx/lint
    # the version your go.mod pins prx at
    version: v0.1.0
```

`golangci-lint custom` writes `./custom-gcl`; run it instead of
`golangci-lint`, with the linter on in `.golangci.yml`:

```yaml
version: "2"
linters:
  enable: [prx]
  settings:
    custom:
      prx:
        type: module
        description: keeps an extension's UI code where it can run
        settings:
          pedantic: true
```

As go vet's tool:

```sh
go install github.com/sideways-works/prx/lint/cmd/prx-lint
go vet -vettool="$(command -v prx-lint)" ./...
go vet -vettool="$(command -v prx-lint)" -prx.pedantic ./...
```

In your tests, `lint.Check(ctx, dir, pedantic, env, patterns...)` answers
what the rules find, each `file:line: words`:

```go
func TestTheRules(t *testing.T) {
	found, err := lint.Check(t.Context(), ".", true, os.Environ(), ".")
	if err != nil {
		t.Fatal(err)
	}

	if len(found) > 0 {
		t.Fatal(strings.Join(found, "\n"))
	}
}
```
