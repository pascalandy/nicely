package main

import (
	"os"
	"regexp"
	"testing"
)

// scripts/test-parts-test.sh guards the parts of just test, and runs in the part shell itself. So this
// test, in another part, proves that no list drops the shell part or that guard.
func TestNoListDropsTheScriptTests(t *testing.T) {
	for _, tc := range []struct{ file, line string }{
		{"check.sh", `(?m)^checks=\(.* test-shell .*\)$`},
		{"test.sh", `(?m)^parts=\((.* )?shell( .*)?\)$`},
		{"test.sh", `(?m)^fct_shell\(\) \{\n(\t.*\n)*?\tfor name in test-parts `},
	} {
		data, err := os.ReadFile("../../../scripts/" + tc.file)
		if err != nil {
			t.Fatal(err)
		}
		if !regexp.MustCompile(tc.line).Match(data) {
			t.Errorf("scripts/%s no longer runs the script tests: no line matches %s", tc.file, tc.line)
		}
	}
}
