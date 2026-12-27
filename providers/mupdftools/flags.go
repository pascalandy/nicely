package mupdftools

import (
	"fmt"
	"strconv"

	"github.com/pascalandy/nicely/providers/mupdftools/client"
	"github.com/pascalandy/nicely/sdk/provider"
)

// input reads the arguments and flags of one call. The first invalid number stays in err.
type input struct {
	provider.Call
	err error
}

func (in *input) arg(i int) string {
	if i < len(in.Args) {
		return in.Args[i]
	}
	return ""
}

func (in *input) on(name string) bool { return in.Flags[name] == "true" }

func (in *input) text(name, fallback string) string {
	if value := in.Flags[name]; value != "" {
		return value
	}
	return fallback
}

// number reads an integer flag between two bounds, which its hint in the catalog names.
func (in *input) number(name string, fallback, low, high int) int {
	raw := in.Flags[name]
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if (err != nil || n < low || n > high) && in.err == nil {
		in.err = &client.UsageError{Hint: name, Detail: fmt.Sprintf("--%s must be from %d to %d", name, low, high)}
	}
	return n
}

// margin reads a margin in points. Only the trim job accepts a negative one, which grows the box.
func (in *input) margin(low float64) string {
	raw := in.text("margin", "0")
	n, err := strconv.ParseFloat(raw, 64)
	if (err != nil || !(n >= low && n <= maxMargin)) && in.err == nil {
		in.err = &client.UsageError{Hint: "margin", Detail: "invalid --margin: " + raw}
	}
	return strconv.FormatFloat(n, 'f', -1, 64)
}

const (
	maxPage   = 999_999_999
	maxMargin = 14_400
)
