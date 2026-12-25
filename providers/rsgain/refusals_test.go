package rsgain

import (
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/rsgain/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestRefusals(t *testing.T) {
	const never = "echo never >&2; exit 9"
	usage := contract.ExitUsage
	for _, tc := range []struct {
		name, path, body string
		flags            flags
		files            []string
		want             contract.Code
		exit             contract.ExitCode
	}{
		{"missing file", "rsgain tag", never, flags{"force": "true"}, []string{"none.mp3"}, client.CodeFileNotFound, usage},
		{"missing parent", "rsgain untag", never, flags{"force": "true"}, []string{"none/../song.mp3"}, client.CodeFileNotFound, usage},
		{"missing output folder", "rsgain tag", never, flags{"output": "none/new.mp3"}, []string{"song.mp3"}, client.CodeFileNotFound, usage},
		{"folder", "rsgain untag", never, flags{"force": "true"}, []string{"folder.mp3"}, contract.UsageInvalid, usage},
		{"link in place", "rsgain tag", never, flags{"force": "true"}, []string{"link.mp3"}, contract.UsageInvalid, usage},
		{"unknown format", "rsgain tag", never, flags{"force": "true"}, []string{"noise.wma"}, client.CodeUnsupportedFormat, usage},
		{"cut file", "rsgain untag", never, flags{"force": "true"}, []string{"cut.flac"}, client.CodeInvalidAudio, usage},
		{"broken frame", "rsgain album tag", never, flags{"force": "true"}, []string{"song.mp3", "broken.flac"}, client.CodeInvalidAudio, usage},
		{"in place without force", "rsgain tag", never, flags{}, []string{"song.mp3"}, contract.ConfirmationRequired, usage},
		{"album without force", "rsgain album tag", never, flags{}, []string{"song.mp3", "ape.mp3"}, contract.ConfirmationRequired, usage},
		{"occupied output", "rsgain untag", never, flags{"output": "ape.mp3"}, []string{"tagged.mp3"}, contract.ConfirmationRequired, usage},
		{"same output", "rsgain tag", never, flags{"output": "./song.mp3", "force": "true"}, []string{"song.mp3"}, contract.UsageInvalid, usage},
		{"output link to the input", "rsgain tag", never, flags{"output": "link.mp3", "force": "true"}, []string{"song.mp3"}, contract.UsageInvalid, usage},
		{"output folder", "rsgain tag", never, flags{"output": "folder.mp3", "force": "true"}, []string{"song.mp3"}, contract.UsageInvalid, usage},
		{"empty output", "rsgain tag", never, flags{"output": ""}, []string{"song.mp3"}, contract.UsageInvalid, usage},
		{"other extension", "rsgain tag", never, flags{"output": "new.flac"}, []string{"song.mp3"}, contract.UsageInvalid, usage},
		{"same file twice", "rsgain album tag", never, flags{"force": "true"}, []string{"song.mp3", "hard.mp3"}, contract.UsageInvalid, usage},
		{"low target", "rsgain tag", never, flags{"loudness": "-31", "force": "true"}, []string{"song.mp3"}, contract.UsageInvalid, usage},
		{"high target", "rsgain album tag", never, flags{"loudness": "-4", "force": "true"}, []string{"song.mp3"}, contract.UsageInvalid, usage},
		{"text target", "rsgain tag", never, flags{"loudness": "loud"}, []string{"song.mp3"}, contract.UsageInvalid, usage},
		{"unreadable for rsgain", "rsgain tag", "echo 'Could not open input: Invalid data' >&2; exit 1", flags{"force": "true"}, []string{"song.mp3"}, client.CodeInvalidAudio, usage},
		{"no row", "rsgain tag", "printf '" + header + "'", flags{"force": "true"}, []string{"song.mp3"}, client.CodeInvalidAudio, usage},
		{"no output", "rsgain tag", ":", flags{"force": "true"}, []string{"song.mp3"}, client.CodeInvalidAudio, usage},
		{
			"silent album", "rsgain album tag",
			"for a; do :; done; printf '" + header + `%s\t-∞\t0.00\t0.000000\t-∞\tSample\tN\nAlbum\t-∞\tinf\t0.000000\t-∞\tSample\tN\n' "${a##*/}"`,
			flags{"force": "true"},
			[]string{"silent.flac"},
			client.CodeSilentAlbum, usage,
		},
		{"unknown failure", "rsgain tag", "echo odd >&2; exit 1", flags{"force": "true"}, []string{"song.mp3"}, contract.Runtime, contract.ExitRuntime},
		{"other table", "rsgain tag", "echo 'Filename Gain'", flags{"force": "true"}, []string{"song.mp3"}, contract.Runtime, contract.ExitRuntime},
		{"missing cell", "rsgain tag", "for a; do :; done; printf '" + header + `%s\t-34.13\t16.13\n' "${a##*/}"`, flags{"force": "true"}, []string{"song.mp3"}, contract.Runtime, contract.ExitRuntime},
		{"extra row", "rsgain tag", answer + "echo more", flags{"force": "true"}, []string{"song.mp3"}, contract.Runtime, contract.ExitRuntime},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, tc.body)
			dir := fixtures(t)
			setup(t, dir)
			providertest.Refuses(t, Provider, call(t, dir, tc.path, tc.flags, tc.files...), contract.Verdict{Lead: tc.want, Exit: tc.exit}, dir)
		})
	}
}

