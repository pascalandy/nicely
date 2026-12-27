package client

import (
	"errors"
	"strings"
	"testing"
)

const sample = `{"model":{"multilingual":true},"params":{"translate":false},"result":{"language":"fr"},"transcription":[{"timestamps":{"from":"00:00:00,000","to":"00:00:01,000"},"offsets":{"from":0,"to":1000},"text":" Salut"}]}`

func TestFormats(t *testing.T) {
	raw := []byte(sample)
	d, err := decode(raw, "text")
	if err != nil {
		t.Fatal(err)
	}
	for ext, value := range map[string]string{
		"txt": "Salut\n", "json": sample,
		"srt": "1\n00:00:00,000 --> 00:00:01,000\n Salut\n\n",
		"vtt": "WEBVTT\n\n00:00:00.000 --> 00:00:01.000\n Salut\n\n",
		"lrc": "[by:whisper.cpp]\n[00:00.00] Salut\n",
		"csv": "start,end,text\n0,1000,\" Salut\"\n",
	} {
		if err := d.verify(ext, []byte(value), raw); err != nil {
			t.Errorf("%s: %v", ext, err)
		}
		for _, bad := range []string{value[:len(value)-1], value + "junk", strings.Replace(value, "Salut", "Sal", 1)} {
			if d.verify(ext, []byte(bad), raw) == nil {
				t.Errorf("%s accepted %q", ext, bad)
			}
		}
	}
}

func TestDecode(t *testing.T) {
	for _, bad := range []string{"{}", sample[:len(sample)-1], strings.Replace(sample, "1000", "20", 1), strings.Replace(sample, "fr", "?", 1)} {
		if _, err := decode([]byte(bad), "json"); err == nil {
			t.Fatal(bad)
		}
	}
	for _, job := range []string{"detect", "translate"} {
		if _, err := decode([]byte(strings.Replace(sample, "true", "false", 1)), job); !errors.Is(err, ErrInput) {
			t.Fatal(job, err)
		}
	}
}
