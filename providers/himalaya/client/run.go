package client

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type result = map[string]any

func (r Request) Run(ctx context.Context, c provider.Call) (result, int, *contract.Outcome) {
	dir, err := os.MkdirTemp("", "local-mail-")
	if err != nil {
		return nil, 0, runtimeFailure(c)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	config := filepath.Join(dir, "config.toml")
	root, _ := json.Marshal(r.root)
	text := fmt.Sprintf("[accounts.local]\nemail=\"local@example.com\"\ndefault=true\n%s.root=%s\nmailbox.alias.trash=\"Trash\"\n", r.backend, root)
	if os.WriteFile(config, []byte(text), 0o600) != nil {
		return nil, 0, runtimeFailure(c)
	}
	r.program.Env["XDG_CACHE_HOME"] = dir
	r.program.Env["HOME"] = dir
	r.program.Args = append([]string{"--config", config, "--json"}, r.program.Args...)
	if r.Extract {
		return r.extract(ctx, c, dir)
	}
	return r.execute(ctx, c)
}

func (r Request) execute(ctx context.Context, c provider.Call) (result, int, *contract.Outcome) {
	if deadline, ok := ctx.Deadline(); ok {
		r.program.Timeout = min(time.Until(deadline), r.program.Timeout)
	}
	e, problem := wrap.Exec(ctx, c, r.program)
	if problem != nil {
		return nil, 0, problem
	}
	var data result
	if e.Exit != 0 || json.Unmarshal(e.Stdout, &data) != nil || data["error"] != nil {
		return nil, 0, runtimeFailure(c)
	}
	n, valid := r.validate(data, c)
	if !valid {
		return nil, 0, runtimeFailure(c)
	}
	return data, n, nil
}

func (r Request) validate(data result, c provider.Call) (int, bool) {
	key := map[string]string{"account list": "accounts", "account check": "backends", "mailbox list": "mailboxes", "envelope list": "envelopes", "envelope search": "envelopes", "message read": "parts", "attachment list": "attachments", "attachment download": "attachments", "flag set": "flags", "flag add": "flags", "flag remove": "flags"}[r.op]
	if c.Flags["raw"] == "true" {
		key = ""
	}
	if key != "" {
		list, ok := data[key].([]any)
		if !ok {
			return 0, false
		}
		for _, v := range list {
			if key == "flags" {
				if v != c.Args[4] {
					return 0, false
				}
				continue
			}
			item, ok := v.(result)
			if !ok {
				return 0, false
			}
			field := map[string]string{"accounts": "name", "backends": "backend", "mailboxes": "name", "envelopes": "id", "attachments": "id"}[key]
			if field != "" {
				if s, _ := item[field].(string); s == "" {
					return 0, false
				}
			}
			if key == "backends" && (item["ok"] != true || item["backend"] != r.backend) {
				return 0, false
			}
			if key == "parts" && item["body"] == nil {
				return 0, false
			}
		}
		if key == "parts" {
			return 1, len(list) > 0
		}
		return len(list), len(list) == 1 || key != "flags" && key != "backends" && key != "accounts"
	}
	switch r.op {
	case "message add":
		id, _ := data["id"].(string)
		return 1, id != "" && data["sent"] == false
	case "message delete":
		return 1, data["count"] == float64(1) && (data["action"] == "deleted" || data["action"] == "moved-to-trash")
	case "message compose", "message reply", "message forward":
		if !r.Change {
			_, body := data["body"].(string)
			_, subject := data["subject"].(string)
			_, to := data["to"].([]any)
			return 1, body && subject && to
		}
	}
	msg, _ := data["message"].(string)
	return 1, msg != ""
}
