package client

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestCheckProgramReadsChangedManifestBytes(t *testing.T) {
	useQPDFStub(t, t.TempDir(), "#!/bin/sh\n[ \"$1\" = --version ] || exit 7\nprintf 'qpdf 12.4.2\\n'\n")
	original := prerequisiteManifest("12.4.2", "--version")
	data := slices.Clone(original)
	c := New(provider.Call{}, data)
	assertCode(t, c.CheckProgram(t.Context()), "")

	copy(data, prerequisiteManifest("99.0.0", "--version"))
	assertCode(t, c.CheckProgram(t.Context()), string(contract.PrereqMissing))
	assertCode(t, New(provider.Call{}, original).CheckProgram(t.Context()), "")

	replaced := prerequisiteManifest("12.4.2", "--changed")
	assertCode(t, New(provider.Call{}, replaced).CheckProgram(t.Context()), string(contract.PrereqMissing))
	assertCode(t, New(provider.Call{}, slices.Clone(original)).CheckProgram(t.Context()), "")
}

func TestCheckProgramRecoversFromInvalidManifest(t *testing.T) {
	useQPDFStub(t, t.TempDir(), "#!/bin/sh\nprintf 'qpdf 12.4.2\\n'\n")
	good := prerequisiteManifest("12.4.2", "--version")
	for _, tc := range []struct {
		name, from, to, rule string
	}{
		{"syntax", `domain = "qpdf"`, `domain = [qpdf]`, "extension.file_syntax"},
		{"contract", "contract_version = 1", "contract_version = 2", "extension.contract_version"},
		{"schema", `type = "object"`, `type = "string"`, "extension.schema"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := slices.Clone(good)
			c := New(provider.Call{}, data)
			assertCode(t, c.CheckProgram(t.Context()), "")
			copy(data, bytes.Replace(good, []byte(tc.from), []byte(tc.to), 1))
			for range 2 {
				err := c.CheckProgram(t.Context())
				var rule *contract.RuleError
				if !errors.As(err, &rule) || rule.Rule != tc.rule || rule.Data["caller"] != nil {
					t.Fatalf("expected an independent %s error, got %#v", tc.rule, err)
				}
				rule.Rule = "caller mutation"
				rule.Data["caller"] = true
			}
			copy(data, good)
			assertCode(t, c.CheckProgram(t.Context()), "")
		})
	}
}

func TestCheckProgramKeepsConcurrentDeclarationsSeparate(t *testing.T) {
	useQPDFStub(t, t.TempDir(), `#!/bin/sh
case "$1" in
  --current) printf 'qpdf 12.4.2\n' ;;
  --legacy) printf 'qpdf 1.0.0\n' ;;
  *) exit 7 ;;
esac
`)
	cases := []struct {
		version, probe, want string
	}{
		{"12.4.2", "--current", ""},
		{"99.0.0", "--current", string(contract.PrereqMissing)},
		{"12.4.2", "--legacy", string(contract.PrereqMissing)},
		{"1.0.0", "--legacy", ""},
	}
	type result struct {
		err  error
		want string
	}
	results := make(chan result, len(cases)*4)
	start := make(chan struct{})
	ctx := t.Context()
	for _, tc := range cases {
		c := New(provider.Call{}, prerequisiteManifest(tc.version, tc.probe))
		go func() {
			<-start
			for range 4 {
				results <- result{c.CheckProgram(ctx), tc.want}
			}
		}()
	}
	close(start)
	var checks []result
	for range len(cases) * 4 {
		checks = append(checks, <-results)
	}
	for _, got := range checks {
		assertCode(t, got.err, got.want)
	}
}

func TestCheckProgramRechecksDynamicProgramState(t *testing.T) {
	dir, empty := t.TempDir(), t.TempDir()
	t.Setenv("PATH", dir)
	c := New(provider.Call{}, prerequisiteManifest("12.4.2", "--version"))
	for _, tc := range []struct {
		name, body, path, want string
	}{
		{"found", "printf 'qpdf 12.4.2\\n'", dir, ""},
		{"older version", "printf 'qpdf 1.0.0\\n'", dir, string(contract.PrereqMissing)},
		{"probe failure", "exit 7", dir, string(contract.PrereqMissing)},
		{"no version", "printf 'unversioned\\n'", dir, string(contract.PrereqMissing)},
		{"recovered", "printf 'qpdf 12.4.2\\n'", dir, ""},
		{"different PATH", "printf 'qpdf 12.4.2\\n'", empty, string(contract.PrereqMissing)},
		{"restored PATH", "printf 'qpdf 12.4.2\\n'", dir, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(dir, "qpdf"), []byte("#!/bin/sh\n"+tc.body+"\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", tc.path)
			assertCode(t, c.CheckProgram(t.Context()), tc.want)
		})
	}
	if err := os.Chmod(filepath.Join(dir, "qpdf"), 0o600); err != nil {
		t.Fatal(err)
	}
	assertCode(t, c.CheckProgram(t.Context()), string(contract.PrereqMissing))
	if err := os.Chmod(filepath.Join(dir, "qpdf"), 0o700); err != nil {
		t.Fatal(err)
	}
	assertCode(t, c.CheckProgram(t.Context()), "")
}

func TestCheckProgramKeepsInstallCommandsIndependent(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "brew"), []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	data := prerequisiteManifest("12.4.2", "--version")
	for range 2 {
		err := New(provider.Call{}, data).CheckProgram(t.Context())
		var wrapped *WrapOutcomeError
		if !errors.As(err, &wrapped) || len(wrapped.Outcome.Errors) != 1 {
			t.Fatalf("expected a prerequisite outcome, got %#v", err)
		}
		problem := &wrapped.Outcome.Errors[0]
		want := []string{"brew", "install", "qpdf"}
		if problem.Code != contract.PrereqMissing || !slices.Equal(problem.Next, want) || problem.Hint != strings.Join(want, " ") {
			t.Fatalf("expected an independent install command, got %+v", problem)
		}
		problem.Next[0] = "caller mutation"
	}
	t.Setenv("PATH", t.TempDir())
	err := New(provider.Call{}, data).CheckProgram(t.Context())
	var wrapped *WrapOutcomeError
	if !errors.As(err, &wrapped) || len(wrapped.Outcome.Errors) != 1 {
		t.Fatalf("expected a prerequisite outcome, got %#v", err)
	}
	problem := wrapped.Outcome.Errors[0]
	if problem.Code != contract.PrereqMissing || problem.Next != nil || problem.Hint != "" {
		t.Fatalf("expected no install command without a package manager, got %+v", problem)
	}
}

func prerequisiteManifest(version, probe string) []byte {
	return []byte(fmt.Sprintf(`format_version = 1
contract_version = 1
domain = "qpdf"

[programs.qpdf]
version = %q
probe = [%q]
install = { brew = ["brew", "install", "qpdf"] }

[[commands]]
path = "qpdf"
summary = "qpdf.summary"

[[commands]]
path = "qpdf check"
summary = "qpdf.check"
requires = { bins = ["qpdf"] }
effects = { user_writes = false, network = false, paid = false }
result = { schema = { type = "object" } }
`, version, probe))
}
