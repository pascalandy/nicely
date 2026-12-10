// Package client is the one module of the qpdf provider that runs qpdf. It
// builds one job per command of the manifest, and each flag-selected row of
// providers/qpdf/progress.toml is a field of the options of its job. Exec runs
// a job through sdk/wrap, and errors.go maps each exit and stderr pattern of
// qpdf to one Nicely code. The handlers of the provider never run qpdf.
package client

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Program is the name of the executable that the manifest declares.
const Program = "qpdf"

// timeout bounds one run of qpdf, which a signal can still stop sooner.
const timeout = time.Hour

// secretMark starts the part of an argument that a password file fills. Plan
// shows the file instead of the password, and Exec reads the file.
const secretMark = "\x00"

// Job is one run of qpdf.
type Job struct {
	// Args follow the name of the program. A part after secretMark names a
	// password file, whose first line Exec puts in its place.
	Args []string
	// Input is the file that the job reads, which messages name.
	Input string
	// Status marks a job whose exit codes 0, 2, and 3 are its data, such as
	// --is-encrypted. Exec then maps only an exit 2 with an error line.
	Status bool
	// Check marks a job of --check, whose exit 2 after its ERROR: lines is
	// a finding, not a failure.
	Check bool
	// Limit bounds the stdout that Exec keeps, wrap.OutputLimit when zero.
	Limit int
}

// Reply is how a job ended, once Exec mapped its failures.
type Reply struct {
	Exit   int
	Stdout []byte
	// MemoryBytes holds the line qpdf-max-memory-usage of stderr, or -1.
	MemoryBytes int64
	Warnings    []contract.Problem
	// WarningLines holds each WARNING: line of qpdf, without its prefix.
	WarningLines []string
	// Errors holds each error line of qpdf, without its qpdf: prefix.
	Errors []string
	// Findings holds each ERROR: line of a check, without its prefix.
	Findings []string
}

// secret returns an argument whose value is the first line of file.
func secret(prefix, file string) string { return prefix + secretMark + file }

// Plan returns the invocation of a job, with each password shown as the
// file that holds it.
func Plan(job Job) []string {
	words := []string{Program}
	for _, arg := range job.Args {
		prefix, file, found := strings.Cut(arg, secretMark)
		if found {
			arg = prefix + "<" + file + ">"
		}
		words = append(words, arg)
	}
	return words
}

// Ready checks qpdf as execution does, with a run of qpdf --version, which
// changes nothing. A dry run answers its problem, such as PREREQ_MISSING.
func Ready(ctx context.Context, call provider.Call) (string, *contract.Outcome) {
	reply, failure := Exec(ctx, call, Job{Args: []string{"--version"}})
	if failure != nil {
		return "", failure
	}
	return parseVersion(reply.Stdout), nil
}

// Exec runs a job and maps its end. A password goes through an argument
// file, which only this process can read, so no password reaches the
// command line of qpdf.
func Exec(ctx context.Context, call provider.Call, job Job) (Reply, *contract.Outcome) {
	args, cleanup, failure := resolve(call, job)
	if failure != nil {
		return Reply{}, failure
	}
	defer cleanup()
	var reply Reply
	var mapped *contract.Outcome
	outcome := wrap.Run(ctx, call, wrap.Program{
		Name:        Program,
		Args:        args,
		Env:         map[string]string{"LC_ALL": "C"},
		Timeout:     timeout,
		OutputLimit: job.Limit,
		Input:       job.Input,
	}, func(e wrap.Ended) contract.Outcome {
		reply, mapped = decode(call, job, e)
		if mapped != nil {
			return *mapped
		}
		return contract.Outcome{}
	})
	if len(outcome.Errors) > 0 || outcome.Signal != contract.NoSignal {
		return Reply{}, &outcome
	}
	return reply, nil
}

// resolve fills each password of the job from its file. A job with a
// password passes all its arguments through an argument file, one per line.
// The topic usage of qpdf defines this file, and cleanup removes it.
func resolve(call provider.Call, job Job) ([]string, func(), *contract.Outcome) {
	words := make([]string, len(job.Args))
	secrets := false
	for i, arg := range job.Args {
		prefix, file, found := strings.Cut(arg, secretMark)
		if !found {
			words[i] = arg
			continue
		}
		password, failure := readPassword(call, file)
		if failure != nil {
			return nil, func() {}, failure
		}
		words[i], secrets = prefix+password, true
	}
	if !secrets {
		return words, func() {}, nil
	}
	for _, word := range words {
		if strings.ContainsAny(word, "\n\r") {
			return nil, func() {}, Usage(call, "qpdf.error.newline", map[string]any{"Value": word})
		}
	}
	dir, err := os.MkdirTemp("", "ncly-qpdf-")
	if err != nil {
		return nil, func() {}, Local(call, err)
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	file := filepath.Join(dir, "args")
	if err := os.WriteFile(file, []byte(strings.Join(words, "\n")+"\n"), 0o600); err != nil {
		cleanup()
		return nil, func() {}, Local(call, err)
	}
	return []string{"@" + file}, cleanup, nil
}

// readPassword returns the first line of a password file, as qpdf reads
// the file of --password-file.
func readPassword(call provider.Call, file string) (string, *contract.Outcome) {
	data, err := os.ReadFile(file)
	if err != nil {
		return "", Usage(call, "qpdf.error.password_file", map[string]any{"Path": file})
	}
	line, _, _ := strings.Cut(string(data), "\n")
	return strings.TrimSuffix(line, "\r"), nil
}

// parseVersion returns the version of the first line, qpdf version 12.4.2.
func parseVersion(stdout []byte) string {
	line, _, _ := strings.Cut(string(stdout), "\n")
	return strings.TrimPrefix(strings.TrimSpace(line), "qpdf version ")
}
