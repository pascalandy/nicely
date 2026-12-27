package client

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
)

func produce(r Request, run execute) ([]byte, error) {
	dir, err := os.MkdirTemp("", "speech-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if sources[r.Verb] != nil {
		return compile(dir, r.Verb, run)
	}
	path := filepath.Join(dir, "speech.wav")
	if _, err = run(speechArgs(r, path)...); err != nil {
		return nil, err
	}
	if r.Verb == "split" {
		files, e := filepath.Glob(filepath.Join(dir, "speech_*.wav"))
		if e != nil || len(files) == 0 {
			return nil, errOutput
		}
		return archive(files, true)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if r.Verb == "save" {
		if !validText(raw, "save") {
			return nil, errOutput
		}
	} else if !wave(raw) {
		return nil, errOutput
	}
	return raw, nil
}

func wave(b []byte) bool {
	le := binary.LittleEndian
	return len(b) > 44 && len(b)%2 == 0 && string(b[:4]) == "RIFF" && int(le.Uint32(b[4:])) == len(b)-8 &&
		string(b[8:16]) == "WAVEfmt " && le.Uint32(b[16:]) == 16 && le.Uint16(b[20:]) == 1 && le.Uint16(b[22:]) == 1 &&
		le.Uint32(b[24:]) > 0 && le.Uint32(b[28:]) == 2*le.Uint32(b[24:]) && le.Uint16(b[32:]) == 2 &&
		le.Uint16(b[34:]) == 16 && string(b[36:40]) == "data" && int(le.Uint32(b[40:])) == len(b)-44 && len(bytes.Trim(b[44:], "\x00")) > 0
}

func archive(paths []string, audio bool) ([]byte, error) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, path := range paths {
		b, err := os.ReadFile(path)
		if err != nil || (!audio && !validTable(filepath.Base(path), b)) || (audio && !wave(b)) {
			return nil, errOutput
		}
		w, err := z.Create(filepath.Base(path))
		if err != nil {
			return nil, err
		}
		if _, err = w.Write(b); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func compile(dir, verb string, run execute) ([]byte, error) {
	inputs, err := readSources(verb)
	if err != nil {
		return nil, err
	}
	data := filepath.Join(dir, "espeak-ng-data")
	if err := os.Mkdir(data, 0o700); err != nil {
		return nil, err
	}
	src := filepath.Join(dir, "phsource")
	flag := "--compile-intonations"
	name := "intonations"
	if verb == "dictionary" || verb == "debug" {
		if err := languageData(data, run); err != nil {
			return nil, err
		}
		for file, b := range inputs {
			if err := os.WriteFile(filepath.Join(dir, file), b, 0o600); err != nil {
				return nil, err
			}
		}
		name = "en_dict"
		flag = "--compile=en"
		if verb == "debug" {
			flag = "--compile-debug=en"
		}
	} else {
		if err := os.Mkdir(src, 0o700); err != nil {
			return nil, err
		}
		input := sources[verb][0]
		if err := os.WriteFile(filepath.Join(src, input), inputs[input], 0o600); err != nil {
			return nil, err
		}
		if verb == "tables" {
			flag = "--compile-phonemes=" + src
		}
	}
	if _, err := runCompiler(dir, flag, run); err != nil {
		return nil, err
	}
	if verb == "tables" {
		paths := []string{}
		for _, file := range []string{"phondata", "phondata-manifest", "phonindex", "phontab"} {
			paths = append(paths, filepath.Join(data, file))
		}
		return archive(paths, false)
	}
	b, err := os.ReadFile(filepath.Join(data, name))
	if err != nil || !validBinary(verb, b, inputs) {
		return nil, errOutput
	}
	return b, nil
}

// Seed only read dependencies. A preexisting dictionary could mask a failed build.
func languageData(dst string, run execute) error {
	version, err := run("--version")
	if err != nil {
		return err
	}
	_, dir, ok := strings.Cut(string(version), "Data at: ")
	dir = strings.TrimSpace(dir)
	if !ok || !filepath.IsAbs(dir) {
		return errOutput
	}
	for _, name := range []string{"phondata", "phonindex", "phontab", "intonations"} {
		if err = copyFile(filepath.Join(dir, name), filepath.Join(dst, name)); err != nil {
			return err
		}
	}
	return os.CopyFS(filepath.Join(dst, "lang"), os.DirFS(filepath.Join(dir, "lang")))
}

func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o600)
}

// wrap.Exec inherits the provider process directory. Restore by descriptor
// even if the caller's directory is renamed while the compiler is running.
func runCompiler(dir, flag string, run execute) (b []byte, err error) {
	cwd, err := os.Open(".")
	if err != nil {
		return nil, err
	}
	defer func() { _ = cwd.Close() }()
	if err = os.Chdir(dir); err != nil {
		return nil, err
	}
	defer func() {
		if restore := cwd.Chdir(); restore != nil {
			err = restore
		}
	}()
	return run("--path="+dir, flag)
}

func validBinary(verb string, b []byte, inputs map[string][]byte) bool {
	if verb == "intonations" {
		names := map[string]bool{}
		if len(b) == 0 || len(b)%68 != 0 {
			return false
		}
		for len(b) > 0 {
			name, _, ok := bytes.Cut(b[:12], []byte{0})
			if !ok || len(name) == 0 || names[string(name)] || !bytes.Contains(inputs["intonation"], name) {
				return false
			}
			names[string(name)] = true
			b = b[68:]
		}
		return names["s1"] && names["c1"] && names["q1"] && names["e1"]
	}
	if len(b) < 1035 || binary.LittleEndian.Uint32(b) != 1024 {
		return false
	}
	offset := int(binary.LittleEndian.Uint32(b[4:]))
	if offset <= 1032 || offset >= len(b)-3 || b[offset] != 6 || !bytes.HasSuffix(b, []byte{7, 0}) {
		return false
	}
	// Each hash bucket ends in zero. A nonzero byte starts a length-prefixed entry.
	entries, buckets := 0, 0
	for pos := 8; pos < offset; {
		size := int(b[pos])
		if size == 0 {
			buckets++
			pos++
			continue
		}
		if size < 3 || pos+size > offset {
			return false
		}
		entries++
		pos += size
	}
	return buckets == 1024 && entries > 0 && bytes.IndexByte(b[offset:], 3) >= 0 && (verb != "debug" || bytes.IndexByte(b[offset:], 9) >= 0)
}

func validTable(name string, b []byte) bool {
	switch name {
	case "phondata":
		return len(b) >= 8 && binary.LittleEndian.Uint32(b) == 0x14801 && binary.LittleEndian.Uint32(b[4:]) == 22050
	case "phonindex":
		return len(b) >= 4 && len(b)%2 == 0 && binary.LittleEndian.Uint32(b) == 0x14801
	case "phondata-manifest":
		return bytes.HasPrefix(b, []byte("# This file lists"))
	case "phontab":
		if len(b) < 40 || string(b[8:13]) != "base\x00" {
			return false
		}
		count := binary.LittleEndian.Uint32(b)
		b = b[4:]
		// A table has a four-byte header, a 32-byte name and 16-byte records.
		for i := range count {
			if len(b) < 36 || b[0] == 0 || uint32(b[1]) > i || b[4] == 0 || bytes.IndexByte(b[4:36], 0) < 0 {
				return false
			}
			size := 36 + 16*int(b[0])
			if size > len(b) {
				return false
			}
			b = b[size:]
		}
		return count > 0 && len(b) == 0
	}
	return false
}
