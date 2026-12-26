package main

import (
	things "github.com/pascalandy/nicely/providers/thingscli"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(things.Provider) }
