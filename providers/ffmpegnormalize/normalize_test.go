package normalize

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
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

func fixture(t *testing.T) (string, provider.Call) {
	t.Helper()
	d := t.TempDir()
	in := filepath.Join(d, "a.mp3")
	if err := os.WriteFile(in, []byte("test"), 0o600); err != nil {
		t.Fatal(err)
	}
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	b, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return d, provider.Call{Printer: b.Printer("en"), Path: "ffmpegnormalize ebu", Args: []string{in, filepath.Join(d, "out.wav")}, Flags: map[string]string{}}
}

func TestRefusals(t *testing.T) {
	d, c := fixture(t)
	t.Setenv("PATH", t.TempDir())
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, d)
	c.Path = "ffmpegnormalize peak"
	c.Flags["level"] = "1"
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, d)
	delete(c.Flags, "level")
	c.Args[1] = c.Args[0]
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, d)
}

func fake(t *testing.T, body string) {
	t.Helper()
	bin := t.TempDir()
	for name, probe := range map[string]string{"ffmpeg": "ffmpeg version n9.1", "ffmpeg-normalize": "ffmpeg-normalize v1.47.2"} {
		script := "#!/bin/sh\ncase $1 in -version|--version) echo '" + probe + "'; exit 0;; esac\n" + body + "\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
}

func TestBadResult(t *testing.T) {
	for _, body := range []string{"exit 7", "echo '[]'", "echo broken"} {
		_, c := fixture(t)
		fake(t, body)
		out := handle(context.Background(), c)
		if len(out.Errors) == 0 || out.Errors[0].Code != contract.Runtime {
			t.Fatalf("%+v", out)
		}
		if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}

func TestCancel(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for signal, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		d, c := fixture(t)
		marker := filepath.Join(t.TempDir(), "started")
		fake(t, ": > '"+marker+"'\nexec /bin/sleep 10")
		providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{d}}, func(ctx context.Context) contract.Outcome { return handle(ctx, c) })
	}
}

func TestMissingEachProgram(t *testing.T) {
	for _, name := range []string{"ffmpeg", "ffmpeg-normalize"} {
		d, c := fixture(t)
		fake(t, "exit 9")
		if err := os.Remove(filepath.Join(os.Getenv("PATH"), name)); err != nil {
			t.Fatal(err)
		}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, d)
	}
}

func TestAliasAndMissingParent(t *testing.T) {
	d, c := fixture(t)
	if err := os.Link(c.Args[0], c.Args[1]); err != nil {
		t.Fatal(err)
	}
	c.Flags["force"] = "true"
	want := contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}
	providertest.Refuses(t, Provider, c, want, d)
	c.Args[1] = d + "/missing/../other.wav"
	providertest.Refuses(t, Provider, c, want, d)
}

