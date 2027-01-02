package duplicity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestRetentionDryRunCheckID(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, verb := range []string{"cleanup", "prune", "trim", "expire"} {
		t.Run(verb, func(t *testing.T) {
			c, dir := fixture(t, "exit 1")
			c.JSON = true
			c.Path = "duplicity " + verb
			c.Flags["dry-run"] = "true"
			cmd, ok := m.Command(c.Path)
			if !ok {
				t.Fatal(c.Path)
			}
			_, schema := cmd.Answer(true)
			validator, err := contract.Compile(schema)
			if err != nil {
				t.Fatal(err)
			}
			dst := filepath.Join(dir, "copy")
			c.Args = retentionArgs(verb, c.Args[0], dst)
			for _, id := range []string{"duplicity.run", "duplicity.replace"} {
				if id == "duplicity.replace" {
					if err := os.Mkdir(dst, 0o700); err != nil {
						t.Fatal(err)
					}
				}
				for _, force := range []string{"false", "true"} {
					c.Flags["force"] = force
					out := handle(t.Context(), c)
					if len(out.Errors) > 0 {
						t.Fatalf("dry run: %+v", out)
					}
					raw, err := json.Marshal(out.Data)
					if err != nil {
						t.Fatal(err)
					}
					if err := validator.Validate(raw); err != nil {
						t.Fatalf("schema: %v", err)
					}
					checks := out.Data.(fields)["pending_checks"].([]provider.PendingCheck)
					if len(checks) != 1 || checks[0].ID != id {
						t.Errorf("force=%s want %s, got %+v", force, id, checks)
					}
				}
			}
		})
	}
}
