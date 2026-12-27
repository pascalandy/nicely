package client

import (
	"errors"
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/platform"
)

func TestPrivatePublication(t *testing.T) {
	for _, phase := range []string{"control", "linked", "probe", "work", "companion"} {
		t.Run(phase, func(t *testing.T) {
			dir := t.TempDir()
			input := dir + "/in.mkv"
			output := dir + "/frame-02.png"
			companion := dir + "/frame-01.png"
			for _, file := range []string{input, output, companion} {
				if err := os.WriteFile(file, []byte("original"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if phase == "linked" {
				if err := os.Rename(output, dir+"/previous"); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink("previous", output); err != nil {
					t.Fatal(err)
				}
			}
			ctx, err := platform.PrepareOutputs(t.Context(), nil, dir)
			if err != nil {
				t.Fatal(err)
			}
			during := ":"
			switch phase {
			case "work":
				during = `echo competing > "` + output + `"`
			case "probe":
				if err := os.WriteFile(output, []byte("competing\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			case "companion":
				during = `echo competing > "` + companion + `"`
			}
			script := `#!/bin/sh
` + during + `
for out;do :;done
echo first > "${out%/*}/frame-01.png"
echo result > "${out%/*}/frame-02.png"
`
			bin := t.TempDir()
			if err := os.WriteFile(bin+"/ffmpeg", []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin)
			_, err = NewDirect().VideoFrames(ctx, VideoFramesReq{Input: input, Output: dir + "/frame-%02d.png"})
			want, second := "original", "original"
			if phase == "linked" {
				if st, e := os.Lstat(output); e != nil || st.Mode().Perm() != 0o600 {
					t.Errorf("private mode lost: %v %v", st, e)
				}
				if data, e := os.ReadFile(dir + "/previous"); e != nil || string(data) != "original" {
					t.Fatalf("link target: %q %v", data, e)
				}
			}
			if phase == "control" || phase == "linked" {
				if err != nil {
					t.Fatal(err)
				}
				want, second = "result\n", "first\n"
			} else {
				if !errors.Is(err, platform.ErrOutputChanged) {
					t.Fatalf("expected output conflict, got %v", err)
				}
				if phase == "companion" {
					second = "competing\n"
				} else {
					want = "competing\n"
				}
			}
			for path, expected := range map[string]string{output: want, companion: second} {
				if got, err := os.ReadFile(path); err != nil || string(got) != expected {
					t.Errorf("%s: %q, %v, want %q", path, got, err, expected)
				}
			}
		})
	}
}
