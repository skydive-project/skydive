# Topology plugins

The agent can load a Go shared object at startup. Use a trusted plugin directory that only the administrator can write to. A loaded plugin runs inside Skydive.

## Build a minimal plugin

On Linux, save the following as `example.go` **outside** the checkout. It logs one message when its handler starts and leaves the graph unchanged.

```go
package main

import (
	"github.com/skydive-project/skydive/probe"
	"github.com/skydive-project/skydive/topology/probes"
)

type example struct{ ctx probes.Context }

func Register() {}

func NewAgentProbe(ctx probes.Context, bundle *probe.Bundle) (probes.Handler, error) {
	return &example{ctx: ctx}, nil
}

func (p *example) Start() error {
	p.ctx.Logger.Infof("Example topology plugin started")
	return nil
}

func (p *example) Stop() {}
```

Build both artifacts from the same checkout with the same Go toolchain, module versions, build tags and compiler flags. Run these commands from the repository root with `CGO_ENABLED=1`, a C compiler and the Skydive build dependencies installed.

```sh
go build -o /tmp/skydive .
go build -buildmode=plugin -o /tmp/example.so /path/to/example.go
```

Install the shared object as `/usr/local/lib/skydive/example.so`. Add this top-level section to the agent configuration, then restart the agent with the matching binary and configuration file.

```yaml
plugin:
  plugins_dir: /usr/local/lib/skydive
  topology:
    probes:
      - example
```

Use the filename without `.so`. The [loader](topology.go) appends the extension. Keep built-in probes in `agent.topology.probes`. Check the startup log for the resolved plugin path and the example's startup message. To disable the example, remove its entry and restart.

## Registration and startup

* Every plugin must export `func Register()` and at least one constructor. Use `Register` to install metadata decoders shared by the agent and analyzer. The example has no custom metadata.
* The [agent](../agent/topology_probes.go) calls every registration function before invoking the available `NewAgentProbe` constructors. The returned handlers join the bundle under their configured names. Keep names unique.
* The [analyzer](../analyzer/probes.go) calls `Register` when configured to load the plugin. The loader recognizes `NewAnalyzerProbe` with the same signature as `NewAgentProbe`, but this analyzer does not invoke that constructor.
* A missing symbol, incorrect signature or incompatible shared package can prevent startup. If Go reports a different version of a package, rebuild both artifacts together. An agent-only plugin needs no analyzer configuration unless the analyzer must also register its decoders.
