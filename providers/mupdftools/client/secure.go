package client

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// decode reads the answer of an embedded script.
func decode(input string, ended interface{ answer() ([]byte, error) }, into any) error {
	data, err := ended.answer()
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, into); err != nil {
		return &RuntimeError{fmt.Errorf("decode the answer of a script for %s: %w", input, err)}
	}
	return nil
}

type scriptEnd struct {
	stdout []byte
	err    error
}

func (e scriptEnd) answer() ([]byte, error) { return e.stdout, e.err }

// ask runs an embedded script that must succeed.
func (s session) ask(name, input string, args ...string) scriptEnd {
	ended, err := s.script(name, input, args...)
	if err == nil {
		err = s.judge(input, ended)
	}
	return scriptEnd{ended.Stdout, err}
}

// checkPassword refuses a password that the option string of MuPDF cannot carry.
func checkPassword(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return &Error{CodePermissionDenied, path}
	}
	word := strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
	if word == "" || len(word) > 127 || strings.ContainsAny(word, ",\r\n\x00") {
		return &UsageError{"password", "the password file must hold one line of 1 to 127 bytes without a comma"}
	}
	return nil
}

// cipher reads what MuPDF says about an encrypted file, such as Standard V5 R6 256-bit AES.
var cipher = regexp.MustCompile(` ([0-9]+)-bit (AES|RC4)$`)

// Encrypt writes a PDF that asks for a password.
func (c Client) Encrypt(ctx context.Context, call provider.Call, input string, to Target, method, userFile, ownerFile string) (Written, error) {
	return c.write(ctx, call, to, job{
		inputs: []string{input}, support: []string{userFile, ownerFile}, format: "pdf", need: session.readPDF, verify: rewrittenPDF,
		plan: func(_ session, docs []Document) (int, error) {
			if err := checkPassword(userFile); err != nil {
				return 0, err
			}
			return docs[0].Pages, checkPassword(ownerFile)
		},
		make: func(s session, _ []Document, stage string, w *Written) error {
			if err := s.scripted("encrypt.js", w, fileArg(input), stage, method, userFile, ownerFile); err != nil {
				return err
			}
			found := cipher.FindStringSubmatch(w.encryption)
			if found == nil || strings.ToLower(found[2])+"-"+found[1] != method {
				return &Error{CodeOutputInvalid, to.Path}
			}
			w.AES = found[2] == "AES"
			w.KeyBits, _ = strconv.Atoi(found[1])
			return nil
		},
	})
}

// scripted runs a script that writes a PDF and prints its page count.
func (s session) scripted(name string, w *Written, args ...string) error {
	var got struct {
		Pages         int
		Encryption    string
		WrongPassword bool `json:"wrong_password"`
	}
	if err := decode(w.Inputs[0], s.ask(name, w.Inputs[0], args...), &got); err != nil {
		return err
	}
	if got.WrongPassword {
		return &Error{CodePasswordWrong, w.Inputs[0]}
	}
	w.encryption = got.Encryption
	if w.Pages == 0 {
		w.Pages = got.Pages // The page count of a locked file is known only now.
	}
	if got.Pages < 1 || got.Pages != w.Pages {
		return &Error{CodeOutputInvalid, w.Output}
	}
	return nil
}

// Decrypt writes a PDF without its encryption.
func (c Client) Decrypt(ctx context.Context, call provider.Call, input string, to Target, passwordFile string) (Written, error) {
	return c.write(ctx, call, to, job{
		inputs: []string{input}, support: []string{passwordFile}, format: "pdf", verify: rewrittenPDF,
		need: func(s session, path string) (Document, error) {
			d, err := s.probe(path)
			switch {
			case err != nil:
				return d, err
			case !d.PDF:
				return d, &Error{CodeNotPDF, path}
			case !d.Encrypted:
				return d, &Error{CodeNotEncrypted, path}
			}
			return d, nil
		},
		plan: func(_ session, docs []Document) (int, error) { return docs[0].Pages, checkPassword(passwordFile) },
		make: func(s session, _ []Document, stage string, w *Written) error {
			if err := s.scripted("decrypt.js", w, fileArg(input), stage, passwordFile); err != nil {
				return err
			}
			return s.reopen(stage, w)
		},
	})
}
