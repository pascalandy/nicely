package client

import (
	"bytes"
	"testing"
)

func TestInlineBodyAndVersion(t *testing.T) {
	script := []byte("# /// script\n# dependencies = []\n# ///\nraise RuntimeError('never run')\n")
	p := Plan{source: script, input: "script.py", value: "demo==1.2"}
	changed := bytes.Replace(script, []byte("[]"), []byte(`["demo==1.2"]`), 1)
	if !p.edited("uv inline add", changed) || p.edited("uv inline add", changed[:len(changed)-1]) {
		t.Fatal("script body was not protected")
	}
	if decode("version", []byte(`{"package_name":"sample","version":"1.2.3"}`), "") != "1.2.3" {
		t.Fatal("version missing")
	}
}

func TestNoEmptySuccess(t *testing.T) {
	for job := range commands {
		if decode(job, nil, "") != nil {
			t.Errorf("%s: empty output succeeded", job)
		}
	}
	if decode("tool-list", nil, "No tools installed\n") == nil {
		t.Fatal("documented empty list rejected")
	}
}

func TestNoEmbeddedFilename(t *testing.T) {
	p := Plan{}
	if p.valid("uv script", []byte("# /// script\n# requires-python = \">=3.12\"\n# dependencies = []\n# ///\nprint(\"injected\")\n    main()\n")) {
		t.Fatal("unexpected script body accepted")
	}
}
