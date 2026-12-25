// Package duf reports the space of mounted filesystems with duf through Nicely.
package duf

import (
	"context"
	"embed"
	"errors"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/pascalandy/nicely/providers/duf/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the duf commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"duf list":   handleList,
		"duf inodes": handleInodes,
		"duf mounts": handleMounts,
	},
}

const (
	defaultLimit = 1000
	maxLimit     = 100_000
)

type fields = map[string]any

func newClient() client.Client { return client.Client{Manifest: manifest} }

func mapError(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var typed *client.Error
	if errors.As(err, &typed) {
		return provider.Fail(call, typed.Code, "duf.error."+typed.Reason, "duf.hint."+typed.Reason, fields{"Value": provider.Display(typed.Value)})
	}
	return provider.Fail(call, contract.Runtime, "duf.error.runtime", "duf.hint.runtime", nil)
}

func invalid(reason, value string) error {
	return &client.Error{Code: contract.UsageInvalid, Reason: reason, Value: value}
}

// query reads the filters, which duf list and duf inodes share.
func query(call provider.Call) (client.Query, int, error) {
	for _, name := range []string{"only", "hide", "only-fs", "hide-fs", "only-mp", "hide-mp"} {
		for _, value := range call.Lists[name] {
			if strings.TrimSpace(value) == "" {
				return client.Query{}, 0, invalid("empty_value", "--"+name)
			}
			// duf splits a type at each comma.
			if strings.HasSuffix(name, "-fs") && strings.Contains(value, ",") {
				return client.Query{}, 0, invalid("comma", value)
			}
		}
	}
	limit := defaultLimit
	if value, given := call.Flags["max-results"]; given {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > maxLimit {
			return client.Query{}, 0, invalid("max_results", value)
		}
		limit = n
	}
	return client.Query{
		Paths: call.Args, All: call.Flags["all"] == "true", Sort: call.Flags["sort"],
		OnlyGroups: call.Lists["only"], HideGroups: call.Lists["hide"],
		OnlyTypes: call.Lists["only-fs"], HideTypes: call.Lists["hide-fs"],
		OnlyMounts: call.Lists["only-mp"], HideMounts: call.Lists["hide-mp"],
	}, limit, nil
}

// line keeps a printable name whole, and quotes one that could change the terminal.
func line(value string) string {
	if strings.ContainsFunc(value, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return strconv.QuoteToGraphic(value)
	}
	return value
}

// percent returns the used share with one decimal, as duf shows it.
func percent(used, total uint64) float64 {
	return math.Round(float64(used)/float64(total)*1000) / 10
}

// size formats a byte count, up to the largest that the SDK formats.
func size(call provider.Call, bytes uint64) string {
	return call.Printer.Size(int64(min(bytes, math.MaxInt64)))
}

func identity(m client.Mount) fields {
	return fields{"mount_point": m.MountPoint, "device": m.Device, "group": m.Group, "type": m.Type}
}

// report prints the count and each limit of an answer, and returns them as data.
func report(call provider.Call, found client.Found) fields {
	count := len(found.Mounts)
	provider.PrintLine(call, call.Printer.T("duf.text.count", fields{"Count": count}))
	if found.Truncated {
		provider.PrintLine(call, call.Printer.T("duf.text.truncated"))
	}
	if found.Unreadable > 0 {
		provider.PrintLine(call, call.Printer.T("duf.text.unreadable", fields{"Count": found.Unreadable}))
		for _, sample := range found.UnreadableSamples {
			provider.PrintLine(call, line(sample))
		}
	}
	return fields{"count": count, "unreadable": found.Unreadable, "unreadable_samples": found.UnreadableSamples}
}

// measure answers for the unit that show reads of each mount.
func measure(ctx context.Context, call provider.Call, inodes bool, missing string, show func(client.Mount, fields) (total, used uint64, text string)) contract.Outcome {
	q, limit, err := query(call)
	if err != nil {
		return mapError(call, err)
	}
	q.Inodes = inodes
	found, err := newClient().List(ctx, call, q, limit)
	if err != nil {
		return mapError(call, err)
	}
	entries, without := make([]fields, 0, len(found.Mounts)), 0
	for _, m := range found.Mounts {
		entry := identity(m)
		total, used, text := show(m, entry)
		if total > 0 {
			share := percent(used, total)
			entry["used_percent"] = share
			text = call.Printer.T("duf.text.share", fields{"Share": call.Printer.Number(share, 1)}) + "  " + text
		} else {
			without++
			text = "-  " + text
		}
		provider.PrintLine(call, line(m.MountPoint)+"  "+text+"  "+m.Type+"  "+line(m.Device))
		entries = append(entries, entry)
	}
	data := report(call, found)
	if len(entries) == 0 && !q.All {
		provider.PrintLine(call, call.Printer.T("duf.text.hidden"))
	}
	data["filesystems"], data["truncated"], data[missing] = entries, found.Truncated, without
	return contract.Outcome{Data: data}
}

func handleList(ctx context.Context, call provider.Call) contract.Outcome {
	return measure(ctx, call, false, "without_size", func(m client.Mount, entry fields) (uint64, uint64, string) {
		entry["size_bytes"], entry["used_bytes"], entry["available_bytes"] = m.Total, m.Used, m.Free
		return m.Total, m.Used, call.Printer.T("duf.text.usage", fields{
			"Used": size(call, m.Used), "Total": size(call, m.Total), "Free": size(call, m.Free),
		})
	})
}

func handleInodes(ctx context.Context, call provider.Call) contract.Outcome {
	return measure(ctx, call, true, "without_inodes", func(m client.Mount, entry fields) (uint64, uint64, string) {
		entry["inodes"], entry["inodes_used"], entry["inodes_available"] = m.Inodes, m.InodesUsed, m.InodesFree
		number := func(n uint64) string { return call.Printer.Number(float64(n), 0) }
		return m.Inodes, m.InodesUsed, call.Printer.T("duf.text.usage", fields{
			"Used": number(m.InodesUsed), "Total": number(m.Inodes), "Free": number(m.InodesFree),
		})
	})
}

func handleMounts(ctx context.Context, call provider.Call) contract.Outcome {
	found, err := newClient().Mounts(ctx, call)
	if err != nil {
		return mapError(call, err)
	}
	mounts := make([]fields, 0, len(found.Mounts))
	for _, m := range found.Mounts {
		entry := identity(m)
		entry["options"] = strings.Split(m.Options, ",")
		entry["size_bytes"], entry["used_bytes"], entry["available_bytes"] = m.Total, m.Used, m.Free
		entry["inodes"], entry["inodes_used"], entry["inodes_available"] = m.Inodes, m.InodesUsed, m.InodesFree
		entry["blocks"], entry["block_size_bytes"] = m.Blocks, m.BlockSize
		mounts = append(mounts, entry)
		provider.PrintLine(call, strings.Join([]string{line(m.MountPoint), m.Type, m.Group, line(m.Device), line(m.Options)}, "  "))
	}
	data := report(call, found)
	data["mounts"] = mounts
	return contract.Outcome{Data: data}
}
