// Command prx-conformance-tools is the conformance kit's tools plugin as
// a program, for a host that offers a plugin's tools to install beside
// the reference plugin, as it installs any plugin. Its describe names the
// kind operation; a host without that kind runs
// hosttest.ToolsMainOfKind with one of its own.
package main

import "github.com/sideways-works/prx/hosttest"

func main() { hosttest.ToolsMain() }
