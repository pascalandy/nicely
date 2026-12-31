package command

import (
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// invalid checks the values of a parsed call against its declaration
// before the command runs, as Command descriptions in contract.md asks: the
// type and the accepted values of each value that the call gave, and the
// flag groups that it sets too many flags of. A value that the call lacks
// is for missing to report. It returns the first problem, or nil.
func invalid(p *i18n.Printer, c *cobra.Command, d contract.Command, args []string) *contract.Problem {
	usage := func(message string) *contract.Problem {
		problem := HelpUsage(c, message)
		return &problem
	}
	for i, a := range d.Args {
		values := args[min(i, len(args)):]
		if !a.Variadic {
			values = values[:min(1, len(values))]
		}
		for _, v := range values {
			if reason := a.Violation(v); reason != contract.ValueOK {
				message := p.T("usage.invalid_argument_value", map[string]any{"Name": a.Name, "Value": i18n.Clip(v)})
				return usage(valueMessage(p, message, reason, a.ArgType(), a.Values, a.Minimum, a.Maximum))
			}
		}
	}
	for _, f := range d.Flags {
		flag := c.Flags().Lookup(f.Name)
		if !flag.Changed || f.Value == "" {
			continue
		}
		for _, v := range FlagValues(flag) {
			if reason := f.Violation(v); reason != contract.ValueOK {
				message := p.T("usage.invalid_flag_value", map[string]any{"Flag": "--" + f.Name, "Value": i18n.Clip(v)})
				return usage(valueMessage(p, message, reason, f.FlagType(), f.Values, f.Minimum, f.Maximum))
			}
		}
	}
	for _, g := range d.FlagGroups {
		if setFlags(c, g) > g.Max {
			return usage(groupMessage(p, g, true))
		}
	}
	return nil
}

// lack is a value that a call lacks: a required argument, a required flag,
// or a flag group whose min the call does not reach. One field is set.
type lack struct {
	arg   *contract.Arg
	flag  *contract.Flag
	group *contract.FlagGroup
}

// lacking lists the values that a call lacks, in the order of the usage
// line: each argument, each flag, then each group.
func lacking(c *cobra.Command, d contract.Command, args []string) []lack {
	var list []lack
	for i := range d.Args {
		if d.Args[i].Required && len(args) <= i {
			list = append(list, lack{arg: &d.Args[i]})
		}
	}
	for i := range d.Flags {
		if d.Flags[i].Required && !c.Flags().Lookup(d.Flags[i].Name).Changed {
			list = append(list, lack{flag: &d.Flags[i]})
		}
	}
	for i := range d.FlagGroups {
		if setFlags(c, d.FlagGroups[i]) < d.FlagGroups[i].Min {
			list = append(list, lack{group: &d.FlagGroups[i]})
		}
	}
	return list
}

// missing reports the values that a call lacks as USAGE_INVALID: the
// message names the first one, and the hint shows the full command, as
// Modes in contract.md asks. The hint does not run as is, so the problem has
// no next.
func missing(p *i18n.Printer, c *cobra.Command, d contract.Command, args []string, lacks []lack) contract.Problem {
	var message string
	switch first := lacks[0]; {
	case first.arg != nil:
		message = p.T("usage.missing_argument", map[string]any{"Name": first.arg.Name})
	case first.flag != nil:
		message = p.T("usage.missing_flag", map[string]any{"Flag": "--" + first.flag.Name})
	default:
		message = groupMessage(p, *first.group, false)
	}
	return contract.Problem{Code: contract.UsageInvalid, Message: message, Hint: commandLine(c, d, args, lacks)}
}

// groupMessage says how many flags of a group to give: at most its max when
// the call sets too many, at least its min otherwise, or exactly one number
// when both are the same.
func groupMessage(p *i18n.Printer, g contract.FlagGroup, tooMany bool) string {
	data := map[string]any{"Flags": "--" + strings.Join(g.Flags, ", --")}
	switch {
	case g.Min == g.Max:
		return p.N("usage.flag_group_exactly", g.Min, data)
	case tooMany:
		return p.N("usage.flag_group_at_most", g.Max, data)
	}
	return p.N("usage.flag_group_at_least", g.Min, data)
}

func countsInGroup(flag *pflag.Flag, g contract.FlagGroup) bool {
	return flag.Changed && (!g.TrueOnly || flag.Value.String() == "true")
}

// setFlags counts each member once, after parsing all occurrences.
func setFlags(c *cobra.Command, g contract.FlagGroup) int {
	set := 0
	for _, name := range g.Flags {
		if countsInGroup(c.Flags().Lookup(name), g) {
			set++
		}
	}
	return set
}

// FlagValues returns the values of a flag that the caller set: each value
// of a variadic flag in the caller's order, or the last value of any other.
func FlagValues(flag *pflag.Flag) []string {
	if list, isList := flag.Value.(pflag.SliceValue); isList {
		return list.GetSlice()
	}
	return []string{flag.Value.String()}
}

func valueMessage(p *i18n.Printer, message string, reason contract.ValueViolation, t contract.Type, values []string, minimum, maximum any) string {
	data := map[string]any{"Message": message, "Minimum": minimum, "Maximum": maximum}
	switch {
	case reason == contract.WrongType:
		data["Type"] = string(t)
		return p.T("usage.value_type", data)
	case reason == contract.NotListed:
		data["Values"] = i18n.Clip(strings.Join(values, ", "))
		return p.T("usage.value_choices", data)
	case minimum != nil && maximum != nil:
		return p.T("usage.value_range", data)
	case minimum != nil:
		return p.T("usage.value_minimum", data)
	default:
		return p.T("usage.value_maximum", data)
	}
}
