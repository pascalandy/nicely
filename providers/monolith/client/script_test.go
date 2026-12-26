package client

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCut(t *testing.T) {
	for text, want := range map[string]bool{
		"": true, " \n": true, "<p>a": false, "a < b": false, "text": false, "<!doctype html><title>a</title><p>b</p>\n": false,
		"<p>a</p": true, `<img src="a`: true, "<!-- a": true, "<!-- a -->": false, "<title>a": true, "<script>a()": true, "<style>p{}</style>": false,
		"<script>a('<p>')</script>": false, "<body><!-- <p>": true, "<!-- a ->": true, "<!-- a --!>": false, "<!-->": false, "<?xml version='1.0'?><p>": false,
		"<!DOCTYPE htm": true, "<!DOCTYPE html": true, "<!DOCTYPE html>": false,
		"<textarea><p>": true, "<br/>": false,
	} {
		if got := cut([]byte(text)); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}

func TestBrokenScript(t *testing.T) {
	dir := t.TempDir()
	for name, tc := range map[string]struct {
		file, page string
		want       bool
	}{
		"end":        {"var a=\"</script>\";\r\n", "<script>var a=\"</script>\";\n</script>", true},
		"second":     {`a="</scriptable>";b="</script>"`, `<script>a="</scriptable>";b="</script>"</script>`, true},
		"start":      {" \n</script><p>x</p>", "<script> \n</script><p>x</p></script>", true},
		"empty":      {"data", "<script></script>", false},
		"other name": {`a="</scripts>"`, `<script>a="</scripts>"</script>`, false},
		"in comment": {"<!-- <script> </script> -->\nb='</script>'", "<script><!-- <script> </script> -->\nb='</script>'</script>", true},
		"open":       {"a()<!-- <script>", "<script>a()<!-- <script></script></head><body></body></html>", true},
		"open, then a comment": {
			"a('<!-- <script>')", "<html><head><script>a('<!-- <script>')</script></head><body><!-- b --><script>c()</script></body></html>", true,
		},
		"open, then an end": {"a('<!-- <script>')\n", "<script>a('<!-- <script>')\n</script><script>b('-->')</script>", true},
		"open in a frame":   {"a('<!-- <script>')", `<iframe srcdoc="<script>a('<!-- <script>')</script><p>b</p>"></iframe></html>`, true},
		"safe, then a cut":  {"a('<!--')", "<html><head><script>a('<!--')</script></head><body><p>b", false},
		"no end":            {"var a=1", "<script>var a=1</script>", false},
		"image":             {"data </script> data", `<img src="data:,x"><script>var a=1</script>`, false},
		"frame":             {"<p>a</p><script>b()</script>", `<iframe src="data:text/html,<p>a</p><script>b()</script>"></iframe>`, false},
		"in a frame":        {"c('</script>')", `<iframe srcdoc="<script>c('</script>')</script>"></iframe>`, true},
		"accent":            {"d('\xe9 </script>')", "<script>d('&#65533; </script>')</script>", true},
		"arrow":             {"d('\u2192'); e('<!-- <script>')", "<script>d('&#8594;'); e('<!-- <script>')\n</script><p>f</p>", true},
		"less than":         {"a='<!--'; i<10; b='<script>'", "<script>a='<!--'; i<10; b='<script>'</script></head><body></body></html>", true},
		// The second byte of these characters is an ASCII sign: the ideographs of Shift_JIS, Big5, and GBK.
		"Shift_JIS":        {"a='\u30fc\u8868'; b='</script>'", "<meta charset=shift_jis><script>a='\x81[\x95\\'; b='</script>'</script>", true},
		"Big5":             {"a='\u529f'; b='<!-- <script>'", "<meta http-equiv=a content='text/html; charset=big5'><script>a='\xa5\\'; b='<!-- <script>'</script>", true},
		"GBK frame":        {"a='\u4e0f'; b='</script>'", `<meta charset="gbk"><iframe srcdoc="<script>a='` + "\x81D" + `'; b='</script>'</script>"></iframe>`, true},
		"Shift_JIS, whole": {"a='\u30fc\u8868'", "<meta charset=shift_jis><script>a='\x81[\x95\\'</script>", false},
		"yen":              {"a='\u00a5100\u203e'; b='</script>'", "<meta charset=shift_jis><script>a='\\100~'; b='</script>'</script>", true},
		"yen, open":        {"a='\u00a5100'; b='<!-- <script>'", "<meta charset=euc-jp><script>a='\\100'; b='<!-- <script>'</script>", true},
		"yen, whole":       {"a='\u00a5100'", "<meta charset=shift_jis><script>a='\\100'</script>", false},
		"fallback":         {"a('<!-- <script>')", "<script>// none\na('<!-- <script>')</script>", true},
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(tc.file), 0o600); err != nil {
			t.Fatal(err)
		}
		var c Contents
		var err error
		if c.suspects, err = suspects(map[string]bool{path: true}); err != nil {
			t.Fatal(err)
		}
		if c.page([]byte(tc.page), nil); (c.broken != "") != tc.want {
			t.Errorf("%s: %q", name, c.broken)
		}
	}
}

func TestWhole(t *testing.T) {
	for text, want := range map[string]bool{
		"": true, "a()": true, "a='<!--'": true, "a='</scripts>'": true, "a='</script'": true, "a='<\\/script>'": true, "a='<script>'": true,
		"<!-- <script> -->": true, "<!-- <script> </script> -->": true, "<!--><script>": true, "<!---><script>": true, "<!-- <scripts>": true,
		"a='</script>'": false, "a='</SCRIPT >'": false, "</script/>": false, "<!-- <script>": false, "<!-- <SCRIPT\n": false, "<!--<!--<script ": false,
		"a='<!--'; i<10; b='<script>'": false, "<!-- </script>": false, "<!-- <script> --> </script>": false, "<!-- <script> </script> </script>": false,
	} {
		if got := whole([]byte(text)); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}

func TestOutsideLink(t *testing.T) {
	root := t.TempDir()
	site := filepath.Join(root, "site")
	if err := os.Mkdir(site, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(root, "private"), filepath.Join(site, "a.png")} {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for link, target := range map[string]string{"out.png": "../private", "in.png": "a.png"} {
		if err := os.Symlink(target, filepath.Join(site, link)); err != nil {
			t.Fatal(err)
		}
	}
	log := runLog{folder: site, files: map[string]bool{site + "/out.png": true, site + "/in.png": true, site + "/a.png": true}}
	if got := log.outside(); got != 1 {
		t.Errorf("%d files outside", got)
	}
}
