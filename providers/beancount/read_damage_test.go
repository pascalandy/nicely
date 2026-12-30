package beancount

import (
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestReadDamage(t *testing.T) {
	cases := []struct {
		name, path, job, allowEmpty string
		report                      []byte
		args                        func(dir string) []string
	}{
		{
			name:   "check",
			path:   "beancount check",
			job:    "check",
			report: []byte("{\"errors\":[]}"),
			args:   func(dir string) []string { return []string{filepath.Join(dir, "ledger.bean")} },
		},
		{
			name:   "context",
			path:   "beancount context",
			job:    "context",
			report: []byte("** Transaction Id\n** Balances after transaction\nAssets:Cash -5 USD\n"),
			args:   func(dir string) []string { return []string{filepath.Join(dir, "ledger.bean"), "1"} },
		},
		{
			name:   "linked",
			path:   "beancount linked",
			job:    "linked",
			report: []byte("row\nNet Income: (-5 USD)\n"),
			args:   func(dir string) []string { return []string{filepath.Join(dir, "ledger.bean"), "^meal"} },
		},
		{
			name:   "region",
			path:   "beancount region",
			job:    "region",
			report: []byte("row\nNet Income: (-5 USD)\n"),
			args:   func(dir string) []string { return []string{filepath.Join(dir, "ledger.bean"), "1:1"} },
		},
		{
			name:       "missing-open",
			path:       "beancount missing-open",
			job:        "missing-open",
			report:     []byte("2024-01-02 open Assets:Cash\n"),
			allowEmpty: "bean-doctor prints nothing when all accounts are already open",
			args:       func(dir string) []string { return []string{filepath.Join(dir, "ledger.bean")} },
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			providertest.DamagedFile(t, Provider, tc.path, tc.report, func(t *testing.T, b []byte) providertest.FileCase {
				dir, bin := t.TempDir(), t.TempDir()
				file(t, filepath.Join(dir, "ledger.bean"), "2020-01-01 open Assets:Cash USD\n")
				file(t, filepath.Join(bin, "report"), string(b))
				if tc.job == "check" {
					file(t, filepath.Join(bin, "bean-check"), fakeVersion+`/bin/cat "$PATH/report"`+"\n")
				} else {
					file(t, filepath.Join(bin, "bean-check"), fakeVersion+"echo '{\"errors\":[]}'\n")
					file(t, filepath.Join(bin, "bean-doctor"), fakeVersion+`/bin/cat "$PATH/report"`+"\n")
				}
				t.Setenv("PATH", bin)
				return providertest.FileCase{
					Call:       call(t, tc.job, tc.args(dir)...),
					Protected:  []string{dir},
					AllowEmpty: tc.allowEmpty,
				}
			})
		})
	}
}
