package client

import (
	"bytes"
	"encoding/json"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
)

type Chat struct {
	ID           int64    `json:"id"`
	Name         *string  `json:"name"`
	Identifier   *string  `json:"identifier"`
	Participants []string `json:"participants"`
	IsGroup      *bool    `json:"is_group"`
}
type Message struct {
	ID        int64   `json:"id"`
	ChatID    int64   `json:"chat_id"`
	CreatedAt string  `json:"created_at"`
	Sender    *string `json:"sender"`
	Text      *string `json:"text"`
	FromMe    *bool   `json:"is_from_me"`
}
type Result struct {
	Chats                 []Chat
	Messages              []Message
	Total, Sent, Received int64
}

func decode(job string, id int64, raw []byte) (Result, *Failure) {
	bad := failure(contract.Runtime)
	var r Result
	if !utf8.Valid(raw) || len(raw) > 0 && raw[len(raw)-1] != '\n' {
		return r, bad
	}
	switch job {
	case "database-check":
		var check struct {
			OK bool `json:"ok"`
		}
		if json.Unmarshal(raw, &check) != nil || !check.OK {
			return r, bad
		}
	case "stats":
		var s struct {
			Total    *int64 `json:"total_messages"`
			Sent     *int64 `json:"sent_messages"`
			Received *int64 `json:"received_messages"`
		}
		if json.Unmarshal(raw, &s) != nil || s.Total == nil || s.Sent == nil || s.Received == nil {
			return r, bad
		}
		r.Total, r.Sent, r.Received = *s.Total, *s.Sent, *s.Received
		if r.Total < 0 || r.Sent < 0 || r.Received < 0 || r.Total-r.Sent != r.Received {
			return r, bad
		}
	case "group", "chats":
		r.Chats = []Chat{}
		for line := range bytes.Lines(raw) {
			var c Chat
			if json.Unmarshal(line, &c) != nil || c.ID <= 0 || c.Name == nil || c.Identifier == nil || c.Participants == nil || c.IsGroup == nil {
				return r, bad
			}
			r.Chats = append(r.Chats, c)
		}
		if job == "group" && (len(r.Chats) != 1 || r.Chats[0].ID != id) {
			return r, bad
		}
	case "history", "search":
		r.Messages = []Message{}
		for line := range bytes.Lines(raw) {
			var row struct {
				Message
				Chat *int64 `json:"chat_id"`
			}
			if json.Unmarshal(line, &row) != nil || row.Chat == nil || *row.Chat < 0 {
				return r, bad
			}
			m := row.Message
			m.ChatID = *row.Chat
			if m.ID <= 0 || m.CreatedAt == "" || m.Text == nil || m.Sender == nil || m.FromMe == nil || job == "history" && m.ChatID != id {
				return r, bad
			}
			r.Messages = append(r.Messages, m)
		}
	default:
		return r, bad
	}
	return r, nil
}
