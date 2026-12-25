package client

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArguments(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{"in.html", "-s.css", "file:a", "b.PDF"} {
		if err := os.WriteFile(name, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		request Request
		want    string
	}{
		{Request{}, ""},
		{
			Request{Stylesheets: []string{"-s.css", "in.html"}, Attachments: []string{"file:a"}, Variant: "pdf/a-3b", Forms: true, Tags: true},
			" --stylesheet=./-s.css --stylesheet=./in.html --attachment=./file:a --pdf-variant=pdf/a-3b --pdf-forms --pdf-tags",
		},
		{Request{Attachments: []string{"b.PDF"}, Variant: "pdf/a-2u"}, " --attachment=./b.PDF --pdf-variant=pdf/a-2u"},
		{Request{Attachments: []string{"file:a"}, Variant: "pdf/a-2u"}, "attachment"},
		{Request{Attachments: []string{"b.PDF"}, Variant: "pdf/a-1a"}, "attachment"},
		{Request{Variant: "debug"}, "variant"},
	} {
		tc.request.Input, tc.request.Output = "in.html", "x.pdf"
		p, err := tc.request.prepare()
		got := strings.TrimPrefix(strings.Join(p.args, " "), "--allowed-protocols=file,data --encoding=utf-8")
		var refused *InvalidError
		if errors.As(err, &refused) {
			got = refused.Hint
		} else if err != nil {
			t.Fatal(err)
		}
		if got != tc.want {
			t.Errorf("got  %s\nwant %s", got, tc.want)
		}
	}
}

func TestLocalPaths(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	if err := os.MkdirAll("real/deep", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"-a.html": "./-a.html", "http:/a": "./http:/a", "/tmp/a": "/tmp/a", "a..b": "./a..b",
		"link/../a": "./real/a", dir + "/link/../a": dir + "/real/a", "none/../a": "./none/../a",
	} {
		if got := local(path); got != want {
			t.Errorf("%s: %s, want %s", path, got, want)
		}
	}
}
