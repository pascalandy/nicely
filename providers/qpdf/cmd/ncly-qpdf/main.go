// Command ncly-qpdf runs the qpdf provider as an external provider.
package main

import (
	"github.com/pascalandy/nicely/providers/qpdf"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(qpdf.Provider) }
