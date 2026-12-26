package client

import (
	"context"
	"regexp"
	"slices"
	"strings"
)

var (
	// failedLine is a line of --show-errors: the name, the separator, and the reason in bold red.
	failedLine = regexp.MustCompile(`(?m)^(.*)\x1b\[1;31m([^\x1b\n]*)\x1b\[m$`)
	boldName   = regexp.MustCompile(`\x1b\[1m(?:\x1b\[[0-9;]*m)*([^\x1b]+)\x1b\[m`)
)

// missing returns the modules that the text report of a source leaves out, as fastfetch itself names them.
// Drawn is false when no other module printed something. It draws no logo, and fails when it finds errors alone.
func (c Client) missing(ctx context.Context, what selected) (missing []Fact, drawn bool, err error) {
	// These options win over the display settings of a config, so each error has the same form. A name that the config hides shows too.
	form := []string{"--logo-type", logoNone, "--pipe", "false", "--stat", "false", "--bright-color", "true", "--separator", ": ", "--key-type", "string", "--disable-linewrap", "false", "--hide-cursor", "false", "--show-errors"}
	report := func(errors string) (failed []Fact, drawn bool, err error) {
		out, err := c.run(ctx, what.config, slices.Concat(what.args, form, []string{errors})...)
		for _, m := range failedLine.FindAllStringSubmatch(string(out), -1) {
			failed = append(failed, Fact{Module: nameIn(m[1]), Reason: string(plain([]byte(m[2])))})
		}
		rest := strings.ReplaceAll(failedLine.ReplaceAllString(string(out), ""), "\x1b[m", "")
		return failed, strings.TrimSpace(rest) != "", err
	}
	missing, drawn, err = report("true")
	if err != nil || len(missing) == 0 {
		return []Fact{}, drawn, err
	}
	// A config can print its own text in the same red. That text also stands in a report without errors.
	own, _, err := report("false")
	if err != nil {
		return nil, false, err
	}
	all := len(missing)
	missing = slices.DeleteFunc(missing, func(f Fact) bool {
		i := slices.IndexFunc(own, func(o Fact) bool { return o.Module == f.Module && o.Reason == f.Reason })
		if i >= 0 {
			own = slices.Delete(own, i, i+1)
		}
		return i >= 0
	})
	drawn = drawn || len(missing) < all
	if !drawn {
		return nil, false, nothing(missing)
	}
	return missing, true, nil
}

// nameIn returns the name in front of a reason. A config can hide it.
func nameIn(text string) string {
	if m := boldName.FindStringSubmatch(text); m != nil {
		text = m[1]
	}
	if name := strings.TrimRight(string(plain([]byte(text))), ": "); name != "" {
		return name
	}
	return "?"
}

// blank is the error of a report that holds no character, such as one of an empty config without a logo.
// A drawing can leave spaces alone. Color codes and line ends are no drawing.
func blank(drawn bool, text string) error {
	clean := string(plain([]byte(text)))
	if drawn && strings.Trim(clean, "\r\n") != "" || strings.TrimSpace(clean) != "" {
		return nil
	}
	return &Error{Code: CodeNothingDetected, Reason: "nothing_drawn"}
}
