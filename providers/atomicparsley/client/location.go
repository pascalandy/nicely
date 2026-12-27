package client

import (
	"math"
	"strconv"
	"strings"
)

func (p *edit) location(flags map[string]string) (string, error) {
	role := strings.TrimSuffix(flags["role"], " location")
	value, ok := map[string]byte{"": 0, "shooting": 0, "real": 1, "fictional": 2}[role]
	if !ok {
		return "", bad("role", role)
	}
	if role != "" {
		p.add("role=" + role)
	}
	b := []byte{value}
	for _, field := range []struct {
		name            string
		fallback, limit float64
		negative        string
	}{
		{"longitude", -73.98, 180, "W"}, {"latitude", 40.77, 90, "S"}, {"altitude", 4.3, 32767, "B"},
	} {
		v := field.fallback
		if s := flags[field.name]; s != "" {
			raw, neg := strings.CutSuffix(s, field.negative)
			n, err := strconv.ParseFloat(raw, 64)
			if err != nil || math.IsNaN(n) || math.Abs(n) > field.limit {
				return "", bad(field.name, s)
			}
			if neg {
				n = -n
			}
			v = n
			p.add(field.name + "=" + s)
		}
		// The tool truncates the integer and fractional words separately.
		whole, fraction := math.Modf(v)
		b = big.AppendUint16(b, uint16(int16(whole)))
		b = big.AppendUint16(b, uint16(int32(fraction*65536)))
	}
	for _, key := range []string{"body", "notes"} {
		v := flags[key]
		if v != "" {
			p.add(key + "=" + v)
		} else if key == "body" {
			v = "Earth"
		} else {
			v = "no notes"
		}
		b = append(b, v...)
		b = append(b, 0)
	}
	return string(b), nil
}
