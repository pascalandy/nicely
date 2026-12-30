package client

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func file(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

var none = Options{NoAudio: true, NoCSS: true, NoFrames: true, NoFonts: true, NoImages: true, NoJS: true, NoVideo: true}

// Each real page passes whole. Each cut of it, other text after it, and another policy fail.
func TestVerify(t *testing.T) {
	for name, options := range map[string]Options{"page": {}, "bare": none, "isolated": {Isolate: true}} {
		raw, r := file(t, name+".real"), Request{Options: options}
		if _, err := r.verify(raw, nil, runLog{}); err != nil {
			t.Fatal(name, err)
		}
		for n := range raw {
			if _, err := r.verify(raw[:n], []byte("<p>"), runLog{}); err == nil {
				t.Fatalf("%s: a cut at byte %d of %d passes", name, n, len(raw))
			}
		}
		if _, err := r.verify(append(raw, "junk\n"...), nil, runLog{}); err == nil {
			t.Errorf("%s: other text after the page passes", name)
		}
		r.NoCSS = !r.NoCSS
		if _, err := r.verify(raw, nil, runLog{}); err == nil {
			t.Errorf("%s: another policy passes", name)
		}
	}
}

func TestVerifyUnwrapAndBase(t *testing.T) {
	const head = "<!-- Saved from local source at 2026-01-01T00:00:00Z using monolith v2.10.1 -->\n"
	iframeNS := `<html><head></head><body><!--noscript--><p>top</p><!--/noscript--><iframe src="data:text/html;base64,PGh0bWw+PGJvZHk+PG5vc2NyaXB0PjxwPmluPC9wPjwvbm9zY3JpcHQ+PC9ib2R5PjwvaHRtbD4="></iframe><iframe srcdoc="&lt;noscript&gt;&lt;p&gt;in&lt;/p&gt;&lt;/noscript&gt;"></iframe></body></html>` + "\n"
	if got, err := (Request{Options: Options{UnwrapNoscript: true}}).verify([]byte(head+iframeNS), nil, runLog{}); err != nil || got.UnwrappedNoscripts != 1 {
		t.Fatalf("iframe noscript should pass with UnwrappedNoscripts=1: got=%+v err=%v", got, err)
	}
	topNS := `<html><body><noscript><p>still wrapped</p></noscript></body></html>` + "\n"
	if got, err := (Request{}).verify([]byte(head+topNS), nil, runLog{}); err != nil || got.UnwrappedNoscripts != 0 {
		t.Fatalf("wrapped noscript without flag should report UnwrappedNoscripts=0: got=%+v err=%v", got, err)
	}
	if _, err := (Request{Options: Options{UnwrapNoscript: true}}).verify([]byte(head+topNS), nil, runLog{}); err == nil {
		t.Error("top-level noscript passed with UnwrapNoscript")
	}
	baseReq := Request{Options: Options{BaseDir: "/tmp/a b#c"}}
	goodBase := `<html><head><base href="file:///tmp/a%20b%23c/"></head><body><p>ok</p></body></html>` + "\n"
	if _, err := baseReq.verify([]byte(head+goodBase), nil, runLog{}); err != nil {
		t.Fatalf("matching base href failed: %v", err)
	}
	for name, body := range map[string]string{
		"missing base": `<html><head></head><body><p>ok</p></body></html>` + "\n",
		"wrong base":   `<html><head><base href="file:///tmp/other/"></head><body><p>ok</p></body></html>` + "\n",
		"frame base":   `<html><body><iframe srcdoc="&lt;base href=&quot;file:///tmp/a%20b%23c/&quot;&gt;"></iframe></body></html>` + "\n",
	} {
		if _, err := baseReq.verify([]byte(head+body), nil, runLog{}); err == nil {
			t.Errorf("%s passed with BaseDir", name)
		}
	}
}

func TestArguments(t *testing.T) {
	const start = "--domain=blocked.invalid --output=-"
	for want, options := range map[string]Options{
		start:                {AllowMissing: true},
		start + " --isolate": {Isolate: true},
		start + " --unwrap-noscript --base-url file:///tmp/a%20b%23c/":                       {UnwrapNoscript: true, BaseDir: "/tmp/a b#c"},
		start + " --no-audio --no-css --no-frames --no-fonts --no-images --no-js --no-video": none,
	} {
		if got := strings.Join(options.args(), " "); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
	for path, want := range map[string]string{"-a.html": "./-a.html", "http:/a.html": "./http:/a.html", "/tmp/a.html": "/tmp/a.html", "b/../a.html": "./b/../a.html"} {
		if got := local(path); got != want {
			t.Errorf("%s: %s", path, got)
		}
	}
}

func TestContents(t *testing.T) {
	const png = "data:image/png;base64,AAAA"
	for text, want := range map[string]Contents{
		`<img src="` + png + `" srcset="` + png + ` 1x, https://example.com/a.png 2x, b.png">`:                  {Images: 2, Remote: 1, Left: 1},
		`<img src="` + emptyImage + `rest"><img src=""><use href="#a"/><img>`:                                   {},
		`<link rel="shortcut icon" href="` + png + `"><body background="` + png + `">`:                          {Images: 2},
		`<link rel="stylesheet" href="data:text/css;base64,aDF7fQ=="><style>a{}</style><style></style>`:         {Styles: 2},
		`<link rel="canonical" href="file:///a"><a href="FILE:///b">b</a><form action="file:///c"></form>`:      {LocalLinks: 3},
		`<script src="data:text/plain,a"></script><script>a("<img src='b.png'>")</script><script></script>`:     {Scripts: 2},
		`<audio><source src="data:audio/mpeg,a"></audio><video><source src="data:video/mp4,a"></video>`:         {Audio: 1, Videos: 1},
		`<video src="data:video/mp4,a" poster="` + png + `"><track src="a.vtt"></video>`:                        {Videos: 1, Images: 1, Left: 1},
		`<iframe src="data:text/html;base64,PGltZyBzcmM9ImEucG5nIj4="></iframe><iframe src=""></iframe>`:        {Frames: 1, Left: 1},
		`<iframe srcdoc="&lt;img src=a.png&gt;"></iframe><noscript><img src="b.png"></noscript>`:                {Frames: 1, Left: 2},
		`<object data="//example.com/a"></object><embed src="mailto:a"><input type="IMAGE" src="a.png">`:        {Remote: 1, Left: 1},
		`<svg><image xlink:href="` + png + `"/></svg><template><img src="a.png"></template>`:                    {Images: 1, Left: 1},
		`<p style="background:url(&quot;` + png + `&quot;)">&#65533;�</p>`:                                      {Images: 1, Replaced: 2},
		`<style>/* url("a.png") */ @namespace url(http://www.w3.org/); a{content:"url(b.png)"}</style>`:         {Styles: 1},
		`<style>@import "https://example.com/a.css";@import url("data:text/css,b");</style>`:                    {Styles: 2, Remote: 1},
		`<style>@font-face{src:url("data:;base64,AA==")} a{src:url("` + png + `");b:url(#c)}</style>`:           {Styles: 1, Fonts: 1, Images: 1},
		`<!--noscript--><p>Fallback</p><img src="` + png + `"><!--/noscript-->`:                                 {Images: 1, UnwrappedNoscripts: 1},
		`<!--/noscript--><!--noscript--><iframe srcdoc="&lt;!--noscript--&gt;&lt;!--/noscript--&gt;"></iframe>`: {Frames: 1},
	} {
		var got Contents
		got.page([]byte(text), nil)
		got = Contents{
			Images: got.Images, Styles: got.Styles, Scripts: got.Scripts, Fonts: got.Fonts, Frames: got.Frames, Audio: got.Audio, Videos: got.Videos,
			Remote: got.Remote, Left: got.Left, LocalLinks: got.LocalLinks, Replaced: got.Replaced, UnwrappedNoscripts: got.UnwrappedNoscripts,
		}
		if !same(got, want) {
			t.Errorf("%s\ngot  %+v\nwant %+v", text, got, want)
		}
	}
	var c Contents
	c.page([]byte(`<use href="file:///gone.svg#a">`), map[string]bool{"file:///gone.svg": true})
	if c.Left != 0 {
		t.Error("a missing file counts twice")
	}
}

func same(a, b Contents) bool {
	list := func(c Contents) [12]int {
		return [12]int{c.Images, c.Styles, c.Scripts, c.Fonts, c.Frames, c.Audio, c.Videos, c.Remote, c.Left, c.LocalLinks, c.Replaced, c.UnwrappedNoscripts}
	}
	return list(a) == list(b)
}

// The real monolith 2.10.1 emptied each lost rule, and kept each other one.
func TestDroppedRules(t *testing.T) {
	const font = `@font-face{font-family:"F}";src:url("a")}`
	for rest, want := range map[string]bool{
		" *{color:red}": true, "/* a{} */ [b]{color:red}": true, " :not(.a){color:red}": true, " > *{}": true,
		"": false, " a{}": false, " .a{}": false, " #a{}": false, " :root{}": false, "} *{}": false, "@media print{*{}}": false, " ::before{}": false,
	} {
		if got := dropsRule("*{} " + font + rest); got != want {
			t.Errorf("%q: %v", rest, got)
		}
	}
}

func TestStderr(t *testing.T) {
	const main = "file:///a.html\nfile:///b%20c.png\n\nthread 'main' (12) "
	for text, want := range map[string]string{
		main + "has overflowed its stack\nfatal runtime error: stack overflow, aborting\n":                       "loop",
		main + "panicked at src/core.rs:605:52:\ncalled `Result::unwrap()` on an `Err` value: ()\n":              "host",
		main + "panicked at src/core.rs:648:69:\ncalled `Option::unwrap()` on a `None` value\n":                  "address",
		main + "panicked at src/core.rs:616:57:\nunable to read file: Os { code: 13, kind: PermissionDenied }\n": "/b c.png",
		main + "panicked at src/main.rs:294:39:\ncould not write output: Os { code: 28 }\n":                      "",
		"Error: could not retrieve target document\n":                                                            "",
		"": "",
	} {
		err := mapStderr("a.html", []byte(text))
		var page *PageError
		var asset *UnreadableError
		got := ""
		if errors.As(err, &page) {
			got = page.Cause
		} else if errors.As(err, &asset) {
			got = asset.Path
		}
		if got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

func TestLog(t *testing.T) {
	log := readLog([]byte("file:///w/a.html\nfile:///w/b%20c.png\nfile:///w/b%20c.png\nfile:///web/d.js\nfile:///w/e.svg#f (file not found)\nfile:///w/ (is a directory)\nhttp://example.com/ (error)\n"))
	if log.folder != "/w" || len(log.files) != 2 || !log.files["/w/b c.png"] || len(log.missing) != 2 || !log.missing["file:///w/e.svg"] || log.outside() != 1 {
		t.Errorf("%+v", log)
	}
	if first := log.firstMissing("other"); first != "/w/" {
		t.Error(first)
	}
}
