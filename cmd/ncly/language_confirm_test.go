package main

import (
	"bytes"
	stdgzip "compress/gzip"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/creack/pty"
	"golang.org/x/sys/unix"

	"github.com/pascalandy/nicely/sdk/provider"
)

// TestLanguageConfirmationsInPTY proves AC-07 for every active language.
// It exercises one core confirmation and one provider confirmation in a real PTY.
func TestLanguageConfirmationsInPTY(t *testing.T) {
	t.Parallel()
	h := newLangHarness(t)
	shared := t.TempDir()
	configDir := filepath.Join(shared, "config")
	dataDir := filepath.Join(shared, "data")
	stateDir := filepath.Join(shared, "state")
	for _, d := range []string{configDir, dataDir, stateDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	h.installLangProviders(t, dataDir, "gzip")

	english := map[string]string{
		"core":     loadOwnerPrinter(t, "en", "internal/cli/locales").T("auth.remove_question", map[string]any{"Service": "openai"}),
		"provider": loadOwnerPrinter(t, "en", "sdk/i18n/locales").T("confirm.overwrite", map[string]any{"Path": provider.Display("out.gz")}),
	}
	langs := append([]string{"en"}, activeLanguages(t)...)
	for _, lang := range langs {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()
			p := loadOwnerPrinter(t, lang, "sdk/i18n/locales")
			choices := p.T("confirm.choices")
			localYes := pickLocalYes(p.T("confirm.yes"))
			question := map[string]string{
				"core":     loadOwnerPrinter(t, lang, "internal/cli/locales").T("auth.remove_question", map[string]any{"Service": "openai"}),
				"provider": p.T("confirm.overwrite", map[string]any{"Path": provider.Display("out.gz")}),
			}
			if lang != "en" && (localYes == "y" || localYes == "yes") {
				t.Fatalf("confirm.yes holds no local answer: %q", p.T("confirm.yes"))
			}
			if lang != "en" && (question["core"] == english["core"] || question["provider"] == english["provider"]) {
				t.Fatalf("a confirmation asks in English: %q", question)
			}
			answers := []struct {
				name   string
				reply  string
				accept bool
			}{
				{name: "local_yes", reply: localYes, accept: true},
				{name: "ascii_y", reply: "y", accept: true},
				{name: "ascii_yes", reply: "yes", accept: true},
				{name: "refused_word", reply: "nope", accept: false},
			}

			for _, ans := range answers {
				t.Run("core_"+ans.name, func(t *testing.T) {
					homeDir := t.TempDir()
					cacheDir := t.TempDir()
					seedTestKeychain(t, homeDir, map[string]string{"openai": "sk-pty-openai"})
					env := buildEnv(envOpts{
						home:      homeDir,
						configDir: configDir,
						dataDir:   dataDir,
						stateDir:  stateDir,
						cacheDir:  cacheDir,
						path:      h.pathWithTools,
						extra:     map[string]string{"TERM": "xterm-256color"},
					})
					code, screen := runConfirmInPTY(t, homeDir, env, h.nclyPath,
						[]string{"--lang", lang, "auth", "logout", "openai"},
						choices, ans.reply)
					plain := ansi.Strip(screen)
					if !strings.Contains(plain, choices) || !strings.Contains(plain, question["core"]) {
						t.Fatalf("core prompt missing %q or %q:\n%s", question["core"], choices, plain)
					}
					logBytes, err := os.ReadFile(filepath.Join(homeDir, "test-keychain.jsonl"))
					if err != nil {
						t.Fatal(err)
					}
					deleted := strings.Contains(string(logBytes), `"call":"delete","account":"openai"`)
					if ans.accept {
						if code != 0 || !deleted {
							t.Fatalf("core %s (%q): exit=%d deleted=%t\n%s", ans.name, ans.reply, code, deleted, plain)
						}
					} else {
						if code != 2 || deleted || !strings.Contains(plain, "CONFIRMATION_REQUIRED") {
							t.Fatalf("core %s (%q): exit=%d deleted=%t\n%s", ans.name, ans.reply, code, deleted, plain)
						}
					}
				})

				t.Run("provider_"+ans.name, func(t *testing.T) {
					homeDir := t.TempDir()
					cacheDir := t.TempDir()
					workDir := t.TempDir()
					payload := "nicely confirm payload\n"
					if err := os.WriteFile(filepath.Join(workDir, "in.txt"), []byte(payload), 0o644); err != nil {
						t.Fatal(err)
					}
					outPath := filepath.Join(workDir, "out.gz")
					if err := os.WriteFile(outPath, []byte("original"), 0o644); err != nil {
						t.Fatal(err)
					}
					env := buildEnv(envOpts{
						home:      homeDir,
						configDir: configDir,
						dataDir:   dataDir,
						stateDir:  stateDir,
						cacheDir:  cacheDir,
						path:      h.pathWithTools,
						extra:     map[string]string{"TERM": "xterm-256color"},
					})
					code, screen := runConfirmInPTY(t, workDir, env, h.nclyPath,
						[]string{"--lang", lang, "gzip", "compress", "in.txt", "out.gz"},
						choices, ans.reply)
					plain := ansi.Strip(screen)
					if !strings.Contains(plain, choices) || !strings.Contains(plain, question["provider"]) {
						t.Fatalf("provider prompt missing %q or %q:\n%s", question["provider"], choices, plain)
					}
					gotBytes, err := os.ReadFile(outPath)
					if err != nil {
						t.Fatal(err)
					}
					if ans.accept {
						if code != 0 {
							t.Fatalf("provider %s (%q): exit=%d, want 0\n%s", ans.name, ans.reply, code, plain)
						}
						if decompressed := mustGunzip(t, gotBytes); decompressed != payload {
							t.Fatalf("provider %s: output content %q, want %q", ans.name, decompressed, payload)
						}
					} else {
						if code != 2 || string(gotBytes) != "original" || !strings.Contains(plain, "CONFIRMATION_REQUIRED") {
							t.Fatalf("provider %s (%q): exit=%d content=%q\n%s", ans.name, ans.reply, code, string(gotBytes), plain)
						}
					}
				})
			}
		})
	}
}

