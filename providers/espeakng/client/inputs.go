package client

import (
	"bytes"
	"io"
	"os"
	"regexp"
	"strings"
	"syscall"
	"unicode/utf8"
)

// See sources/probes.txt for voices and intake.toml experiments for compiler stderr.
var inputDiagnostics = []*regexp.Regexp{
	regexp.MustCompile("The specified espeak-ng voice does not exist"),
	regexp.MustCompile("Error: Compile error[.]"),
	regexp.MustCompile(`(?m)^\s*0 (entries|rules)\b`),
	regexp.MustCompile("Bad phoneme "),
}

func badDiagnostic(b []byte) bool {
	for _, pattern := range inputDiagnostics {
		if pattern.Match(b) {
			return true
		}
	}
	return false
}

func checkVoice(name string, run execute) error {
	if strings.Contains(name, "..") || strings.HasPrefix(name, "/") || strings.ContainsAny(name, "\\\x00") {
		return ErrInput
	}
	base, variant, has := strings.Cut(name, "+")
	if strings.HasPrefix(base, "!v/") {
		if has {
			return ErrInput
		}
		variant = strings.TrimPrefix(base, "!v/")
		has = true
	} else {
		b, err := run("--voices")
		if err != nil {
			return err
		}
		if !validText(b, "voices") {
			return errOutput
		}
		found := false
		for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n")[1:] {
			f := strings.Fields(line)
			if base == f[1] || base == f[3] || base == f[4] {
				found = true
			}
			for _, alias := range strings.Split(strings.Join(f[5:], " "), "(")[1:] {
				if lang, _, ok := strings.Cut(alias, " "); ok && lang == base {
					found = true
				}
			}
		}
		if !found {
			return ErrInput
		}
	}
	if has {
		b, err := run("--voices=variant")
		if err != nil {
			return err
		}
		if !validText(b, "voices") {
			return errOutput
		}
		found := false
		for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n")[1:] {
			if strings.Fields(line)[4] == "!v/"+variant {
				found = true
			}
		}
		if !found {
			return ErrInput
		}
	}
	_, err := run("-q", "-v", name, "-x", "--", "hello")
	return err
}

// Open each declared source once. No symlinks, devices or blocking FIFO reads.
func snapshot(name string) ([]byte, error) {
	f, err := os.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, ErrInput
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	const limit = 8 << 20
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, ErrInput
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(b) > limit || !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return nil, ErrInput
	}
	return b, nil
}

func readSources(verb string) (map[string][]byte, error) {
	inputs := map[string][]byte{}
	for _, name := range sources[verb] {
		b, err := snapshot(name)
		if err != nil || !validSource(name, string(b)) {
			return nil, ErrInput
		}
		inputs[name] = b
	}
	return inputs, nil
}

// These phoneme instructions can load data outside the private source set.
// Match tokens anywhere, including after another instruction on the same line.
var loader = regexp.MustCompile(`(?i)\b(include|import_phoneme|WAV|FMT|addWav|VowelStart|VowelEnding)\b`)

func validSource(name, text string) bool {
	active, useful := false, false
	seen := map[string]bool{}
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if len(line) > 512 || strings.ContainsRune(line, '\r') {
			return false
		}
		line, _, _ = strings.Cut(line, "//")
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		switch name {
		case "en_list":
			if len(f) < 2 {
				return false
			}
			useful = true
		case "en_rules":
			if f[0] == ".group" {
				if active && !useful {
					return false
				}
				active, useful = true, false
			} else if active && !strings.HasPrefix(f[0], ".") {
				useful = true
			}
		default:
			tune := name == "intonation"
			start, end := "phoneme", "endphoneme"
			if tune {
				start, end = "tune", "endtune"
			} else if loader.MatchString(line) {
				return false
			}
			switch {
			case !tune && f[0] == "phonemetable":
				if active || len(f) != 3 {
					return false
				}
				seen = map[string]bool{}
			case f[0] == start:
				if active || len(f) != 2 || seen[f[1]] {
					return false
				}
				seen[f[1]] = true
				active, useful = true, false
			case f[0] == end:
				if !active || !useful || len(f) != 1 {
					return false
				}
				active = false
			case !active:
				return false
			default:
				// The private compiler checks instruction names and operands.
				useful = true
			}
		}
	}
	if name == "intonation" {
		return !active && seen["s1"] && seen["c1"] && seen["q1"] && seen["e1"]
	}
	return useful && (name == "en_rules" || !active)
}
