//go:build !(js && wasm)

package plugin

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/sideways-works/piperun/prx"
)

// Init is a plugin's main. With `describe` it writes the describe answer;
// with `serve <socket>` it serves the gateway's calls over the socket until
// the gateway closes it; with another call of its own, it answers it from
// standard input to standard output. Options or a graph that can't work
// fail here, before anything runs.
func Init(app prx.Component, opts ...Option) {
	p, err := New(app, opts...)
	if err != nil {
		fail(err)
	}

	os.Exit(p.Main(os.Args[1:], os.Stdin, os.Stdout))
}

// Main runs one command line of the plugin and answers its exit code.
func (p *Plugin) Main(args []string, in io.Reader, out io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(os.Stderr, "usage: describe | serve <socket> | <call>")

		return 2
	}

	defer func() {
		if err := p.Close(); err != nil {
			_, _ = fmt.Fprintln(os.Stderr, err)
		}
	}()

	if args[0] == "serve" && len(args) == 2 {
		// a stop closes what was built before the process goes
		stop := make(chan os.Signal, 1)
		signal.Notify(stop, syscall.SIGTERM, os.Interrupt)

		done := make(chan error, 1)

		go func() { done <- prx.ServeLive(args[1], p.handle, p.Runtime) }()

		select {
		case err := <-done:
			if err != nil {
				_, _ = fmt.Fprintln(os.Stderr, err)

				return 1
			}
		case <-stop:
		}

		return 0
	}

	if len(args) != 1 {
		return 2
	}

	var body []byte

	if args[0] != "describe" {
		var err error

		if body, err = io.ReadAll(io.LimitReader(in, 16<<20)); err != nil {
			_, _ = fmt.Fprintln(os.Stderr, err)

			return 1
		}
	}

	answer, err := p.handle(args[0], body)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)

		return 1
	}

	if _, err := out.Write(append(answer, '\n')); err != nil {
		return 1
	}

	return 0
}

func fail(err error) {
	_, _ = fmt.Fprintln(os.Stderr, err)

	os.Exit(1)
}
