package client

import (
	"encoding/json"
	"os"
)

// responses completes the answers of a language model with the fields that qsv expects, and returns a private file.
func (j *job) responses() (string, error) {
	path := j.req.Args["responses"]
	if path == "" {
		return "", nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", &RuntimeError{Detail: err.Error()}
	}
	var whole map[string]json.RawMessage
	var phases []map[string]json.RawMessage
	if json.Unmarshal(data, &whole) != nil || json.Unmarshal(whole["phases"], &phases) != nil || len(phases) == 0 {
		return "", &InvalidInputError{Detail: "the answers are not the JSON of describegpt prepare"}
	}
	for _, phase := range phases {
		var answer string
		if json.Unmarshal(phase["response"], &answer) != nil || answer == "" {
			return "", &InvalidInputError{Detail: "a phase has no text under the key response"}
		}
		for key, value := range map[string]string{"reasoning": `""`, "token_usage": `{"prompt":0,"completion":0,"total":0,"elapsed":0}`} {
			if phase[key] == nil {
				phase[key] = json.RawMessage(value)
			}
		}
	}
	if whole["phases"], err = json.Marshal(phases); err == nil {
		data, err = json.Marshal(whole)
	}
	private := j.ws.path("tmp", "responses.json")
	if err == nil {
		err = os.WriteFile(private, data, 0o600)
	}
	if err != nil {
		return "", &RuntimeError{Detail: err.Error()}
	}
	return private, nil
}
