package languagetool

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The live plan can assert counts but cannot compare language names.
func TestDetectLive(t *testing.T) {
	binary := os.Getenv("NCLY_LANGUAGETOOL_TEST_BINARY")
	if binary == "" {
		t.Skip("set NCLY_LANGUAGETOOL_TEST_BINARY to the absolute path of ncly-languagetool")
	}
	data, err := os.ReadFile("live.json")
	if err != nil {
		t.Fatal(err)
	}
	var plan struct{ Fixtures map[string][]byte }
	if err := json.Unmarshal(data, &plan); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]string{"sample.txt": "English", "french.txt": "French"} {
		t.Run(file, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, file), plan.Fixtures[file], 0o600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), binary, "detect", file, "--json")
			cmd.Dir = dir
			out, err := cmd.Output()
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%s", out)
			var result struct{ Language string }
			if err := json.Unmarshal(out, &result); err != nil {
				t.Fatal(err)
			}
			if result.Language != want {
				t.Fatalf("language = %q, want %q", result.Language, want)
			}
		})
	}
}
