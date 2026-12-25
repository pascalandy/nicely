package client

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"hash"
	"math"
)

// meter reads decoded audio as 32-bit samples, and keeps what a comparison needs.
type meter struct {
	hash    hash.Hash
	rest    []byte
	count   int64
	peak    float64
	squares float64
}

const sampleSize = 4

func newMeter() *meter { return &meter{hash: sha256.New()} }

func (m *meter) Write(p []byte) (int, error) {
	_, _ = m.hash.Write(p)
	data := p
	if len(m.rest) > 0 {
		data = append(m.rest, p...)
	}
	for len(data) >= sampleSize {
		v := float64(int32(binary.LittleEndian.Uint32(data))) / (1 << 31)
		m.peak = max(m.peak, math.Abs(v))
		m.squares += v * v
		m.count++
		data = data[sampleSize:]
	}
	m.rest = append([]byte(nil), data...)
	return len(p), nil
}

func (m *meter) rms() float64 {
	if m.count == 0 {
		return 0
	}
	return math.Sqrt(m.squares / float64(m.count))
}

func (m *meter) sum() string { return hex.EncodeToString(m.hash.Sum(nil)) }

// Round keeps four decimals, which hold on every machine.
func Round(v float64) float64 {
	const scale = 10_000
	return math.Round(v*scale) / scale
}
