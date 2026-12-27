package main

import (
	m4btool "github.com/pascalandy/nicely/providers/m4btool"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(m4btool.Provider) }
