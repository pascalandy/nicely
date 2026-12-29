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
	enabled := false
	for i := 0; i < len(rest); i++ {
		arg := rest[i]
		switch {
		case arg == "--":
			return enabled
		case strings.HasPrefix(arg, "--"):
			name, val, inline := strings.Cut(arg[2:], "=")
			f, ok := long[name]
			if !ok {
				continue
			}
			if inline {
				if f.Name == flag {
					if b, err := strconv.ParseBool(val); err == nil {
						enabled = b
					}
				}
			} else if f.Value == "" {
				if f.Name == flag {
					enabled = true
				}
			} else if i+1 < len(rest) {
				i++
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
					if f.Name == flag {
						if b, err := strconv.ParseBool(tail[1:]); err == nil {
							enabled = b
						}
					}
					j = len(group)
				case f.Value == "":
					if f.Name == flag {
						enabled = true
					}
				case tail != "":
					j = len(group)
				default:
					if i+1 < len(rest) {
						i++
					}
					j = len(group)
				}
			}
		}
	}
	return enabled
}
