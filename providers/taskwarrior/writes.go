package taskwarrior

import (
	"context"
	"strings"

	"github.com/pascalandy/nicely/providers/taskwarrior/client"
	"github.com/pascalandy/nicely/sdk/provider"
)

func target(call provider.Call, force bool) client.Write {
	return client.Write{Place: place(call), Dry: on(call, "dry-run"), Force: force}
}

// mods reads the attributes that the caller gives as flags.
func mods(ctx context.Context, call provider.Call, api client.Client, text string) (client.Mods, []string, error) {
	m := client.Mods{Values: map[string]string{}, Tags: call.Lists["tag"], Drops: call.Lists["untag"], Set: call.Lists["set"], Text: text}
	for _, name := range []string{"project", "priority", "due", "scheduled", "wait", "until", "recur", "depends"} {
		if value, given := call.Flags[name]; given {
			m.Values[name] = value
		}
	}
	words, err := api.Words(ctx, call, place(call), m)
	return m, words, err
}

func modify(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	text, given := call.Flags["description"]
	if given && strings.TrimSpace(text) == "" {
		return nil, &client.InvalidError{Hint: "text", Detail: text}
	}
	want, words, err := mods(ctx, call, api, text)
	if err != nil {
		return nil, err
	}
	if len(words) == 0 {
		return nil, &client.InvalidError{Hint: "nothing", Detail: call.Path}
	}
	return api.Change(ctx, call, target(call, force), client.Change{Verb: "modify", Filter: call.Args, Mods: words, Loose: true, Recurrences: on(call, "recurrences"), Want: want})
}

// texted is a verb that takes a text, which stands behind -- on the command line of task.
func texted(verb string, scoped bool) job {
	return func(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
		want := client.Mods{Text: call.Flags["text"]}
		words, err := api.Words(ctx, call, place(call), want)
		if err != nil {
			return nil, err
		}
		if len(words) == 0 {
			return nil, &client.InvalidError{Hint: "text", Detail: ""}
		}
		return api.Change(ctx, call, target(call, force), client.Change{Verb: verb, Filter: call.Args, Mods: words, Scoped: scoped, Asks: verb == "denotate", Recurrences: on(call, "recurrences"), Want: want})
	}
}

func plain(verb string, asks bool) job {
	return func(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
		return api.Change(ctx, call, target(call, force), client.Change{Verb: verb, Filter: call.Args, Scoped: true, Asks: asks, Recurrences: on(call, "recurrences")})
	}
}

func undo(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	return api.Undo(ctx, call, target(call, force))
}

func refresh(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	d, shifted, err := api.Refresh(ctx, call, target(call, force))
	return fields{"added": d.Added, "changed": d.Changed, "removed": d.Removed, "uuids": d.UUIDs, "tasks": d.Tasks, "renumbered": shifted}, err
}

func importJSON(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	return api.Import(ctx, call, target(call, force), call.Args[0])
}

func importV2(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	return api.ImportV2(ctx, call, target(call, force))
}

func syncLocal(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	return api.Sync(ctx, call, target(call, force), call.Flags["folder"])
}

func configSet(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	return api.Configure(ctx, call, target(call, force), call.Args[0], &call.Args[1])
}

func configUnset(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
	return api.Configure(ctx, call, target(call, force), call.Args[0], nil)
}

func contextEdit(verb string) job {
	return func(ctx context.Context, call provider.Call, api client.Client, force bool) (any, error) {
		name, words := optional(call), []string(nil)
		if verb == "define" {
			words = call.Args[1:]
		}
		x, changed, err := api.EditContext(ctx, call, target(call, force), verb, name, words)
		return fields{"name": x.Name, "read": x.Read, "write": x.Write, "active": x.Active, "changed": changed}, err
	}
}
