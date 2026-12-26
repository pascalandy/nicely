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
