package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// TestExecutable gives one tool of the fixture a program of another name.
func TestExecutable(t *testing.T) {
	const plain = "has the executable %q, which must be one name without a path or arguments"
	for _, tc := range []struct{ tool, executable, want string }{
		{"HandBrakeCLI", "g++-14.2_x", ""},
		{"HandBrakeCLI", "bin/hb", plain},
		{"HandBrakeCLI", `bin\hb`, plain},
		{"HandBrakeCLI", "hb -i", plain},
		{"HandBrakeCLI", "hb\n-i", plain},
		{"HandBrakeCLI", "..", plain},
		{"HandBrakeCLI", "HandBrakeCLI", "names the executable %q, which is its own name. Leave the key out"},
		{"Deepgram", "dg", "names the executable %q, and its kind is not cli"},
		{"Deepgram", "", "has an empty executable. Name the program, or leave the key out"},
	} {
		head := "[tool." + tc.tool + "]\n"
		text := strings.Replace(valid, head, head+fmt.Sprintf("executable = %q\n", tc.executable), 1)
		_, problems, err := loadGraph(repository(text))
		var want []string
		if tc.want != "" {
			want = []string{fmt.Sprintf("%s: the tool %q ", graphFile, tc.tool) + strings.Replace(tc.want, "%q", fmt.Sprintf("%q", tc.executable), 1)}
		}
		if err != nil || !slices.Equal(problems, want) {
			t.Errorf("%s %q: got %q %v, want %q", tc.tool, tc.executable, problems, err, want)
		}
	}
}
