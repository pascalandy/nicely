package cli

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/pascalandy/nicely/internal/keychain"
	"github.com/pascalandy/nicely/sdk/contract"
)

// A scenario cannot end the --timeout of doctor before the limit of the
// keychain without a race. On a busy machine, a short --timeout can pass before
// doctor reaches the keychain. The clock of synctest makes these times exact.

// silentKeychain never answers, until the test closes it. It counts its calls.
type silentKeychain struct {
	keychain.Backend
	closed chan struct{}
	calls  int
}

func (k *silentKeychain) Get(string, string) (string, error) {
	k.calls++
	<-k.closed
	return "", keychain.ErrNotFound
}

// refusingKeychain refuses each call at once.
type refusingKeychain struct{ keychain.Backend }

func (refusingKeychain) Get(string, string) (string, error) { return "", os.ErrPermission }

// timedProvider returns a provider whose status command needs the key of
// deepgram, which its grant allows. Its program does not exist.
func timedProvider(t *testing.T) *provider {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))
	t.Setenv("DEEPGRAM_API_KEY", "")
	path := filepath.Join(dir, "ncly-hello")
	for file, text := range map[string]string{
		path: "",
		path + ".toml": `format_version = 1
contract_version = 1
domain = "hello"
[[commands]]
path = "hello"
summary = "hello.summary"
[[commands]]
path = "hello status"
summary = "hello.summary"
doctor = true
effects = { network = true }
requires = { keys = ["deepgram"] }
[commands.result]
kind = "report"
[[commands.flags]]
name = "live"
summary = "hello.summary"
`,
		path + ".locales/en.toml": "[\"hello.summary\"]\ndescription = \"Summary.\"\nother = \"Greet people\"\n",
		grantsPath():              `{"format_version":1,"grants":[{"service":"deepgram","domain":"hello","path":"` + path + `","granted_at":"2026-10-17T04:00:00Z"}]}`,
	} {
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	e := loadProvider("hello", path)
	if e.broken != nil {
		t.Fatalf("the fixture is broken: %v", e.broken)
	}
	return e
}

func TestDoctorTimeoutEndsBeforeTheKeychainAnswers(t *testing.T) {
	e := timedProvider(t)
	p := catalogs.Printer("en")
	for _, c := range []struct {
		name string
		run  func(*prober) []check
		want []check
	}{
		{"auth", func(pr *prober) []check { return pr.auth([]*provider{e}, pr.keys) }, []check{
			{ID: "auth.keychain", Component: "auth", Message: p.T("doctor.keychain_timeout")},
			{ID: "auth.grants", Component: "auth", Message: p.T("doctor.not_started", map[string]any{"Name": "grants"})},
			{ID: "auth.deepgram", Component: "auth", Message: p.T("doctor.not_started", map[string]any{"Name": "deepgram"})},
		}},
		// A command that started would fail to start, with EXTENSION_INVALID.
		{"status", func(pr *prober) []check { return pr.status(e) }, []check{
			{ID: "hello.status", Component: "hello", Message: p.T("doctor.status_key_timeout", map[string]any{"Name": "hello status"})},
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				k := &silentKeychain{closed: make(chan struct{})}
				defer close(k.closed)
				start := time.Now()
				got := c.run(&prober{p: p, live: true, ctx: t.Context(), deadline: start.Add(time.Second), keys: keychain.New(k, false)})
				if took := time.Since(start); took != time.Second {
					t.Errorf("doctor waited %v, want the second of --timeout", took)
				}
				for i := range c.want {
					c.want[i].Status, c.want[i].Code, c.want[i].Hint = statusFail, contract.CheckTimeout, p.T("doctor.timeout_hint")
				}
				if !slices.EqualFunc(got, c.want, sameCheck) {
					t.Errorf("doctor answered %+v, want %+v", got, c.want)
				}
				if k.calls != 1 {
					t.Errorf("doctor asked the keychain %d times, want once", k.calls)
				}
			})
		})
	}
}

// A keychain that refuses before --timeout passes keeps that answer. Doctor
// then waits for a signal that could have come with the refusal, and the
// deadline passes meanwhile. The checks after it find the deadline passed.
func TestDoctorKeepsARefusalThatComesBeforeItsTimeout(t *testing.T) {
	e := timedProvider(t)
	p := catalogs.Printer("en")
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		pr := &prober{p: p, ctx: t.Context(), deadline: start.Add(20 * time.Millisecond), keys: keychain.New(refusingKeychain{}, false)}
		got := pr.auth([]*provider{e}, pr.keys)
		if took := time.Since(start); took != 20*time.Millisecond {
			t.Errorf("doctor waited %v, want the 20 ms of --timeout", took)
		}
		if len(got) != 3 || got[0].Status != statusWarn || got[0].Code != contract.KeyringEnvOnly || got[2].Code != contract.CheckTimeout {
			t.Errorf("doctor answered %+v, want KEYRING_ENV_ONLY for the keychain, then CHECK_TIMEOUT for deepgram", got)
		}
	})
}

func sameCheck(a, b check) bool {
	return a.ID == b.ID && a.Component == b.Component && a.Status == b.Status && a.Code == b.Code && a.Message == b.Message && a.Hint == b.Hint && len(a.Next) == len(b.Next)
}
