package client

import (
	"os"
	"strings"
)

// The kernel writes these characters of a path as octal codes.
var mountEscapes = strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)

// mountPoints lists each mount that this process sees. A bind mount keeps the device of its source,
// so the device of a folder does not find it.
func mountPoints() ([]string, error) {
	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	var points []string
	for _, line := range strings.Split(string(data), "\n") {
		if parts := strings.Fields(line); len(parts) > 4 {
			points = append(points, mountEscapes.Replace(parts[4]))
		}
	}
	return points, nil
}
