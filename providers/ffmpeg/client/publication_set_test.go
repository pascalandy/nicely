package client

import (
	"errors"
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/platform"
)

func TestReportConflict(t *testing.T) {
	dir := t.TempDir()
	for _, path := range []string{"in.wav", "out.wav", "report.log"} {
		if err := os.WriteFile(dir+"/"+path, []byte("original"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	script := `#!/bin/sh
for out;do :;done
echo result > "$out"
echo conflict > "` + dir + `/report.log"
`
	if err := os.WriteFile(dir+"/ffmpeg", []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	_, err := NewDirect().Remux(t.Context(), RemuxReq{Input: dir + "/in.wav", Output: dir + "/out.wav", Common: CommonOpts{ReportFile: dir + "/report.log"}})
	if !errors.Is(err, platform.ErrOutputChanged) {
		t.Fatal(err)
	}
	if b, e := os.ReadFile(dir + "/out.wav"); e != nil || string(b) != "original" {
		t.Fatalf("primary changed: %q %v", b, e)
	}
}

func TestGeneratedAttachment(t *testing.T) {
	for _, name := range []string{"in.mkv", "private.txt"} {
		t.Run(name, func(t *testing.T) {
			d := t.TempDir()
			for _, path := range []string{"in.mkv", "private.txt"} {
				if err := os.WriteFile(d+"/"+path, []byte("original"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			bin := t.TempDir()
			if err := os.WriteFile(bin+"/ffmpeg", []byte("#!/bin/sh\necho payload > "+name+"\n/bin/chmod 0644 "+name+"\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin)
			_, err := NewDirect().AttachmentExtractAll(t.Context(), AttachmentExtractAllReq{Input: d + "/in.mkv", OutputDir: d})
			if (err != nil) != (name == "in.mkv") {
				t.Errorf("extract: %v", err)
			}
			if b, e := os.ReadFile(d + "/in.mkv"); e != nil || string(b) != "original" {
				t.Fatalf("input lost: %q %v", b, e)
			}
			if i, e := os.Stat(d + "/private.txt"); e != nil || i.Mode().Perm() != 0o600 {
				t.Fatalf("mode: %v %v", i, e)
			}
		})
	}
}
