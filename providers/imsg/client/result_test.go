package client

import "testing"

func TestMalformed(t *testing.T) {
	for _, tc := range []struct{ job, body string }{
		{"stats", `{"total_messages":3,"sent_messages":1,"received_messages":0}`}, {"stats", "{}"}, {"group", ""}, {"database-check", `{"ok":false}`}, {"history", `{"id":2}`}, {"chats", "null"}, {"search", `{"text":"cut`},
	} {
		if _, f := decode(tc.job, 1, []byte(tc.body+"\n")); f == nil {
			t.Errorf("accepted %s %s", tc.job, tc.body)
		}
	}
}

func TestOrphan(t *testing.T) {
	const fields = `"id":4,"sender":"ana","text":"orphan","is_from_me":false,"created_at":"2025-09-19T18:40:00Z"}` + "\n"
	for _, prefix := range []string{`{"chat_id":0,`, `{"chat_id":-1,`, `{"chat_id":null,`, "{"} {
		raw := []byte(prefix + fields)
		got, f := decode("search", 0, raw)
		if prefix == `{"chat_id":0,` {
			if f != nil || len(got.Messages) != 1 || got.Messages[0].ChatID != 0 {
				t.Fatalf("orphan: %v %v", got, f)
			}
		} else if f == nil {
			t.Errorf("accepted %s", prefix)
		}
		if _, f := decode("history", 1, raw); f == nil {
			t.Errorf("history accepted %s", prefix)
		}
	}
}
