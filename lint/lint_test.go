package lint_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/sideways-works/piperun/prx/lint"
)

// needsGo skips a test that loads packages with the go command where there
// is none.
func needsGo(t *testing.T) {
	t.Helper()

	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("the rules load packages with the go command, and there is none here")
	}
}

// The default rules: server functions, and server code where it may run.
func TestTheDefaultRules(t *testing.T) {
	needsGo(t)
	analysistest.Run(t, analysistest.TestData(), lint.Analyzer, "serverfuncs", "servercode")
}

// An extension split into packages: a server package's exported server
// code is reported where another package's client code uses it, a server
// function is called from anywhere, and a package that isn't a UI one is
// the server's as a whole once it uses that code.
func TestTheRulesFollowAnExtensionAcrossPackages(t *testing.T) {
	needsGo(t)
	analysistest.Run(t, analysistest.TestData(), lint.Analyzer, "multi", "multi/server", "multi/hooks", "multi/components", "multi/wrap", "multi/pages/a")
}

// Pedantic, every function says where it runs.
func TestThePedanticRules(t *testing.T) {
	needsGo(t)
	analysistest.Run(t, analysistest.TestData(), lint.Pedantic, "pedantic")
}

// A function that says nothing passes the default rules.
func TestTheDefaultRulesAskNoDirective(t *testing.T) {
	needsGo(t)
	analysistest.Run(t, analysistest.TestData(), lint.Analyzer, "quiet")
}

func TestServerFunctionNames(t *testing.T) {
	for in, want := range map[[2]string]string{
		{"", "listOrders"}: "list-orders",
		{"", "HTTPGet"}:    "http-get",
		{"store", "Get"}:   "store-get",
		{"", "fetch_all"}:  "fetch-all",
		{"", "v2Read"}:     "v2-read",
	} {
		if got := lint.Name(in[0], in[1]); got != want {
			t.Errorf("%v is %q, not %q", in, got, want)
		}
	}
}

// Check runs the rules over a module as a build does.
func TestCheckRunsOverAModule(t *testing.T) {
	needsGo(t)

	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil { //nolint:gosec // the test's own names
			t.Fatal(err)
		}
	}

	stub, err := os.ReadFile("testdata/src/github.com/sideways-works/piperun/prx/prx.go")
	if err != nil {
		t.Fatal(err)
	}

	write("uistub/go.mod", "module github.com/sideways-works/piperun/prx\n\ngo 1.27\n")
	write("uistub/ui.go", string(stub))
	write("go.mod", "module example.com/ext\n\ngo 1.27\n\nrequire github.com/sideways-works/piperun/prx v0.0.0\n\nreplace github.com/sideways-works/piperun/prx => ./uistub\n")
	write("main.go", `package main

import (
	"context"

	"github.com/sideways-works/piperun/prx"
)

func double(ctx context.Context, n int) prx.Future[int] {
	// piperun:use-server
	return prx.Resolve(2 * n)
}

func bad(n int) prx.Future[int] {
	// piperun:use-server
	return prx.Resolve(n)
}

func main() { _ = double(context.Background(), 1); _ = bad(1) }
`)

	env := append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off")

	got, err := lint.Check(context.Background(), dir, false, env, ".")
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 1 || !strings.HasPrefix(got[0], "main.go:14: server function bad: it takes a context.Context first") {
		t.Fatalf("the check found %q", got)
	}

	pedantic, err := lint.Check(context.Background(), dir, true, env, ".")
	if err != nil {
		t.Fatal(err)
	}

	if !slices.ContainsFunc(pedantic, func(s string) bool { return strings.Contains(s, "say where main runs") }) {
		t.Fatalf("pedantic, the check found %q", pedantic)
	}

	// in a workspace, a module the plugin uses keeps its own rules
	write("go.work", "go 1.27\n\nuse (\n\t.\n\t./uistub\n)\n")
	write("uistub/more/more.go", "package more\n\nimport \"github.com/sideways-works/piperun/prx\"\n\nfunc Words() prx.Node { return prx.Text(\"x\") }\n")
	write("more.go", "package main\n\nimport \"github.com/sideways-works/piperun/prx/more\"\n\nvar _ = more.Words\n")

	worked, err := lint.Check(context.Background(), dir, true, append(os.Environ(), "GOFLAGS=", "GOWORK="+filepath.Join(dir, "go.work")), ".")
	if err != nil {
		t.Fatal(err)
	}

	if slices.ContainsFunc(worked, func(s string) bool { return strings.Contains(s, "Words") }) {
		t.Fatalf("the check reached into another module of the workspace: %q", worked)
	}
}
