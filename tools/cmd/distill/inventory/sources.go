package inventory

import (
	"crypto/sha256"
	"fmt"
	"io/fs"

	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

func (inv Inventory) VerifySources(file string, files fs.FS) []records.Diagnostic {
	var diagnostics []records.Diagnostic
	for i, source := range inv.Sources {
		field := fmt.Sprintf("sources[%d].", i)
		data, err := fs.ReadFile(files, source.Location)
		if err != nil {
			diagnostics = append(diagnostics, records.Diagnostic{File: file, Field: field + "location", Message: records.ReadError(err, "saved source cannot be read")})
		} else if fmt.Sprintf("%x", sha256.Sum256(data)) != source.SHA256 {
			diagnostics = append(diagnostics, records.Diagnostic{File: file, Field: field + "sha256", Message: "saved source fingerprint differs"})
		}
	}
	return diagnostics
}
