package live

import (
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

// declared returns the longest command that the manifest runs for these arguments.
func declared(m contract.Manifest, args []string) (found contract.Command, ok bool) {
	for _, c := range m.Commands {
		words := c.Path[1:]
		if m.Runs(c) && len(words) <= len(args) && slices.Equal(words, args[:len(words)]) && len(c.Path) > len(found.Path) {
			found, ok = c, true
		}
	}
	return found, ok
}

// isDryRun parses args with the command's declared flags to detect dry-run mode.
func isDryRun(command contract.Command, args []string) bool {
	if !command.Modes.DryRun {
		return false
	}
	return booleanFlag(command, args, "dry-run")
}

func booleanFlag(command contract.Command, args []string, flag string) bool {
	values := argumentValues(command, args)
	enabled := false
	for _, value := range values.flags[flag] {
		if parsed, err := strconv.ParseBool(value); err == nil {
			enabled = parsed
		}
	}
	return enabled
}

type parsedArguments struct {
	positionals []string
	flags       map[string][]string
}

// argumentValues walks declared flags once, so flags that take values never become positionals.
func argumentValues(command contract.Command, args []string) parsedArguments {
	long, short := map[string]contract.Flag{}, map[string]contract.Flag{}
	add := func(flags []contract.Flag) {
		for _, f := range flags {
			long[f.Name] = f
			if f.Shorthand != "" {
				short[f.Shorthand] = f
			}
		}
	}
	add(contract.GlobalFlags)
	add(command.Flags)
	add(command.ModeFlags())
	rest := args[len(command.Path)-1:]
	parsed := parsedArguments{flags: map[string][]string{}}
	for i := 0; i < len(rest); i++ {
		arg := rest[i]
		switch {
		case arg == "--":
			parsed.positionals = append(parsed.positionals, rest[i+1:]...)
			return parsed
		case strings.HasPrefix(arg, "--"):
			name, val, inline := strings.Cut(arg[2:], "=")
			f, ok := long[name]
			if !ok {
				continue
			}
			if inline {
				parsed.flags[f.Name] = append(parsed.flags[f.Name], val)
			} else if f.Value == "" {
				parsed.flags[f.Name] = append(parsed.flags[f.Name], "true")
			} else if i+1 < len(rest) {
				i++
				parsed.flags[f.Name] = append(parsed.flags[f.Name], rest[i])
			}
		case strings.HasPrefix(arg, "-") && len(arg) > 1:
			group := arg[1:]
			for j := 0; j < len(group); j++ {
				f, ok := short[group[j:j+1]]
				tail := group[j+1:]
				switch {
				case !ok && strings.HasPrefix(tail, "="):
					j = len(group)
				case !ok:
				case strings.HasPrefix(tail, "="):
					parsed.flags[f.Name] = append(parsed.flags[f.Name], tail[1:])
					j = len(group)
				case f.Value == "":
					parsed.flags[f.Name] = append(parsed.flags[f.Name], "true")
				case tail != "":
					parsed.flags[f.Name] = append(parsed.flags[f.Name], strings.TrimPrefix(tail, "="))
					j = len(group)
				default:
					if i+1 < len(rest) {
						i++
						parsed.flags[f.Name] = append(parsed.flags[f.Name], rest[i])
					}
					j = len(group)
				}
			}
		default:
			parsed.positionals = append(parsed.positionals, arg)
		}
	}
	return parsed
}

// explicitOutput identifies only a uniquely supplied destination declared by the command.
func explicitOutput(command contract.Command, args []string) (string, bool) {
	parsed := argumentValues(command, args)
	var outputs []string
	for i, arg := range command.Args {
		if arg.Name == "output" && i < len(parsed.positionals) {
			outputs = append(outputs, parsed.positionals[i])
		}
	}
	if values := parsed.flags["output"]; len(values) != 0 {
		if len(values) > 1 && slices.ContainsFunc(command.Flags, func(f contract.Flag) bool { return f.Name == "output" && f.Variadic }) {
			return "", false
		}
		outputs = append(outputs, values[len(values)-1])
	}
	if len(outputs) != 1 || outputs[0] == "" {
		return "", false
	}
	return outputs[0], true
}
