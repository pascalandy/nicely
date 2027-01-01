package sqliteutils

import "testing"

func TestDisabledSwitchesInFlagGroups(t *testing.T) {
	for _, args := range [][]string{
		{"insert", "a.db", "t", "a.csv", "--csv", "--tsv=false"},
		{"insert", "a.db", "t", "a.json", "--ignore=false", "--replace"},
		{"insert", "a.db", "t", "a.json", "--ignore=false", "--replace=false"},
		{"upsert", "a.db", "t", "a.csv", "--csv", "--tsv", "--tsv=false"},
		{"bulk", "a.db", "insert into t values(:a)", "a.csv", "--csv", "--nl=false"},
	} {
		if err := executeManifestCLI(t, args...); err != nil {
			t.Errorf("valid args %v failed: %v", args, err)
		}
	}
	assertUsageInvalidCLI(t, "insert", "a.db", "t", "a.csv", "--csv", "--tsv=false", "--tsv")
}
