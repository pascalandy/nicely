// Command distill checks official provider records from the tools module.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	if len(os.Args) != 3 || os.Args[1] != "check" {
		fmt.Fprintln(os.Stderr, "usage: just distill check <tool|--all>")
		os.Exit(2)
	}
	reports, err := checkProviders(filepath.Join("..", "providers"), os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	failed := false
	enc := json.NewEncoder(os.Stdout)
	for _, r := range reports {
		if err := enc.Encode(r); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		failed = failed || len(r.Diagnostics) > 0
	}
	if failed {
		os.Exit(1)
	}
}
