package main

import (
	normalize "github.com/pascalandy/nicely/providers/ffmpegnormalize"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(normalize.Provider) }
