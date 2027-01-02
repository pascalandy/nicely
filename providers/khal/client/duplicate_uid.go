package client

import "strings"

// Khal 0.14.1 decodes repeated UID properties as a list. The same
// TypeError elsewhere does not identify a damaged event.
func duplicateUIDTrace(lines []string, reason string) bool {
	if len(lines) < 2 || lines[0] != unknownException || lines[1] != tracebackHeader {
		return false
	}
	lines = lines[2:]
	for _, call := range []string{"_update_vevent", "update", "assert_only_one_uid"} {
		if len(lines) == 0 || !strings.HasPrefix(lines[0], "  File ") || !strings.HasSuffix(lines[0], ", in "+call) {
			return false
		}
		lines = lines[1:]
		for len(lines) > 0 && strings.HasPrefix(lines[0], "    ") {
			lines = lines[1:]
		}
	}
	return len(lines) == 1 && lines[0] == "TypeError: "+reason
}