func setup(t *testing.T, dir string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Fatal("run this test as a user without root rights")
	}
	for _, err := range []error{
		os.Mkdir(dir+"/folder.mp3", 0o700),
		os.Symlink("song.mp3", dir+"/link.mp3"),
		os.Link(dir+"/song.mp3", dir+"/hard.mp3"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestScanRefusals(t *testing.T) {
	dir := fixtures(t)
	for _, tc := range []struct {
		name, path, body string
		files            []string
		want             contract.Code
		exit             contract.ExitCode
	}{
		{"cut file", "rsgain scan", answer, []string{"song.mp3", "cut.flac"}, client.CodeInvalidAudio, contract.ExitUsage},
		{"missing file", "rsgain album scan", answer, []string{"none.mp3"}, client.CodeFileNotFound, contract.ExitUsage},
		{"no album row", "rsgain album scan", strings.Replace(answer, "printf 'Album", "true 'Album", 1), []string{"song.mp3"}, contract.Runtime, contract.ExitRuntime},
		// rsgain does not name the unreadable file of a group. The answer must.
		{
			"one of two unreadable", "rsgain scan",
			`case "$*" in *ape.mp3*) echo 'Could not open codec: x' >&2; exit 1;; esac` + "\n" + answer,
			[]string{"song.mp3", "ape.mp3"},
			client.CodeInvalidAudio, contract.ExitUsage,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, tc.body)
			out := run(t, call(t, dir, tc.path, nil, tc.files...))
			if v := registry(t).Decide(out); v != (contract.Verdict{Lead: tc.want, Exit: tc.exit}) {
				t.Fatalf("got %+v", out)
			}
			if last := tc.files[len(tc.files)-1]; tc.want != contract.Runtime && !strings.Contains(out.Errors[0].Message, last) {
				t.Fatalf("the message does not name %s: %s", last, out.Errors[0].Message)
			}
		})
	}
}

// TestSameName passes two files with one name. rsgain leaves out the first one and exits 0.
func TestSameName(t *testing.T) {
	fake(t, `case "$*" in *a/dup.mp3*) shift 9; [ $# -gt 0 ] || exit 0; set -- custom -s s "$@";; esac`+"\n"+answer)
	dir := fixtures(t)
	for _, name := range []string{"a", "b"} {
		if err := os.Mkdir(dir+"/"+name, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dir+"/"+name+"/dup.mp3", read(t, dir+"/song.mp3"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out := run(t, call(t, dir, "rsgain scan", nil, "a/dup.mp3", "b/dup.mp3"))
	if len(out.Errors) != 1 || out.Errors[0].Code != client.CodeInvalidAudio || !strings.Contains(out.Errors[0].Message, "a/dup.mp3") {
		t.Fatalf("got %+v", out)
	}
}

func TestLockedFile(t *testing.T) {
	fake(t, answer)
	dir := fixtures(t)
	setup(t, dir)
	if err := os.Chmod(dir+"/song.mp3", 0); err != nil {
		t.Fatal(err)
	}
	want := contract.Verdict{Lead: client.CodePermissionDenied, Exit: contract.ExitUsage}
	for _, path := range []string{"rsgain tag", "rsgain untag", "rsgain album tag"} {
		providertest.Refuses(t, Provider, call(t, dir, path, flags{"force": "true"}, "song.mp3"), want)
	}
}

func TestMissingProgram(t *testing.T) {
	dir := fixtures(t)
	t.Setenv("PATH", t.TempDir())
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for path := range Provider.Handlers {
		c := call(t, dir, path, flags{"force": "true"}, "song.mp3")
		if strings.HasSuffix(path, "scan") {
			if v := registry(t).Decide(run(t, c)); v != want {
				t.Fatalf("%s: got %+v", path, v)
			}
			continue
		}
		providertest.Refuses(t, Provider, c, want, dir)
	}
}
