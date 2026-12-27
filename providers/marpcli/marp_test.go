package marpcli

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T, body string) (provider.Call, string) {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	dir, bin := t.TempDir(), t.TempDir()
	input := filepath.Join(dir, "deck.md")
	if err = os.WriteFile(input, []byte("# Talk"), 0o600); err != nil {
		t.Fatal(err)
	}
	if body != "" {
		script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'marp 4.5.1'; exit; fi\n" + body
		if err = os.WriteFile(filepath.Join(bin, "marp"), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	return provider.Call{Path: "marpcli html", Args: []string{input, filepath.Join(dir, "out.html")}, Flags: map[string]string{}, JSON: true, Printer: bundle.Printer("en")}, dir
}

func TestRefusals(t *testing.T) {
	for _, verb := range []string{"html", "pdf"} {
		body := ""
		if verb == "pdf" {
			body = "exit 1"
		}
		call, dir := setup(t, body)
		call.Path = "marpcli " + verb
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
	}
	for _, body := range []string{"exit 1", `if [ "$6" = --template ]; then echo "<!DOCTYPE html><section></section>"; else echo broken > "$5"; fi`} {
		call, dir := setup(t, body)
		m, err := contract.ParseManifest(manifest, "")
		if err != nil {
			t.Fatal(err)
		}
		if v := m.Registry().Decide(write(t.Context(), call)); v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime {
			t.Fatal(v)
		}
		if _, err := os.Stat(filepath.Join(dir, "out.html")); !os.IsNotExist(err) {
			t.Fatal("published invalid file")
		}
	}
	call, dir := setup(t, "exit 1")
	if err := os.WriteFile(call.Args[1], []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}, dir)
	call.Args[1] = call.Args[0]
	call.Flags["force"] = "true"
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
}

func TestCancel(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "ready")
	call, dir := setup(t, ": > '"+marker+"'; exec /bin/sleep 60")
	providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: syscall.SIGTERM, Want: contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome { return write(ctx, call) })
}

func TestPreflight(t *testing.T) {
	for _, tc := range []struct{ verb, html string }{
		{"notes", "<section>Plain</section>"},
		{"pdf", `<img src="local.png">`},
	} {
		call, dir := setup(t, `if [ "$6" = --template ]; then echo '<!DOCTYPE html>`+tc.html+`'; fi`)
		if err := os.WriteFile(filepath.Join(os.Getenv("PATH"), "chromium"), []byte("#!/bin/sh\necho Chromium 159.0.8154.112\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		call.Path = "marpcli " + tc.verb

		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
	}
}

func TestCodeDeck(t *testing.T) {
	call, _ := setup(t, `echo '<!DOCTYPE html><code>// comment</code>'`)
	if err := os.WriteFile(call.Args[0], []byte("# Code\n\n```go\n// comment\n```\n\n`http:` https: &#"), 0o600); err != nil {
		t.Fatal(err)
	}
	call.Flags["dry-run"] = "true"
	if out := write(t.Context(), call); out.Data == nil {
		t.Fatal(out)
	}
}

func TestThemeFallback(t *testing.T) {
	for _, source := range []string{"garbage {{{ not css", "/* @theme broken */\ngarbage {{{ not css"} {
		call, dir := setup(t, `echo '<!DOCTYPE html><body><section id="1"></section></body></html>'`)
		call.Path = "marpcli theme"
		call.Flags["force"] = "true"
		css := filepath.Join(dir, "theme.css")
		call.Args = append(call.Args, css)
		for path, data := range map[string]string{css: source, call.Args[1]: "old"} {
			if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
	}
}
