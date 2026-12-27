package client

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestWaveArchive(t *testing.T) {
	b := []byte("RIFF\x26\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x22\x56\x00\x00\x44\xac\x00\x00\x02\x00\x10\x00data\x02\x00\x00\x00\x01\x00")
	if !wave(b) || wave(b[:44]) {
		t.Fatal("bad PCM validation")
	}
	for _, i := range []int{4, 40, 44} {
		bad := bytes.Clone(b)
		bad[i] = 0
		if wave(bad) {
			t.Fatal(i)
		}
	}
	dir := t.TempDir()
	var paths []string
	for _, name := range []string{"speech_01.wav", "speech_02.wav"} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	data, err := archive(paths, true)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(z.File) != 2 {
		t.Fatal(err)
	}
	for i, f := range z.File {
		r, e := f.Open()
		if e != nil {
			t.Fatal(e)
		}
		raw, e := io.ReadAll(r)
		if r.Close() != nil || e != nil || f.Name != filepath.Base(paths[i]) || !bytes.Equal(raw, b) {
			t.Fatal(f.Name, e)
		}
	}
}

func TestBinary(t *testing.T) {
	dict := make([]byte, 1035)
	binary.LittleEndian.PutUint32(dict, 1024)
	binary.LittleEndian.PutUint32(dict[4:], 1035)
	copy(dict[8:], []byte{3, 1, 'a'})
	dict = append(dict, 6, 'a', 0, 9, 3, 1, 3, 35, 0, 7, 0)
	for _, job := range []string{"dictionary", "debug"} {
		if !validBinary(job, dict, nil) || validBinary(job, dict[:len(dict)-1], nil) {
			t.Fatal(job)
		}
	}
	dict[1038] = 0
	if validBinary("debug", dict, nil) {
		t.Fatal("no line number")
	}
	tunes := make([]byte, 272)
	src := map[string][]byte{"intonation": []byte("tune s1\ntune c1\ntune q1\ntune e1\n")}
	for i, name := range []string{"s1", "c1", "q1", "e1"} {
		copy(tunes[i*68:], name)
	}
	if !validBinary("intonations", tunes, src) || validBinary("intonations", tunes[:204], src) {
		t.Fatal("incomplete tunes")
	}
	for _, name := range []string{"phondata", "phonindex", "phontab", "phondata-manifest"} {
		if validTable(name, make([]byte, 600)) {
			t.Fatal(name)
		}
	}
}

func TestCompilerDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("en_extra", []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	_, err := runCompiler(dir, "--compile=en", func(...string) ([]byte, error) {
		if _, e := os.Stat("en_extra"); !os.IsNotExist(e) {
			t.Fatal(e)
		}
		return nil, ErrInput
	})
	if _, e := os.Stat("en_extra"); e != nil || !errors.Is(err, ErrInput) {
		t.Fatal(e, err)
	}
}

func TestDiagnostics(t *testing.T) {
	for _, s := range []string{"1: Bad phoneme [~] (U+7e) in: hello  ~~~~~", "Error: Compile error.", "\t0 entries\n", "\t0 rules, 0 groups (0)\n"} {
		if !badDiagnostic([]byte(s)) {
			t.Fatal(s)
		}
	}
	if badDiagnostic([]byte("10 entries\n20 rules, 1 groups\n")) {
		t.Fatal("valid dictionary")
	}
}

func TestInstalledVoices(t *testing.T) {
	probe := func(args ...string) ([]byte, error) {
		switch args[0] {
		case "--voices":
			return []byte("Pty Language Age/Gender VoiceName File\n2 en-gb --/M English gmw/en (en 2)\n"), nil
		case "--voices=variant":
			return []byte("Pty Language Age/Gender VoiceName File\n5 variant --/M Storm !v/Storm\n"), nil
		}
		return []byte("hello\n"), nil
	}
	for _, v := range []string{"en", "gmw/en", "en+Storm", "!v/Storm"} {
		if err := checkVoice(v, probe); err != nil {
			t.Fatal(v, err)
		}
	}
	for _, v := range []string{"en-xx", "en+bogus", "!v/unknown", "../gmw/en"} {
		if err := checkVoice(v, probe); !errors.Is(err, ErrInput) {
			t.Fatal(v, err)
		}
	}
}

func TestStandaloneSources(t *testing.T) {
	for name, src := range map[string]string{
		"en_list":    "hello h@loU $2\nthe D@ $u\n(in the) InD@\n/ sl'aS\n. d'0t\n",
		"en_rules":   ".replace\n 01 é e\n.L01 a e i o u\n.group a\n L01) a (L01 eI\n",
		"intonation": "tune s1\nheadenv fall 15\nhead 4 80 55 -8 -5\nheadextend 0 63 38 13 0\nnucleus fall 70 18 24 12\nnucleus0 fall 64 8\nendtune\ntune c1\nprehead 20 30\nendtune\ntune q1\nprehead 20 30\nendtune\ntune e1\nprehead 20 30\nendtune\n",
		"phonemes":   "phoneme p\nstp vls\nipa p\nendphoneme\nphonemetable en base\nphoneme p\nstp vcd\nendphoneme\n",
	} {
		if !validSource(name, src) {
			t.Fatal(name)
		}
	}
	for _, instruction := range []string{"include other", "vwl WAV(other)", "FMT (other)", "import_phoneme other", "VowelStart(other)", "VowelEnding(other)", "addWav(other)"} {
		if validSource("phonemes", "phoneme aa\nvwl\n"+instruction+"\nendphoneme\n") {
			t.Fatal(instruction)
		}
	}
}

func TestMultipleTables(t *testing.T) {
	b := make([]byte, 4+52+68)
	b[0], b[4], b[56], b[57] = 2, 1, 2, 1
	copy(b[8:], "base")
	copy(b[60:], "en")
	if !validTable("phontab", b) || validTable("phontab", b[:len(b)-1]) || validTable("phontab", b[:56]) {
		t.Fatal("table lengths")
	}
	b[0] = 1
	if validTable("phontab", b) {
		t.Fatal("trailing table")
	}
	if !validTable("phonindex", []byte{1, 72, 1, 0, 1, 0}) {
		t.Fatal("IPA index")
	}
}

func TestSpeechDestinations(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, verb := range []string{"save", "render", "split"} {
		for _, name := range []string{"en_list", "en_rules", "en_extra", "en_listx", "intonation", "phonemes"} {
			if err := validate(Request{Verb: verb, Text: "hello", Output: name}); err != nil {
				t.Fatal(verb, name, err)
			}
		}
	}
}
