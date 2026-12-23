package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// posixEnvFor maps a canonical tag to a realistic POSIX locale string.
func posixEnvFor(lang string) string {
	table := map[string]string{
		"en":      "en_US.UTF-8",
		"en-XA":   "en_XA.UTF-8",
		"fr-CA":   "fr_CA.UTF-8",
		"es":      "es_ES.UTF-8",
		"pt-BR":   "pt_BR.UTF-8",
		"de":      "de_DE.UTF-8",
		"it":      "it_IT.UTF-8",
		"tr":      "tr_TR.UTF-8",
		"id":      "id_ID.UTF-8",
		"ru":      "ru_RU.UTF-8",
		"zh-Hans": "zh_CN.UTF-8",
		"zh-Hant": "zh_TW.UTF-8",
		"ja":      "ja_JP.UTF-8",
		"ko":      "ko_KR.UTF-8",
	}
	if v, ok := table[lang]; ok {
		return v
	}
	return strings.ReplaceAll(lang, "-", "_") + ".UTF-8"
}

type langMarkers struct {
	rootSummary    string
	doctorValid    string
	unknownCommand string
	skillSummary   string
	gzipSummary    string
}

func markersFor(t *testing.T, lang string) langMarkers {
	t.Helper()
	coreP := loadOwnerPrinter(t, lang, "sdk/i18n/locales", "internal/cli/locales")
	skillP := loadOwnerPrinter(t, lang, "sdk/i18n/locales", "providers/skill/locales")
	gzipP := loadOwnerPrinter(t, lang, "sdk/i18n/locales", "providers/gzip/locales")
	return langMarkers{
		rootSummary:    coreP.T("root.summary"),
		doctorValid:    coreP.T("doctor.config_valid"),
		unknownCommand: coreP.T("usage.unknown_command", map[string]any{"Name": "nope"}),
		skillSummary:   skillP.T("skill.summary"),
		gzipSummary:    gzipP.T("gzip.summary"),
	}
}

