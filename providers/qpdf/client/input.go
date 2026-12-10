package client

import "strings"

// Input is a PDF that a job reads, with the file of its password, if any.
type Input struct {
	Path         string
	PasswordFile string
}

// operand returns a path that qpdf takes as a whole argument. qpdf reads a
// word that starts with @ as an argument file, as the topic usage says, and
// a word that starts with - as an option. It reads a password file named -
// from stdin. A ./ before such a path keeps it a path, as a whole word or as
// the value of an option.
func operand(path string) string {
	if strings.HasPrefix(path, "@") || strings.HasPrefix(path, "-") {
		return "./" + path
	}
	return path
}

// args returns the input and its --password-file, which qpdf reads itself.
func (in Input) args() []string {
	words := []string{operand(in.Path)}
	if in.PasswordFile != "" {
		words = append(words, "--password-file="+operand(in.PasswordFile))
	}
	return words
}

// Limits holds the options that tune how qpdf parses a file, for check and
// rewrite. A limit is a number as text, and empty leaves its default.
type Limits struct {
	NoRecovery          bool
	IgnoreXrefStreams   bool
	MaxNesting          string
	MaxContainer        string
	MaxContainerDamaged string
	MaxErrors           string
	MaxFilters          string
	NoDefaultLimits     bool
}

// args returns the options of the limits. The global ones go between
// --global and --, as the topic global of qpdf says.
func (l Limits) args() []string {
	var words, global []string
	if l.NoRecovery {
		words = append(words, "--suppress-recovery")
	}
	if l.IgnoreXrefStreams {
		words = append(words, "--ignore-xref-streams")
	}
	global = value(global, "--parser-max-nesting", l.MaxNesting)
	global = value(global, "--parser-max-container-size", l.MaxContainer)
	global = value(global, "--parser-max-container-size-damaged", l.MaxContainerDamaged)
	global = value(global, "--parser-max-errors", l.MaxErrors)
	global = value(global, "--max-stream-filters", l.MaxFilters)
	global = when(global, "--no-default-limits", l.NoDefaultLimits)
	if len(global) > 0 {
		words = append(append(append(words, "--global"), global...), "--")
	}
	return words
}

// value appends name=v when v is set.
func value(words []string, name, v string) []string {
	if v == "" {
		return words
	}
	return append(words, name+"="+v)
}

// when appends a switch when on is true.
func when(words []string, name string, on bool) []string {
	if !on {
		return words
	}
	return append(words, name)
}

// job returns a job of args that reads in.
func job(in Input, args ...string) Job {
	return Job{Args: append(in.args(), args...), Input: in.Path}
}
