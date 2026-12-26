package client

import (
	"strings"
)

func inputError(key string) *Failure { return &Failure{"XLSX2CSV_INPUT_INVALID", key} }

var (
	password = inputError("password")
	tooLarge = inputError("large")
	cut      = inputError("cut")
	notBook  = inputError("book")
	empty    = &Failure{"XLSX2CSV_SHEET_EMPTY", "empty"}
)

// Match only the last exception line for the selected quoting mode.
var quoteErrors = map[string]*Failure{
	"_csv.Error: need to escape, but no escapechar set":    inputError("quote"), // sources/quoting.txt
	"_csv.Error: single empty field record must be quoted": inputError("quote"), // sources/review.txt
}

func (o options) failed(stderr []byte) *Failure {
	line := strings.TrimSpace(string(stderr))
	if o["quoting"] == "none" {
		if f := quoteErrors[line[strings.LastIndexByte(line, '\n')+1:]]; f != nil {
			return f
		}
	}
	return runtimeError
}

func pythonEnv() map[string]string {
	return map[string]string{
		"PYTHONPATH": "", "PYTHONHOME": "", "PYTHONINSPECT": "", "PYTHONWARNINGS": "", "PYTHONVERBOSE": "", "PYTHONOPTIMIZE": "", "PYTHONSTARTUP": "", "PYTHONUSERBASE": "", "PYTHONNOUSERSITE": "1", "PYTHONUTF8": "1", "PYTHONIOENCODING": "utf-8", "LC_ALL": "C", "TZ": "UTC",
	}
}
