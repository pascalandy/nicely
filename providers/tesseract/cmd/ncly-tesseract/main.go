package main

import (
	"github.com/pascalandy/nicely/providers/tesseract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func main() { provider.Main(tesseract.Provider) }
