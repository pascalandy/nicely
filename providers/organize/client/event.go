package client

import "encoding/json"

type event struct {
	actionFailure          *string
	Type, Path, Msg, Level string
	Rule                   *int   `json:"rule_nr"`
	Sender                 string `json:"sender"`
	Simulate               *bool
	Success                *int `json:"success_count"`
	Errors                 *int `json:"error_count"`
	Fail                   bool
}

// Decode identity separately from the message. A malformed detail must
// still pair an error with its announcement, never confirm the action.
func readEvent(line string, e *event) bool {
	wire := struct {
		*event
		Detail json.RawMessage `json:"msg"`
	}{event: e}
	if json.Unmarshal([]byte(line), &wire) != nil {
		return false
	}
	if json.Unmarshal(wire.Detail, &e.Msg) != nil {
		e.Msg = ""
	}
	return true
}
