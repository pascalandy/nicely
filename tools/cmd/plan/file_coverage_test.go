package main

import (
	"go/build"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

type fileCommand struct {
	Path    string
	Effects *struct {
		UserWrites bool `toml:"user_writes"`
	}
	Args  []struct{ Name string }
	Flags []struct{ Name, Value string }
}

func TestFileCoverage(t *testing.T) {
	root := filepath.Join("..", "..", "..", "providers")
	dirs, err := os.ReadDir(root)
	if err != nil || len(dirs) == 0 {
		t.Fatalf("read providers: %v", err)
	}
	gaps := map[string]string{}
	for _, dir := range dirs {
		if !dir.IsDir() {
			continue
		}
		folder := filepath.Join(root, dir.Name())
		var manifest struct{ Commands []fileCommand }
		if _, err := toml.DecodeFile(filepath.Join(folder, "manifest.toml"), &manifest); err != nil {
			t.Fatal(err)
		}
		if len(manifest.Commands) == 0 {
			t.Fatalf("%s: missing commands", folder)
		}
		covered := fileCases(t, folder)
		for _, cmd := range manifest.Commands {
			if cmd.Path == "" {
				t.Fatalf("%s: missing command path", folder)
			}
			if !strings.Contains(cmd.Path, " ") || covered[cmd.Path] {
				continue
			}
			if len(cmd.Args) == 0 && slices.ContainsFunc(manifest.Commands, func(other fileCommand) bool { return strings.HasPrefix(other.Path, cmd.Path+" ") }) {
				continue
			}
			if cmd.Effects == nil || cmd.Effects.UserWrites {
				gaps[cmd.Path] = "writer"
				continue
			}
			file, unknown := fileOperand(dir.Name(), cmd)
			if file {
				gaps[cmd.Path] = "input"
			}
			for _, name := range unknown {
				t.Errorf("%s: say in file_operands_test.go whether operand %q names a file", cmd.Path, name)
			}
		}
	}
	check := func(reason string, groups map[string]string) {
		t.Helper()
		for provider, verbs := range groups {
			for verb := range strings.SplitSeq(verbs, ", ") {
				path := provider + " " + verb
				if gaps[path] != reason {
					t.Errorf("remove stale or duplicate file gap: %s", path)
				}
				delete(gaps, path)
			}
		}
	}
	check("input", missingInputs)
	check("writer", missingWritersAM)
	check("writer", missingWritersNZ)
	check("writer", remoteWriters)
	for path, reason := range gaps {
		t.Errorf("missing %s case for %s", reason, path)
	}
}

func fileCases(t *testing.T, folder string) map[string]bool {
	t.Helper()
	covered := map[string]bool{}
	for kind := range guardHelpers {
		name := kind + "_guard_test.go"
		ok, err := build.Default.MatchFile(folder, name)
		if os.IsNotExist(err) || err == nil && !ok {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		src, err := os.ReadFile(filepath.Join(folder, name))
		if err != nil {
			t.Fatal(err)
		}
		commands, err := guardCommands(kind, src)
		if err != nil {
			t.Fatal(err)
		}
		for _, command := range commands {
			covered[command] = true
		}
	}
	return covered
}

func TestGuardDeclaration(t *testing.T) {
	folder := t.TempDir()
	source := `package demo
import "github.com/pascalandy/nicely/sdk/providertest"
func TestWriterGuard(t *testing.T) {
 if false { providertest.CompetingWriter(t, Provider, "demo hidden", "out", setup) }
 providertest.CompetingWriter(t, Provider, "demo run", "out", setup)
}
func example() { providertest.CompetingWriter(t, Provider, "demo unused", "out", setup) }
`
	source += "func setup() { t.Log(v.Exit); return }\n"
	write(t, filepath.Join(folder, "writer_guard_test.go"), source)
	got := fileCases(t, folder)
	if len(got) != 1 || !got["demo run"] {
		t.Fatalf("credited commands: %v", got)
	}
	for _, skip := range []string{`t.Skip("broken")`, `t.Skipf("broken")`, "t.SkipNow()", "return", "if t != nil { return }", "for { return }", "runtime.Goexit()", "os.Exit(0)", "requireTool(t.Skipf)", "defer os.Exit(0)"} {
		write(t, filepath.Join(folder, "writer_guard_test.go"), strings.Replace(source, " if false", " "+skip+"\n if false", 1))
		if got := fileCases(t, folder); len(got) != 0 {
			t.Errorf("%s: credited skipped commands: %v", skip, got)
		}
	}
}
