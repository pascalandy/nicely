package client

import (
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
)

func TestArguments(t *testing.T) {
	s := session{db: "./a.db", files: []string{"it's.csv"}, setup: []string{".mode csv"}, guarded: []string{"-c", "SELECT 1"}}
	settings := "SET autoinstall_known_extensions=false; SET autoload_known_extensions=false; SET temp_directory='/tmp/x'; SET allowed_paths=['./it''s.csv']"
	want := []string{"-no-init", "-batch", "-bail", "-no-agent", "-json", "-readonly", "./a.db", "-c", settings, "-c", ".mode csv", "-c", ".safe_mode", "-c", "SELECT 1"}
	if args := s.args("/tmp/x"); !reflect.DeepEqual(args, want) {
		t.Errorf("%q", args)
	}
	for _, s := range []session{{db: "a", write: true}, {db: Memory}} {
		if strings.Contains(strings.Join(s.args(""), " "), "-readonly") {
			t.Errorf("%+v is read-only", s)
		}
	}
}

func TestQuotes(t *testing.T) {
	for path, want := range map[string]string{"-a": "./-a", "s3://a": "./s3://a", ":memory:": "./:memory:", "/a/b": "/a/b"} {
		if got := local(path); got != want {
			t.Errorf("%s: %s", path, got)
		}
	}
	t.Chdir(t.TempDir())
	if err := errors.Join(os.MkdirAll("real/deep", 0o700), os.Symlink("real/deep", "link")); err != nil {
		t.Fatal(err)
	}
	if got := local("link/../a"); !strings.HasSuffix(got, "/real/a") && got != "./real/a" {
		t.Error(got)
	}
	if got := dot(".import", `a"b\c`, "x\ny"); got != `.import "a\"b\\c" "x\ny"` {
		t.Error(got)
	}
	if got := named(`a"b`) + text("a'b"); got != `"a""b"'a''b'` {
		t.Error(got)
	}
}

// TestPlain reads the text whole and byte by byte.
func TestPlain(t *testing.T) {
	for in, want := range map[string]string{
		`[NaN,-Infinity,Infinity,-1,null]`: `["NaN","-Infinity","Infinity",-1,null]`, `{"NaN":"NaN \"Infinity"}`: `{"NaN":"NaN \"Infinity"}`,
		`["a\\",NaN]`: `["a\\","NaN"]`, `Na`: `Na`,
	} {
		for _, r := range []io.Reader{newPlain(strings.NewReader(in)), iotest.OneByteReader(newPlain(strings.NewReader(in)))} {
			if got, err := io.ReadAll(r); err != nil || string(got) != want {
				t.Errorf("%s: %s %v", in, got, err)
			}
		}
	}
}

func TestDecode(t *testing.T) {
	var last map[string]any
	n, err := decode(strings.NewReader(`[{"a":9007199254740993,"b":[1],"c":null}]`), func(_ []string, row map[string]any) { last = row })
	if err != nil || n != 1 || len(last) != 3 {
		t.Errorf("%d %v %v", n, last, err)
	}
	if c, ok := last["a"].(interface{ String() string }); !ok || c.String() != "9007199254740993" {
		t.Errorf("%v", last["a"])
	}
	if n, err := decode(strings.NewReader("[]\n"), nil); n != 0 || err != nil {
		t.Errorf("%d %v", n, err)
	}
	for _, bad := range []string{``, `x`, `{"a":1}`, `[{"a":1,"a":2}]`, `[{"a":1}][{"b":1}]`, `[{"a":1}`, `[1]`} {
		if _, err := decode(strings.NewReader(bad), func([]string, map[string]any) {}); err == nil {
			t.Errorf("%s passes", bad)
		}
	}
}
