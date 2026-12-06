package agent

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
)

// readFile is os.ReadFile. A test replaces it to fail a read after some
// bytes, as an I/O error can.
var readFile = os.ReadFile

// readAnswer reads the answer file of Codex. It returns the text only when
// the whole file reads without error and holds text. Otherwise, it returns
// the catalog ID of the problem. A file that the call cannot read gives
// agent.run.publish_failed, because the call cannot save that answer. No file
// or no text gives agent.run.answer_missing.
func readAnswer(file string) ([]byte, string) {
	text, err := readFile(file)
	switch {
	case err == nil && len(bytes.TrimSpace(text)) > 0:
		return text, ""
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return nil, "agent.run.publish_failed"
	}
	return nil, "agent.run.answer_missing"
}
