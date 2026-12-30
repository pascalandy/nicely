package dateutils

import (
	"testing"

	"github.com/pascalandy/nicely/providers/dateutils/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func assertVerdict(t *testing.T, out contract.Outcome, want contract.Verdict) {
	t.Helper()
	got := registry(t).Decide(out)
	if got != want {
		t.Fatalf("got verdict %+v, want %+v", got, want)
	}
	if want.Exit != contract.ExitOK && out.Effect != contract.NoEffect {
		t.Fatalf("refusal reported effect %v", out.Effect)
	}
}

// TestGuardVerdicts pins the exact refusal code and exit code for guard variants.
// It covers damaged files, incomplete results, malformed default outputs, and malformed name rows.
func TestGuardVerdicts(t *testing.T) {
	ok := contract.Verdict{Exit: contract.ExitOK}
	runtime := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	invalidText := contract.Verdict{Lead: client.CodeInvalidText, Exit: contract.ExitUsage}
	invalidDate := contract.Verdict{Lead: client.CodeInvalidDate, Exit: contract.ExitUsage}
	invalidDuration := contract.Verdict{Lead: client.CodeInvalidDuration, Exit: contract.ExitUsage}
	partMissing := contract.Verdict{Lead: client.CodePartMissing, Exit: contract.ExitUsage}

	t.Run("damage/add", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			data []byte
			want contract.Verdict
		}{
			{"control", []byte("2026-02-28\n"), ok},
			{"empty", nil, runtime},
			{"half", []byte("2026-"), runtime},
			{"cut", []byte("2026-02-28"), runtime},
			{"trailing", []byte("2026-02-28\njunk"), runtime},
			{"truncated-newline", []byte("2026-02-\n"), runtime},
			{"impossible-date", []byte("2026-02-30\n"), runtime},
			{"same-line-trailing", []byte("2026-02-28junk\n"), runtime},
		} {
			t.Run(tc.name, func(t *testing.T) {
				outFile := writeBytes(t, t.TempDir(), "out", tc.data)
				fake(t, "0.4.11", `[ -n "$probe" ] && { echo_lines; exit 0; }; /bin/cat '`+outFile+`'`)
				assertVerdict(t, run(t, "add", []string{"2026-01-31", "1mo"}, nil), tc.want)
			})
		}
		t.Run("datetime-truncated-to-date", func(t *testing.T) {
			fake(t, "0.4.11", `[ -n "$probe" ] && { echo_lines; exit 0; }; echo 2026-02-01`)
			assertVerdict(t, run(t, "add", []string{"2026-01-31T10:00:00", "1d"}, nil), runtime)
		})
	})

	t.Run("damage/add-list", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			data []byte
			want contract.Verdict
		}{
			{"control", []byte("2026-01-31"), ok},
			{"empty", nil, invalidText},
			{"half", []byte("2026-"), invalidDate},
			{"cut", []byte("2026-01-3"), invalidDate},
			{"trailing", []byte("2026-01-31junk"), invalidDate},
		} {
			t.Run(tc.name, func(t *testing.T) {
				path := writeBytes(t, t.TempDir(), "dates.txt", tc.data)
				fake(t, "0.4.11", `[ -n "$probe" ] && { echo_lines; exit 0; }; echo 2026-02-28`)
				assertVerdict(t, run(t, "add-list", []string{path, "1mo"}, nil), tc.want)
			})
		}
		t.Run("stdout-truncated-single", func(t *testing.T) {
			path := writeBytes(t, t.TempDir(), "dates.txt", []byte("2026-01-31\n"))
			fake(t, "0.4.11", `[ -n "$probe" ] && { echo_lines; exit 0; }; echo 2026-02-`)
			assertVerdict(t, run(t, "add-list", []string{path, "1mo"}, nil), runtime)
		})
		t.Run("stdout-damaged-middle-row", func(t *testing.T) {
			path := writeBytes(t, t.TempDir(), "dates.txt", []byte("2026-01-31\n2026-02-27\n2026-03-31\n"))
			fake(t, "0.4.11", `[ -n "$probe" ] && { echo_lines; exit 0; }; printf '2026-02-28\n2026-03-\n2026-04-30\n'`)
			assertVerdict(t, run(t, "add-list", []string{path, "1mo"}, nil), runtime)
		})
		t.Run("stdout-zoned-truncated", func(t *testing.T) {
			path := writeBytes(t, t.TempDir(), "times.txt", []byte("2026-01-31T10:00:00\n"))
			fake(t, "0.4.11", `[ -n "$probe" ] && { echo_lines; exit 0; }; echo 2026-02-01T10:`)
			assertVerdict(t, run(t, "add-list", []string{path, "1d"}, map[string]string{"zone": "UTC"}), runtime)
		})
	})

	t.Run("damage/add-durations", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			data []byte
			want contract.Verdict
		}{
			{"control", []byte("  1mo"), ok},
			{"empty", nil, invalidText},
			{"half", []byte("  "), invalidDuration},
			{"cut", []byte("  1m"), partMissing},
			{"trailing", []byte("  1mojunk"), invalidDuration},
		} {
			t.Run(tc.name, func(t *testing.T) {
				path := writeBytes(t, t.TempDir(), "durations.txt", tc.data)
				fake(t, "0.4.11", `[ -n "$probe" ] && { echo_lines; exit 0; }; echo 2026-02-28`)
				assertVerdict(t, run(t, "add-durations", []string{"2026-01-31", path}, nil), tc.want)
			})
		}
		t.Run("stdout-damaged-middle-row", func(t *testing.T) {
			path := writeBytes(t, t.TempDir(), "durations.txt", []byte("1d\n1mo\n2mo\n"))
			fake(t, "0.4.11", `[ -n "$probe" ] && { echo_lines; exit 0; }; printf '2026-02-01\n2026-02-\n2026-03-31\n'`)
			assertVerdict(t, run(t, "add-durations", []string{"2026-01-31", path}, nil), runtime)
		})
	})

	t.Run("damage/add-text", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			data []byte
			want contract.Verdict
		}{
			{"control", []byte("2026-02-28\n"), ok},
			{"empty", nil, runtime},
			{"half", []byte("2026-"), runtime},
			{"cut", []byte("2026-02-28"), runtime},
			{"trailing", []byte("2026-02-28\njunk"), runtime},
			{"truncated-newline", []byte("2026-02-\n"), runtime},
		} {
			t.Run(tc.name, func(t *testing.T) {
				path := writeBytes(t, t.TempDir(), "notes.txt", []byte("Due 2026-01-31.\n"))
				outFile := writeBytes(t, t.TempDir(), "out", tc.data)
				fake(t, "0.4.11", `[ -n "$probe" ] && { while IFS= read -r l; do echo "${l%$(printf '\001')}"; done; exit 0; }; /bin/cat '`+outFile+`'`)
				assertVerdict(t, run(t, "add-text", []string{path, "1mo"}, nil), tc.want)
			})
		}
		t.Run("stdout-damaged-middle-row", func(t *testing.T) {
			path := writeBytes(t, t.TempDir(), "notes.txt", []byte("a 2026-01-31 b 2026-02-27 c 2026-03-31\n"))
			fake(t, "0.4.11", `[ -n "$probe" ] && { while IFS= read -r l; do echo "${l%$(printf '\001')}"; done; exit 0; }; printf '2026-02-28\n2026-03-\n2026-04-30\n'`)
			assertVerdict(t, run(t, "add-text", []string{path, "1mo"}, nil), runtime)
		})
		t.Run("empty-input-file", func(t *testing.T) {
			path := writeBytes(t, t.TempDir(), "notes.txt", nil)
			fake(t, "0.4.11", "echo_lines")
			assertVerdict(t, run(t, "add-text", []string{path, "1mo"}, nil), invalidText)
		})
		t.Run("malformed-names-unbalanced-rows", func(t *testing.T) {
			// Row 1 has 3 fields and row 2 has 1 field: aggregate count still matches 2*19,
			// so per-row validation must reject it.
			path := writeBytes(t, t.TempDir(), "notes.txt", []byte("1 mars 2026\n"))
			fake(t, "0.4.11", `
case "$*" in
*--format=%a*|*--format=%b*)
  printf 'a\002b\002c\nd\n'
  n=0
  while IFS= read -r _; do n=$((n+1)); [ $n -gt 2 ] && printf 'x\002y\n'; done
  exit 0;;
esac
echo_lines`)
			assertVerdict(t, run(t, "add-text", []string{path, "1d"}, nil, "%d %B %Y"), runtime)
		})
		t.Run("malformed-names-blank-field", func(t *testing.T) {
			path := writeBytes(t, t.TempDir(), "notes.txt", []byte("1 mars 2026\n"))
			fake(t, "0.4.11", `
case "$*" in
*--format=%a*|*--format=%b*)
  while IFS= read -r _; do printf 'x\002   \n'; done
  exit 0;;
esac
echo_lines`)
			assertVerdict(t, run(t, "add-text", []string{path, "1d"}, nil, "%d %B %Y"), runtime)
		})
	})

	t.Run("results/add-list", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			items []string
			want  contract.Verdict
		}{
			{"control", []string{"2026-02-28", "2026-03-27"}, ok},
			{"without-1", []string{"2026-03-27"}, runtime},
			{"without-2", []string{"2026-02-28"}, runtime},
			{"empty", nil, runtime},
		} {
			t.Run(tc.name, func(t *testing.T) {
				path := writeBytes(t, t.TempDir(), "dates.txt", []byte("2026-01-31\n2026-02-27\n"))
				outFile := writeLines(t, tc.items)
				fake(t, "0.4.11", `[ -n "$probe" ] && { echo_lines; exit 0; }; /bin/cat '`+outFile+`'`)
				assertVerdict(t, run(t, "add-list", []string{path, "1mo"}, nil), tc.want)
			})
		}
	})

	t.Run("results/add-durations", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			items []string
			want  contract.Verdict
		}{
			{"control", []string{"2026-02-01", "2026-02-28"}, ok},
			{"without-1", []string{"2026-02-28"}, runtime},
			{"without-2", []string{"2026-02-01"}, runtime},
			{"empty", nil, runtime},
		} {
			t.Run(tc.name, func(t *testing.T) {
				path := writeBytes(t, t.TempDir(), "durations.txt", []byte("1d\n1mo\n"))
				outFile := writeLines(t, tc.items)
				fake(t, "0.4.11", `[ -n "$probe" ] && { echo_lines; exit 0; }; /bin/cat '`+outFile+`'`)
				assertVerdict(t, run(t, "add-durations", []string{"2026-01-31", path}, nil), tc.want)
			})
		}
	})

	t.Run("results/add-text", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			items []string
			want  contract.Verdict
		}{
			{"control", []string{"2026-02-28", "2026-03-27"}, ok},
			{"without-1", []string{"2026-03-27"}, runtime},
			{"without-2", []string{"2026-02-28"}, runtime},
			{"empty", nil, runtime},
		} {
			t.Run(tc.name, func(t *testing.T) {
				path := writeBytes(t, t.TempDir(), "notes.txt", []byte("From 2026-01-31 to 2026-02-27.\n"))
				outFile := writeLines(t, tc.items)
				fake(t, "0.4.11", `[ -n "$probe" ] && { while IFS= read -r l; do echo "${l%$(printf '\001')}"; done; exit 0; }; /bin/cat '`+outFile+`'`)
				assertVerdict(t, run(t, "add-text", []string{path, "1mo"}, nil), tc.want)
			})
		}
	})
}
