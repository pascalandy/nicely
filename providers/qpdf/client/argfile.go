package client

import (
	"bufio"
	"os"
	"strings"
)

func passwordArguments(args []string) (inline, sensitive bool, err error) {
	for _, arg := range args {
		if _, file := strings.CutPrefix(arg, "@"); file {
			return false, false, &UsageError{MsgKey: "argfile_unsupported", Reason: "qpdf argument files are unsupported"}
		}
		if strings.IndexByte(arg, 0) >= 0 {
			return false, false, &UsageError{MsgKey: "arg_nul", HintKey: "nul", Reason: "qpdf arguments cannot contain a NUL byte"}
		}
		name, _, value := strings.Cut(arg, "=")
		switch name {
		case "--password", "--encryption-file-password", "--owner-password", "--user-password":
			inline = inline || value
			sensitive = true
		case "--password-file":
			sensitive = true
		}
	}
	return inline, sensitive, nil
}

func writeArgumentFile(args []string) (string, error) {
	for _, arg := range args {
		if strings.ContainsAny(arg, "\r\n\x00") {
			return "", &UsageError{MsgKey: "argfile_line", HintKey: "argfile_line", Reason: "qpdf argument files require one line per argument"}
		}
	}
	f, err := os.CreateTemp("", "ncly-qpdf-args-*")
	if err != nil {
		return "", &RuntimeError{Reason: "could not create a private qpdf argument file"}
	}
	writeErr := f.Chmod(0o600)
	if writeErr == nil {
		writeErr = writeArgumentLines(f, args)
	}
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(f.Name())
		return "", &RuntimeError{Reason: "could not write a private qpdf argument file"}
	}
	return f.Name(), nil
}

func writeArgumentLines(f *os.File, args []string) error {
	out := bufio.NewWriter(f)
	for _, arg := range args {
		if _, err := out.WriteString(arg + "\n"); err != nil {
			return err
		}
	}
	return out.Flush()
}
