// Command prx-lint runs piperun's UI rules as go vet's tool:
//
//	go install github.com/sideways-works/piperun/prx/lint/cmd/prx-lint
//	go vet -vettool=$(which prx-lint) ./...
//	go vet -vettool=$(which prx-lint) -prx.pedantic ./...
//
// The first runs the default rules, the second the pedantic ones too.
package main

import (
	"golang.org/x/tools/go/analysis/unitchecker"

	"github.com/sideways-works/piperun/prx/lint"
)

func main() { unitchecker.Main(lint.Analyzer) }
