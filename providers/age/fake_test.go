package age

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestMain turns the test binary into a small age when a link of that name starts it.
// Its files have the sizes of real age files and hold clear text, so the offline tests need no program.
func TestMain(m *testing.M) {
	switch filepath.Base(os.Args[0]) {
	case "age", "age-plugin-batchpass":
		if err := fakeAge(os.Args[1:]); err != nil {
			fmt.Fprintf(os.Stderr, "age: warning: something else\nage: error: %s\nage: report unexpected or unhelpful errors at https://filippo.io/age/report\n", err)
			os.Exit(1)
		}
	default:
		os.Exit(m.Run())
	}
}

// useFake puts only the fakes on PATH. The behavior names one way to fail.
func useFake(t *testing.T, behavior string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	for _, name := range []string{"age", "age-plugin-batchpass"} {
		if err := os.Symlink(self, filepath.Join(bin, name)); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	t.Setenv("FAKE_AGE", behavior)
}

const fakeNonce = "0123456789abcdef"

func fakeAge(args []string) error {
	if args[0] == "--version" {
		fmt.Println("1.4.0")
		return nil
	}
	behavior, detail, _ := strings.Cut(os.Getenv("FAKE_AGE"), ":")
	content, err := os.ReadFile(args[len(args)-1])
	if err != nil {
		return err
	}
	switch behavior {
	case "fail":
		return fmt.Errorf("%s", detail)
	case "silent":
		os.Exit(1)
	case "hang":
		_ = os.WriteFile(detail, nil, 0o600)
		time.Sleep(time.Minute)
	case "late":
		// Another program writes the output of the caller while age works.
		if err := os.WriteFile(detail, []byte("LATE"), 0o600); err != nil {
			return err
		}
	case "environment":
		if err := os.WriteFile(detail, []byte(strings.Join(os.Environ(), "\n")+"\n"), 0o600); err != nil {
			return err
		}
	case "skips":
		fmt.Fprintln(os.Stderr, `age: warning: recipients file "k": ignoring unsupported SSH key of type "x" at line 1`)
	}
	var out bytes.Buffer
	if args[0] == "--encrypt" {
		fakeSeal(&out, args, content)
	} else {
		_, body, found := strings.Cut(fakeOpen(string(content)), fakeNonce)
		if !found {
			return fmt.Errorf("failed to read header: parsing age header: unexpected intro: %q", content)
		}
		for r := strings.NewReader(body); r.Len() > 0; {
			chunk, _ := io.ReadAll(io.LimitReader(r, 64*1024+16))
			out.Write(chunk[:len(chunk)-16])
		}
	}
	switch behavior {
	case "nothing":
		return nil
	case "trailer":
		out.WriteString("more\n")
	case "banner":
		out = *bytes.NewBufferString(strings.Replace(out.String(), "FILE-----\n", "FILE-----x\n", 1))
	}
	if behavior == "short" {
		out.Truncate(out.Len() - 2)
	}
	_, err = os.Stdout.Write(out.Bytes())
	return err
}

// fakeOpen removes the armor.
func fakeOpen(text string) string {
	lines := strings.Split(text, "\n")
	if !strings.HasPrefix(lines[0], "-----BEGIN") {
		return text
	}
	data, _ := base64.StdEncoding.DecodeString(strings.Join(lines[1:len(lines)-2], ""))
	return string(data)
}

func fakeSeal(out *bytes.Buffer, args []string, content []byte) {
	var b bytes.Buffer
	b.WriteString("age-encryption.org/v1\n")
	for i, arg := range args {
		switch arg {
		case "--recipient", "--recipients-file", "--identity":
			fmt.Fprintf(&b, "-> %s abc\nbody\n", args[i+1])
		case "-j":
			fmt.Fprintf(&b, "-> scrypt salt %s\nbody\n", os.Getenv("AGE_PASSPHRASE_WORK_FACTOR"))
		}
	}
	b.WriteString("-> x-grease a\n\n--- mac\n" + fakeNonce)
	for first := true; first || len(content) > 0; first = false {
		n := min(len(content), 64*1024)
		b.Write(content[:n])
		b.WriteString("0123456789ABCDEF")
		content = content[n:]
	}
	if !slices.Contains(args, "--armor") {
		_, _ = b.WriteTo(out)
		return
	}
	out.WriteString("-----BEGIN AGE ENCRYPTED FILE-----\n")
	text := base64.StdEncoding.EncodeToString(b.Bytes())
	for len(text) > 0 {
		n := min(len(text), 64)
		out.WriteString(text[:n] + "\n")
		text = text[n:]
	}
	out.WriteString("-----END AGE ENCRYPTED FILE-----\n")
}
