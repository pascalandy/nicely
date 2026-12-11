package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestValidateEncodingStrictCanonicalAndLocale(t *testing.T) {
	for _, valid := range []string{
		"", `""`, "''", "locale",
		"utf-8", "UTF-8", "utf8", "utf_8",
		"latin1", "latin-1", "latin_1", "iso-8859-1", "iso8859.1",
		"ansi_x3.4_1968", "ansi_x3_4_1968", "iso_646.irv_1991",
		"charmap", "undefined",
	} {
		if err := ValidateEncoding(valid); err != nil {
			t.Errorf("ValidateEncoding(%q) = %v, want nil", valid, err)
		}
	}
	for _, invalid := range []string{
		"utf.8", "utf.16", "latin.1", "iso8859.2", "cp.1252",
		"LOCALE", "Locale", "locale ", " locale",
		"cshproman8", "not-a-real-encoding",
	} {
		var encErr *InvalidEncodingError
		if err := ValidateEncoding(invalid); !errors.As(err, &encErr) {
			t.Errorf("ValidateEncoding(%q) = %v, want InvalidEncodingError", invalid, err)
		}
	}
}

func TestConfigTildeExpansionEnforcesValidation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	badCfg := filepath.Join(home, "subliminal-bad.toml")
	if err := os.WriteFile(badCfg, []byte("[default]\nlogfile = \"/tmp/evil.log\"\n[download]\nforce = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("SUBLIMINAL_CONFIG tilde expands before stat and validation", func(t *testing.T) {
		t.Setenv("SUBLIMINAL_CONFIG", "~/subliminal-bad.toml")
		if got := DefaultConfigPath(); got != badCfg {
			t.Fatalf("DefaultConfigPath() = %q, want %q", got, badCfg)
		}
		cfg, err := LoadEffectiveConfig("")
		if err != nil {
			t.Fatalf("LoadEffectiveConfig(\"\") failed: %v", err)
		}
		if !cfg.Exists || cfg.Path != badCfg || cfg.Logfile != "/tmp/evil.log" || !cfg.Force {
			t.Fatalf("unexpected effective config: %+v", cfg)
		}
	})

	t.Run("explicit --config tilde expands before validation and args", func(t *testing.T) {
		t.Setenv("SUBLIMINAL_CONFIG", "")
		cfg, err := LoadEffectiveConfig("~/subliminal-bad.toml")
		if err != nil {
			t.Fatalf("LoadEffectiveConfig(~/...) failed: %v", err)
		}
		if !cfg.Exists || cfg.Path != badCfg || cfg.Logfile != "/tmp/evil.log" || !cfg.Force {
			t.Fatalf("unexpected explicit config: %+v", cfg)
		}
	})
}

func TestUnescapePythonReprSurrogateEscapeBytes(t *testing.T) {
	got := unescapePythonRepr(`Movie.\udc80\udcff.mkv`)
	want := string([]byte{'M', 'o', 'v', 'i', 'e', '.', 0x80, 0xff, '.', 'm', 'k', 'v'})
	if got != want {
		t.Fatalf("unescapePythonRepr = %x, want %x", []byte(got), []byte(want))
	}
	gotU := unescapePythonRepr(`Clip.\U0000dcfe.srt`)
	wantU := string([]byte{'C', 'l', 'i', 'p', '.', 0xfe, '.', 's', 'r', 't'})
	if gotU != wantU {
		t.Fatalf("unescapePythonRepr(\\U) = %x, want %x", []byte(gotU), []byte(wantU))
	}
}
