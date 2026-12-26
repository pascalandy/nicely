// Package imsg exposes read-only queries on local Messages snapshots.
package imsg

import (
	"context"
	"embed"
	"strings"

	"github.com/pascalandy/nicely/providers/imsg/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"imsg chats": read, "imsg group": read, "imsg history": read, "imsg search": read, "imsg stats": read, "imsg database-check": read,
}}

type fields = map[string]any

func read(ctx context.Context, call provider.Call) contract.Outcome {
	r, f := (client.Client{Manifest: manifest}).Read(ctx, call)
	if f != nil {
		if f.Outcome != nil {
			return *f.Outcome
		}
		key := strings.ToLower(string(f.Code))
		return provider.Fail(call, f.Code, "imsg.error."+key, "imsg.hint."+key, nil)
	}
	print := func(key string, data fields) { provider.PrintLine(call, call.Printer.T("imsg.text."+key, data)) }
	if call.Flags["dry-run"] == "true" {
		print("ready", nil)
		return contract.Outcome{Data: fields{"dry_run": true, "pending_checks": []fields{}}}
	}
	var data fields
	switch call.Path {
	case "imsg database-check":
		print("valid", nil)
		data = fields{"readable": true}
	case "imsg stats":
		print("stats", fields{"Total": r.Total, "Sent": r.Sent, "Received": r.Received})
		data = fields{"total_messages": r.Total, "sent_messages": r.Sent, "received_messages": r.Received}
	case "imsg group", "imsg chats":
		for _, c := range r.Chats {
			print("chat", fields{"ID": c.ID, "Name": provider.Display(*c.Name), "Identifier": provider.Display(*c.Identifier), "Participants": provider.Display(strings.Join(c.Participants, ", "))})
		}
		if call.Path == "imsg group" {
			c := r.Chats[0]
			data = fields{"chat": c, "chat_id": c.ID, "participant_count": len(c.Participants), "is_group": *c.IsGroup}
		} else {
			data = fields{"chats": r.Chats, "count": len(r.Chats)}
		}
	default:
		for _, m := range r.Messages {
			sender := provider.Display(*m.Sender)
			if *m.FromMe {
				sender = call.Printer.T("imsg.text.me")
			}
			print("message", fields{"ID": m.ChatID, "Date": provider.Display(m.CreatedAt), "Sender": sender, "Text": provider.Display(*m.Text)})
		}
		data = fields{"messages": r.Messages, "count": len(r.Messages)}
	}
	if data["count"] == 0 {
		print("empty", nil)
	}
	return contract.Outcome{Data: data}
}