// TestLanguageSelectionAndPrecedence proves AC-06 across every active language.
// It checks help, doctor, errors, provider help, precedence, fallback, and Chinese scripts.
func TestLanguageSelectionAndPrecedence(t *testing.T) {
	t.Parallel()
	h := newLangHarness(t)
	shared := t.TempDir()
	dataDir := filepath.Join(shared, "data")
	stateDir := filepath.Join(shared, "state")
	for _, d := range []string{dataDir, stateDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	h.installLangProviders(t, dataDir, "gzip")
	enM := markersFor(t, "en")

	checkSurfaces := func(t *testing.T, configDir string, extraEnv map[string]string, flagArgs []string, want langMarkers, forbidPseudo bool, lang string) {
		t.Helper()
		homeDir := t.TempDir()
		cacheDir := t.TempDir()
		env := buildEnv(envOpts{
			home:      homeDir,
			configDir: configDir,
			dataDir:   dataDir,
			stateDir:  stateDir,
			cacheDir:  cacheDir,
			path:      h.pathWithTools,
			extra:     extraEnv,
		})
		run := func(args ...string) (int, string, string) {
			full := append(append([]string{}, flagArgs...), args...)
			code, out, errOut := h.runNcly(t, homeDir, env, full...)
			return code, ansi.Strip(out), ansi.Strip(errOut)
		}

		// Help page.
		code, out, errOut := run("--help")
		if code != 0 || !strings.Contains(out, want.rootSummary) {
			t.Errorf("%s --help: exit=%d want %q\nstdout=%s\nstderr=%s", lang, code, want.rootSummary, out, errOut)
		}
		if forbidPseudo && strings.Contains(out, "⟦") {
			t.Errorf("%s --help leaked pseudo-locale markers", lang)
		}

		// Doctor report.
		code, out, errOut = run("doctor")
		if code != 0 || !strings.Contains(out, want.doctorValid) {
			t.Errorf("%s doctor: exit=%d want %q\nstdout=%s\nstderr=%s", lang, code, want.doctorValid, out, errOut)
		}

		// Usage error.
		code, _, errOut = run("nope")
		if code != 2 || !strings.Contains(errOut, want.unknownCommand) {
			t.Errorf("%s nope: exit=%d want %q\nstderr=%s", lang, code, want.unknownCommand, errOut)
		}

		// Provider help: bundled skill and external gzip.
		code, out, errOut = run("skill", "--help")
		if code != 0 || !strings.Contains(out, want.skillSummary) {
			t.Errorf("%s skill --help: exit=%d want %q\nstdout=%s\nstderr=%s", lang, code, want.skillSummary, out, errOut)
		}
		code, out, errOut = run("gzip", "--help")
		if code != 0 || !strings.Contains(out, want.gzipSummary) {
			t.Errorf("%s gzip --help: exit=%d want %q\nstdout=%s\nstderr=%s", lang, code, want.gzipSummary, out, errOut)
		}
	}

	writeConfig := func(t *testing.T, configDir, file, lang string) {
		t.Helper()
		dir := filepath.Join(configDir, "nicely")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		content := ""
		if lang != "" {
			content = "lang = \"" + lang + "\"\n"
		}
		if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Precedence chain from highest to lowest:
	// --lang > NCLY_LANG > config.local.toml > config.toml > LC_ALL > LC_MESSAGES > LANG.
	levels := []string{"flag", "NCLY_LANG", "local", "shared", "LC_ALL", "LC_MESSAGES", "LANG"}

	langs := append([]string{"en-XA"}, activeLanguages(t)...)
	for _, lang := range langs {
		t.Run("precedence_"+lang, func(t *testing.T) {
			t.Parallel()
			want := markersFor(t, lang)
			if want.rootSummary == enM.rootSummary || want.doctorValid == enM.doctorValid || want.unknownCommand == enM.unknownCommand || want.skillSummary == enM.skillSummary || want.gzipSummary == enM.gzipSummary {
				t.Fatalf("%s markers match English; expected translated catalogs", lang)
			}
			opponent := "en-XA"
			forbidPseudo := true
			if lang == "en-XA" {
				opponent = "en"
				forbidPseudo = false
			}

			for idx, level := range levels {
				t.Run(level, func(t *testing.T) {
					cfgDir := t.TempDir()
					extra := map[string]string{}
					var flags []string
					setLevel := func(i int, val string) {
						switch levels[i] {
						case "flag":
							flags = []string{"--lang", val}
						case "NCLY_LANG":
							extra["NCLY_LANG"] = val
						case "local":
							writeConfig(t, cfgDir, "config.local.toml", val)
						case "shared":
							writeConfig(t, cfgDir, "config.toml", val)
						case "LC_ALL":
							extra["LC_ALL"] = posixEnvFor(val)
						case "LC_MESSAGES":
							extra["LC_MESSAGES"] = posixEnvFor(val)
						case "LANG":
							extra["LANG"] = posixEnvFor(val)
						}
					}
					setLevel(idx, lang)
					for lower := idx + 1; lower < len(levels); lower++ {
						setLevel(lower, opponent)
					}
					checkSurfaces(t, cfgDir, extra, flags, want, forbidPseudo, lang+"/"+level)

					// Verify the reverse boundary: English at idx overrides lang at idx+1.
					if idx+1 < len(levels) {
						revCfg := t.TempDir()
						revEnv := map[string]string{}
						var revFlags []string
						setRev := func(i int, val string) {
							switch levels[i] {
							case "flag":
								revFlags = []string{"--lang", val}
							case "NCLY_LANG":
								revEnv["NCLY_LANG"] = val
							case "local":
								writeConfig(t, revCfg, "config.local.toml", val)
							case "shared":
								writeConfig(t, revCfg, "config.toml", val)
							case "LC_ALL":
								revEnv["LC_ALL"] = posixEnvFor(val)
							case "LC_MESSAGES":
								revEnv["LC_MESSAGES"] = posixEnvFor(val)
							case "LANG":
								revEnv["LANG"] = posixEnvFor(val)
							}
						}
						setRev(idx, "en")
						setRev(idx+1, lang)
						env := buildEnv(envOpts{
							home: t.TempDir(), configDir: revCfg, dataDir: dataDir,
							stateDir: stateDir, cacheDir: t.TempDir(), path: h.pathWithTools, extra: revEnv,
						})
						args := append(revFlags, "--help")
						code, out, _ := h.runNcly(t, revCfg, env, args...)
						if code != 0 || !strings.Contains(ansi.Strip(out), enM.rootSummary) {
							t.Errorf("%s override %s over %s failed: exit=%d\n%s", lang, levels[idx], levels[idx+1], code, out)
						}
					}
				})
			}
		})
	}

	// Valid languages without a translation fall back to English without error, even over a French system.
	t.Run("untranslated_fallback", func(t *testing.T) {
		t.Parallel()
		for _, tag := range []string{"eu", "ms", "be", "az", "is", "C", "POSIX"} {
			checkSurfaces(t, t.TempDir(), map[string]string{"LANG": "fr_CA.UTF-8"}, []string{"--lang", tag}, enM, true, tag)
		}
	})

	// Chinese regional variants select Traditional or Simplified script once both catalogs exist.
	if hasCoreCatalog("zh-Hans") != hasCoreCatalog("zh-Hant") {
		t.Error("one Chinese script ships without the other")
	}
	if hasCoreCatalog("zh-Hans") && hasCoreCatalog("zh-Hant") {
		t.Run("chinese_scripts", func(t *testing.T) {
			t.Parallel()
			hans := markersFor(t, "zh-Hans")
			hant := markersFor(t, "zh-Hant")
			if hans.rootSummary == hant.rootSummary {
				t.Fatalf("zh-Hans and zh-Hant root.summary are identical: %q", hans.rootSummary)
			}
			cases := []struct {
				setting string
				want    langMarkers
				other   langMarkers
			}{
				{"zh_TW", hant, hans},
				{"zh_TW.UTF-8", hant, hans},
				{"zh_HK", hant, hans},
				{"zh_HK.UTF-8", hant, hans},
				{"zh_CN", hans, hant},
				{"zh_CN.UTF-8", hans, hant},
				{"zh_SG", hans, hant},
				{"zh_SG.UTF-8", hans, hant},
			}
			for _, tc := range cases {
				t.Run(tc.setting, func(t *testing.T) {
					cfgDir := t.TempDir()
					checkSurfaces(t, cfgDir, map[string]string{"LANG": tc.setting}, nil, tc.want, true, "LANG="+tc.setting)
					checkSurfaces(t, cfgDir, nil, []string{"--lang", tc.setting}, tc.want, true, "--lang="+tc.setting)
					env := buildEnv(envOpts{
						home: t.TempDir(), configDir: cfgDir, dataDir: dataDir,
						stateDir: stateDir, cacheDir: t.TempDir(), path: h.pathWithTools,
						extra: map[string]string{"LANG": tc.setting},
					})
					_, out, _ := h.runNcly(t, cfgDir, env, "--help")
					if strings.Contains(ansi.Strip(out), tc.other.rootSummary) {
						t.Errorf("%s matched wrong Chinese script %q", tc.setting, tc.other.rootSummary)
					}
				})
			}
		})
	}
}
