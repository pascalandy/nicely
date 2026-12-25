package client

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerify(t *testing.T) {
	for name, tc := range map[string]struct {
		format format
		text   string
		want   error
	}{
		"text":           {reportFormats["text"], "General\nFormat : AVI\n\n\n", nil},
		"cut text":       {reportFormats["text"], "General\nFormat : AVI\n\n", errShape},
		"xml":            {reportFormats["ebucore"], xmlStart + "<e:ebuCoreMain xmlns:e=\"x\"><a/></e:ebuCoreMain>\n\n", nil},
		"other root":     {reportFormats["pbcore"], xmlStart + "<MediaInfo><a/></MediaInfo>\n\n", errShape},
		"cut xml":        {reportFormats["xml"], xmlStart + "<MediaInfo><a/>\n\n", errShape},
		"empty xml":      {reportFormats["niso"], xmlStart + "<m:mix xmlns:m=\"x\"/>\n\n", errEmpty},
		"empty trace":    {traceFormats["xml"], xmlStart + "<MediaTrace><creatingLibrary/><media></media></MediaTrace>\n\n", errEmpty},
		"json":           {reportFormats["ebucore-json"], "{\n\t\"ebucore:ebuCoreMain\": [1]}\n\n", nil},
		"cut json":       {reportFormats["json"], "{\n\"creatingLibrary\":{}\n\n", errShape},
		"other json":     {reportFormats["ebucore-plus"], "{\n\"creatingLibrary\":{}}\n\n", errShape},
		"no text at all": {traceFormats["text"], "\n", errEmpty},
	} {
		if err := tc.format.verify(strings.NewReader(tc.text)); !errors.Is(err, tc.want) || tc.want == nil && err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestMedia(t *testing.T) {
	m, err := parseMedia([]byte(`{"media":{"track":[{"@type":"General","Format":"Wave","FileSize":"600","Duration":"0.0354",
		"extra":{"IsTruncated":"Yes","ConformanceErrors":[{"RIFF":[{"a":"x"}],"WAVE":[{"a":"y","data":[{"a":"z"}]}]}]}},{"@type":"Audio"}]}}`))
	if err != nil || !m.Truncated || m.ConformanceErrors != 3 || m.DurationMS != 35 || m.FileSize != 600 || m.Counts["Audio"] != 1 || m.Fields != 4 {
		t.Errorf("%+v %v", m, err)
	}
	for _, size := range []string{`"-1"`, `"x"`, `7`, `"1e40"`} {
		if _, err := parseMedia([]byte(`{"media":{"track":[{"@type":"General","FileSize":` + size + `}]}}`)); !errors.Is(err, errShape) {
			t.Errorf("%s: %v", size, err)
		}
	}
}

func TestBlockedReferences(t *testing.T) {
	line := "E: http://a/b, Unsupported proxy scheme for 'blocked://x'\n"
	if n := blockedReferences([]byte(line + line)); n != 2 {
		t.Error(n)
	}
}

// TestReferences puts an address across two reads, and near the end of a file with a hole.
func TestReferences(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a")
	for _, tc := range []struct {
		at   int64
		text string
		want bool
	}{
		{1<<20 - 3, "mmst://h", true},
		{1<<20 - 3, "http://h", false},
		{3 * referenceWindow, "mms://h", true},
	} {
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.WriteAt([]byte(tc.text), tc.at)
		if err := errors.Join(err, f.Close()); err != nil {
			t.Fatal(err)
		}
		var remote *RemoteError
		if err := checkReferences(path); errors.As(err, &remote) != tc.want {
			t.Errorf("%s at %d: %v", tc.text, tc.at, err)
		}
	}
}