func TestTruncatedSuccess(t *testing.T) {
	_, c := fixture(t)
	fake(t, `case "$0" in
 *ffmpeg-normalize)
 for last do :; done
 printf RIFF > "$last"
 echo '[{"status":"normalized","input_file":"test"}]' ;;
 *) exit 0 ;;
 esac`)
	out := handle(context.Background(), c)
	if len(out.Errors) != 1 || out.Errors[0].Code != contract.Runtime {
		t.Fatalf("%+v", out)
	}
	if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

const success = `case "$0" in
 *ffmpeg-normalize)
 for last do :; done
 printf 'verified' > "$last"
 echo '[{"status":"normalized","input_file":"test"}]' ;;
 *)
 echo out_time_us=1000000
 echo '[Parsed_astats_1 @ fake] Peak level dB: -20.0
[Parsed_astats_1 @ fake] RMS level dB: -23.0
    I: -23.0 LUFS' >&2 ;;
 esac`

func TestPublication(t *testing.T) {
	for _, name := range []string{"-out.wav", "link/../out.wav"} {
		t.Run(name, func(t *testing.T) {
			d, c := fixture(t)
			t.Chdir(d)
			if err := os.MkdirAll("real/child", 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("real/child", "link"); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename("a.mp3", "-input.mp3"); err != nil {
				t.Fatal(err)
			}
			c.Args = []string{"-input.mp3", name}
			fake(t, success)
			previous := syscall.Umask(0o077)
			defer syscall.Umask(previous)
			var stdout bytes.Buffer
			c.Stdout = &stdout
			for _, dry := range []bool{true, false} {
				c.JSON = dry
				if dry {
					c.Flags["dry-run"] = "true"
				} else {
					delete(c.Flags, "dry-run")
				}
				out := handle(context.Background(), c)
				if len(out.Errors) > 0 {
					t.Fatal(out.Errors)
				}
				if dry {
					if stdout.Len() != 0 || out.Data.(map[string]any)["dry_run"] != true {
						t.Fatal(stdout.String(), out)
					}
					if _, err := os.Stat(name); !os.IsNotExist(err) {
						t.Fatal(err)
					}
				} else if stdout.String() != "Wrote \""+name+"\"\n" {
					t.Fatal(stdout.String())
				}
			}
			if name == "link/../out.wav" {
				name = "real/out.wav"
			}
			info, err := os.Stat(name)
			if err != nil || info.Mode().Perm() != 0o600 {
				t.Fatal(info, err)
			}
			got, err := os.ReadFile(name)
			if err != nil || string(got) != "verified" {
				t.Fatal(string(got), err)
			}
		})
	}
}

func TestDestinationConflict(t *testing.T) {
	for _, kind := range []string{"occupied", "race", "replace"} {
		t.Run(kind, func(t *testing.T) {
			d, c := fixture(t)
			c.JSON = true
			path := c.Args[1]
			if kind != "race" {
				if err := os.WriteFile(path, []byte("other"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			body := success
			if kind != "occupied" {
				body = "printf competitor > '" + path + "'\n" + body
			}
			if kind == "replace" {
				c.Flags["force"] = "true"
			}
			fake(t, body)
			out := handle(context.Background(), c)
			m, err := contract.ParseManifest(manifest, "")
			if err != nil {
				t.Fatal(err)
			}
			v := m.Registry().Decide(out)
			if kind == "replace" {
				if v.Lead != contract.Runtime || v.Exit != 1 {
					t.Fatal(v)
				}
			} else {
				if v.Lead != contract.ConfirmationRequired || v.Exit != 2 {
					t.Fatal(v)
				}
			}
			want := "competitor"
			if kind == "occupied" {
				want = "other"
			}
			got, err := os.ReadFile(path)
			if err != nil || string(got) != want {
				t.Fatal(string(got), err)
			}
			entries, err := os.ReadDir(d)
			if err != nil || len(entries) != 2 {
				t.Fatal(entries, err)
			}
		})
	}
}

func TestFalseSuccess(t *testing.T) {
	for _, tc := range []struct{ mode, level, old, new string }{
		{"ebu", "", "-23.0 LUFS", "-70.0 LUFS"},
		{"rms", "0", "-23.0", "-1.7"},
		{"peak", "-99", "-20.0", "-91.0"},
	} {
		_, c := fixture(t)
		c.Path = "ffmpegnormalize " + tc.mode
		c.Flags["level"] = tc.level
		fake(t, strings.ReplaceAll(success, tc.old, tc.new))
		out := handle(context.Background(), c)
		if len(out.Errors) != 1 || out.Errors[0].Code != contract.Runtime {
			t.Fatal(out)
		}
		if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}

func TestShortRIFF(t *testing.T) {
	for _, size := range []int{50, 98} {
		_, c := fixture(t)
		raw := make([]byte, size)
		copy(raw, "RIFF\\\x00\x00\x00WAVE")
		if err := os.WriteFile(c.Args[0], raw, 0o600); err != nil {
			t.Fatal(err)
		}
		fake(t, success)
		out := handle(context.Background(), c)
		if len(out.Errors) != 1 || out.Errors[0].Code != contract.UsageInvalid {
			t.Fatal(out)
		}
		if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}

func TestTagCopy(t *testing.T) {
	for _, ext := range []string{".mp3", ".mp4", ".m4a", ".ogg", ".opus"} {
		t.Run(ext, func(t *testing.T) {
			d, c := fixture(t)
			c.Path = "ffmpegnormalize replaygain"
			in := d + "/input" + ext
			if err := os.Rename(c.Args[0], in); err != nil {
				t.Fatal(err)
			}
			c.Args = []string{in, d + "/out" + ext}
			tags := "REPLAYGAIN_TRACK_GAIN=1.00 dB\nREPLAYGAIN_TRACK_PEAK=0.100000"
			if ext == ".opus" {
				tags = "R128_TRACK_GAIN=256"
			}
			for _, variant := range []string{"wrong", "empty", "changed", "valid"} {
				metadata := tags
				if variant == "wrong" {
					metadata = strings.NewReplacer("256", "255", "1.00 dB", "0.00 dB").Replace(tags)
				}
				if variant == "empty" {
					metadata = ""
				}
				hash := strings.Repeat("a", 64)
				after := hash
				if variant == "changed" {
					after = strings.Repeat("b", 64)
				}
				fake(t, `case "$0" in
 *ffmpeg-normalize)
 case "$1" in *`+ext+`) ;; *) exit 1;; esac
 echo '[{"status":"normalized","input_file":"copy","ebu_pass2":{"input_i":-24,"input_tp":-20}}]' ;;
 *) case "$*" in
 *ffmetadata*) echo '`+metadata+`' ;;
 *input*) echo SHA256=`+hash+` ;;
 *) echo SHA256=`+after+` ;;
 esac ;;
 esac`)
				out := handle(context.Background(), c)
				got, err := os.ReadFile(c.Args[1])
				if variant == "valid" {
					if len(out.Errors) != 0 || err != nil || string(got) != "test" {
						t.Fatal(out, err)
					}
				} else if len(out.Errors) != 1 || out.Errors[0].Code != contract.Runtime || !os.IsNotExist(err) {
					t.Fatal(variant, out, err)
				}
			}
			c.Args[1] = d + "/wrong.wav"
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, d)
		})
	}
}
