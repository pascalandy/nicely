package client

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math"
)

// answer is one JSON line of fpcalc. A chunk has a timestamp.
type answer struct {
	Timestamp   *float64        `json:"timestamp"`
	Duration    *float64        `json:"duration"`
	Fingerprint json.RawMessage `json:"fingerprint"`
	print       Print
}

// parse reads one line for a whole file, or one line for each chunk.
func parse(out []byte, o Options) ([]answer, bool) {
	var found []answer
	in := json.NewDecoder(bytes.NewReader(out))
	in.DisallowUnknownFields()
	for {
		var a answer
		err := in.Decode(&a)
		if errors.Is(err, io.EOF) {
			return found, len(found) == 1 || o.Split && len(found) > 1
		}
		if err != nil || a.Duration == nil || *a.Duration < 0 || (a.Timestamp != nil) != o.Split {
			return nil, false
		}
		var ok bool
		if o.Raw {
			a.print, ok = values(a.Fingerprint, o.Signed)
		} else {
			a.print, ok = compressed(a.Fingerprint, o.Algorithm)
		}
		if !ok {
			return nil, false
		}
		found = append(found, a)
	}
}

func values(raw json.RawMessage, signed bool) (Print, bool) {
	var list []int64
	if json.Unmarshal(raw, &list) != nil || len(list) == 0 {
		return Print{}, false
	}
	low, high := int64(0), int64(math.MaxUint32)
	if signed {
		low, high = math.MinInt32, math.MaxInt32
	}
	for _, v := range list {
		if v < low || v > high {
			return Print{}, false
		}
	}
	return Print{Items: len(list), Values: list}, true
}

// compressed checks the header of a fingerprint: one byte for the algorithm, and three for the number of items.
func compressed(raw json.RawMessage, algorithm int) (Print, bool) {
	var text string
	if json.Unmarshal(raw, &text) != nil {
		return Print{}, false
	}
	data, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil || len(data) <= 4 || int(data[0]) != algorithm-1 {
		return Print{}, false
	}
	items := int(binary.BigEndian.Uint32(data) & 0xffffff)
	return Print{Items: items, Text: text}, items > 0
}
