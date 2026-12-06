// Command ncly-agent runs the agent provider as an external provider.
package main

import (
	"github.com/pascalandy/nicely/providers/agent"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(agent.Provider) }
