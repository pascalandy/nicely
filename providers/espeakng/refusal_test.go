package espeakng

import (
	"bytes"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestCompilerSources(t *testing.T) {
	t.Chdir(t.TempDir())
	fake(t, "exit 99")
	for _, sample := range []struct{ verb, file, text string }{
		{"tables", "phonemes", "include another\n"},
		{"tables", "phonemes", "phoneme aa\nvwl\nWAV(other)\nendphoneme\n"},
		{"tables", "phonemes", "phonemetable base\n"},
		{"intonations", "intonation", "tune s1\nprehead 20 30\n"},
		{"intonations", "intonation", "include other\n"},
		{"dictionary", "en_list", "hello\x00hi h@loU\n"},
		{"debug", "en_list", "\xff"},
		{"debug", "en_list", ""},
		{"dictionary", "en_list", "// nothing\n"},
		{"dictionary", "en_rules", ".group a\n"},
		{"dictionary", "en_rules", "a a\n"},
	} {
		if err := os.WriteFile("en_list", []byte("hello h@loU\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(sample.file, []byte(sample.text), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, dry := range []string{"true", "false"} {
			c := newCall(t, sample.verb, map[string]string{"dry-run": dry, "force": "true"}, "out")
			if v, _ := run(t, c); v.Lead != contract.UsageInvalid {
				t.Fatal(sample, v)
			}
			if _, err := os.Stat("out"); !os.IsNotExist(err) {
				t.Fatal(err)
			}
		}
	}
}

func TestSpeechValidation(t *testing.T) {
	t.Chdir(t.TempDir())
	fake(t, `echo 'Pty Language Age/Gender VoiceName File'
echo '2 en-gb --/M English gmw/en (en 2)'`)
	c := newCall(t, "voices", nil)
	c.JSON = false
	var out bytes.Buffer
	c.Stdout = &out
	if v, _ := run(t, c); v.Exit != 0 || !strings.Contains(out.String(), "gmw/en") {
		t.Fatal(v, out.String())
	}
	for _, text := range []string{"...", "hello\x00", "\xff", strings.Repeat("a", 16385)} {
		if v, _ := run(t, newCall(t, "ipa", nil, text)); v.Lead != contract.UsageInvalid {
			t.Fatal(v)
		}
	}
	for _, voice := range []string{"fr-invalid", "en+bogus", "../en", "/en"} {
		for _, dry := range []string{"true", "false"} {
			if v, _ := run(t, newCall(t, "render", map[string]string{"voice": voice, "dry-run": dry}, "hello", "out")); v.Lead != contract.UsageInvalid {
				t.Fatal(v)
			}
		}
	}
	fake(t, "echo 'Error: The specified espeak-ng voice does not exist.' >&2; exit 1")
	if v, _ := run(t, newCall(t, "ipa", nil, "hello")); v.Lead != contract.UsageInvalid {
		t.Fatal(v)
	}
}

func TestPublication(t *testing.T) {
	t.Chdir(t.TempDir())
	mask := syscall.Umask(0o077)
	defer syscall.Umask(mask)
	fake(t, `echo hello > "${3#--phonout=}"`)
	c := newCall(t, "save", map[string]string{"force": "true"}, "hello", "-file")
	for _, mode := range []os.FileMode{0o600, 0o640} {
		if mode == 0o640 {
			if err := os.Chmod("-file", mode); err != nil {
				t.Fatal(err)
			}
		}
		if v, _ := run(t, c); v.Exit != 0 {
			t.Fatal(v)
		}
		if st, err := os.Stat("-file"); err != nil || st.Mode().Perm() != mode {
			t.Fatal(st, err)
		}
	}
	fake(t, `echo competing > ./-file; echo hello > "${3#--phonout=}"`)
	if v, _ := run(t, c); v.Lead != contract.Runtime {
		t.Fatal(v)
	}
	if b, err := os.ReadFile("-file"); err != nil || string(b) != "competing\n" {
		t.Fatal(err, string(b))
	}
}

func TestTruncatedSuccess(t *testing.T) {
	t.Chdir(t.TempDir())
	fake(t, `printf 'RIFF\046\000\000\000WAVEfmt ' > "$2"`)
	if v, _ := run(t, newCall(t, "render", nil, "hello", "out")); v.Lead != contract.Runtime {
		t.Fatal(v)
	}
	if _, err := os.Stat("out"); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
