package inventory

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

func (inv Inventory) VerifySources(file string, files fs.FS) []records.Diagnostic {
	var diagnostics []records.Diagnostic
	for i, source := range inv.Sources {
		field := fmt.Sprintf("sources[%d].", i)
		data, err := fs.ReadFile(files, source.Location)
		if err != nil {
			diagnostics = append(diagnostics, records.Diagnostic{File: file, Field: field + "location", Message: "saved source cannot be read"})
		} else if fmt.Sprintf("%x", sha256.Sum256(data)) != source.SHA256 {
			diagnostics = append(diagnostics, records.Diagnostic{File: file, Field: field + "sha256", Message: "saved source fingerprint differs"})
		}
	}
	// The sources folder escapes the size limits, so it holds declared sources only.
	declared := func(name string) bool {
		return slices.ContainsFunc(inv.Sources, func(s Source) bool { return s.Location == name })
	}
	err := fs.WalkDir(files, "sources", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || declared(name) {
			return err
		}
		diagnostics = append(diagnostics, records.Diagnostic{File: name, Field: "sources", Message: "file is not a declared saved source"})
		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		diagnostics = append(diagnostics, records.Diagnostic{File: "sources", Field: "sources", Message: "saved sources cannot be listed"})
	}
	return diagnostics
}
