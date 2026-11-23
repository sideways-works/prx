package lint

import (
	"fmt"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

// The linter as golangci-lint's module plugin: `pedantic: true` in its
// settings adds the pedantic rules.
func init() { register.Plugin("prx", newPlugin) } //nolint:gochecknoinits // golangci-lint finds its plugins so

// Settings are the plugin's settings in .golangci.yml.
type Settings struct {
	Pedantic bool `json:"pedantic"`
}

type plugin struct{ s Settings }

func newPlugin(conf any) (register.LinterPlugin, error) { //nolint:ireturn // golangci-lint's own interface
	s, err := register.DecodeSettings[Settings](conf)
	if err != nil {
		return nil, fmt.Errorf("prx: its settings: %w", err)
	}

	return &plugin{s: s}, nil
}

func (p *plugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	if p.s.Pedantic {
		return []*analysis.Analyzer{Pedantic}, nil
	}

	return []*analysis.Analyzer{Analyzer}, nil
}

func (*plugin) GetLoadMode() string { return register.LoadModeTypesInfo }