// pickLocalYes chooses the first local confirmation word distinct from ASCII y.
func pickLocalYes(list string) string {
	first := ""
	for word := range strings.SplitSeq(list, ",") {
		w := strings.TrimSpace(word)
		if w == "" {
			continue
		}
		if first == "" {
			first = w
		}
		lower := strings.ToLower(w)
		if lower != "y" && lower != "yes" {
			return w
		}
	}
	if first != "" {
		return first
	}
	return "yes"
}

func mustGunzip(t *testing.T, data []byte) string {
	t.Helper()
	gr, err := stdgzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("output is not valid gzip: %v", err)
	}
	defer func() { _ = gr.Close() }()
	out, err := io.ReadAll(gr)
	if err != nil {
		t.Fatalf("read gzip: %v", err)
	}
	return string(out)
}

// runConfirmInPTY runs ncly on a real pseudo-terminal, waits for prompt, types
// answer followed by Enter, and checks that terminal settings remain intact.
func runConfirmInPTY(t *testing.T, dir string, env []string, nclyPath string, args []string, prompt, answer string) (int, string) {
	t.Helper()
	ptmx, tty, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ptmx.Close() }()
	if err := pty.Setsize(ptmx, &pty.Winsize{Rows: 24, Cols: 80}); err != nil {
		t.Fatal(err)
	}
	found, err := unix.IoctlGetTermios(int(tty.Fd()), ioctlGetTermios)
	if err != nil {
		t.Fatal(err)
	}
	cmd, err := startInPTY(tty, dir, env, nclyPath, args)
	if err != nil {
		t.Fatal(err)
	}
	screen := &ptyScreen{changed: make(chan struct{}, 1)}
	go screen.read(ptmx)
	if !screen.waitFor(prompt, 10*time.Second) {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("prompt %q never appeared on PTY:\n%s", prompt, ansi.Strip(screen.text()))
	}
	if _, err := ptmx.WriteString(answer + "\r"); err != nil {
		t.Fatal(err)
	}
	code, err := processExitCode(cmd.Wait())
	if err != nil {
		t.Fatal(err)
	}
	left, err := unix.IoctlGetTermios(int(settingsSide(ptmx, tty).Fd()), ioctlGetTermios)
	if err != nil {
		t.Fatal(err)
	}
	_ = tty.Close()
	screen.waitDone(2 * time.Second)
	text := screen.text()
	if left.Lflag&unix.ECHO == 0 {
		t.Errorf("terminal left with echo off")
	}
	if modes := changedModes(text); len(modes) > 0 || *left != *found {
		t.Errorf("terminal state changed: modes=%v settingsChanged=%t", modes, *left != *found)
	}
	return code, text
}

func startInPTY(tty *os.File, dir string, env []string, nclyPath string, args []string) (*exec.Cmd, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	report, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer func() { _ = report.Close() }()
	cmdArgs := append([]string{"ptystart", nclyPath, "ncly"}, args...)
	cmd := &exec.Cmd{
		Path:       self,
		Args:       cmdArgs,
		Dir:        dir,
		Env:        env,
		Stdin:      tty,
		Stdout:     tty,
		Stderr:     tty,
		ExtraFiles: []*os.File{w},
	}
	err = cmd.Start()
	_ = w.Close()
	if err != nil {
		return nil, err
	}
	failed, err := io.ReadAll(report)
	if err == nil && len(failed) == 0 {
		return cmd, nil
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	if err == nil {
		err = errors.New(string(failed))
	}
	return nil, err
}
