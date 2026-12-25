package client

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"maps"
	"os"
	"slices"
	"strconv"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

const (
	packetSize = 188
	syncByte   = 0x47
)

// extractProgram gives the job that copies one program of an MPEG transport stream.
// mediainfo exits 0 without a whole copy, so verify compares each packet of the streams with the input.
func (c Client) extractProgram(ctx context.Context, call provider.Call, r Request, res *Result) (job, error) {
	if r.Program < 1 || r.Program > 65535 {
		return job{}, invalid("program", "invalid --program value")
	}
	if res.Format != "MPEG-TS" {
		return job{}, &NoContentError{r.Input, r.Verb}
	}
	input, err := countFile(r.Input)
	if err != nil {
		return job{}, err
	}
	if _, found := input.programs[r.Program]; !found {
		return job{}, &ProgramError{r.Input, r.Program, slices.Sorted(maps.Keys(input.programs))}
	}
	return job{
		plan: func() error { return nil },
		produce: func(stage string) error {
			_, _, err := c.capture(ctx, call, r.Input, fmt.Sprintf("--File_Duplicate=file://%s;program_number=%d", platform.FileArg(stage), r.Program), "--File_IsSeekable=0")
			return err
		},
		verify: func(file io.Reader) error {
			output, err := countPackets(file, nil)
			if err != nil {
				return err
			}
			res.Packets, res.Skipped, err = compare(r, input, output)
			return err
		},
	}, nil
}

// packets describes the packets of a transport stream by their stream number.
type packets struct {
	// programs maps each program number to the stream number of its table.
	programs map[int]int
	count    map[int]int64
	sums     map[int]hash.Hash
}

// countPackets reads a transport stream. It leaves out the first packets of each stream that skip names.
func countPackets(r io.Reader, skip map[int]int64) (packets, error) {
	p := packets{map[int]int{}, map[int]int64{}, map[int]hash.Hash{}}
	in := bufio.NewReaderSize(r, 1<<20)
	for {
		head, err := in.Peek(packetSize + 1)
		if len(head) < packetSize {
			if !errors.Is(err, io.EOF) {
				return p, err
			}
			_, err = io.Copy(io.Discard, in)
			return p, err
		}
		if head[0] != syncByte || len(head) > packetSize && head[packetSize] != syncByte {
			if _, err := in.Discard(1); err != nil {
				return p, err
			}
			continue
		}
		packet := head[:packetSize]
		id := int(packet[1]&0x1f)<<8 | int(packet[2])
		p.count[id]++
		if id == 0 {
			readPrograms(packet, p.programs)
		}
		if p.count[id] > skip[id] {
			if p.sums[id] == nil {
				p.sums[id] = sha256.New()
			}
			_, _ = p.sums[id].Write(packet)
		}
		if _, err := in.Discard(packetSize); err != nil {
			return p, err
		}
	}
}

// readPrograms adds the programs of a program association table that starts in this packet.
func readPrograms(packet []byte, programs map[int]int) {
	body := packet[4:]
	if packet[3]&0x20 != 0 {
		body = body[min(len(body), 1+int(body[0])):]
	}
	if packet[1]&0x40 == 0 || packet[3]&0x10 == 0 || len(body) == 0 {
		return
	}
	body = body[min(len(body), 1+int(body[0])):]
	const header, checksum = 8, 4
	if len(body) < header || body[0] != 0 {
		return
	}
	end := min(len(body), 3+(int(body[1]&0x0f)<<8|int(body[2]))-checksum)
	for i := header; i+4 <= end; i += 4 {
		if number := int(body[i])<<8 | int(body[i+1]); number != 0 {
			programs[number] = int(body[i+2]&0x1f)<<8 | int(body[i+3])
		}
	}
}

func countFile(path string) (packets, error) { return countFrom(path, nil) }

func countFrom(path string, skip map[int]int64) (packets, error) {
	f, err := os.Open(path)
	if err != nil {
		return packets{}, err
	}
	defer func() { _ = f.Close() }()
	return countPackets(f, skip)
}

// compare gives the packets of the streams in the output, and those that the input holds before them.
// The output holds one program, and each stream ends as in the input.
func compare(r Request, input, output packets) (int64, int64, error) {
	table, found := output.programs[r.Program]
	if !found || len(output.programs) != 1 {
		return 0, 0, fmt.Errorf("%w: programs %s", errShape, strconv.Itoa(len(output.programs)))
	}
	skip := map[int]int64{}
	var kept, skipped int64
	for id, n := range output.count {
		if id == 0 || id == table {
			continue
		}
		skip[id] = input.count[id] - n
		if skip[id] < 0 {
			return 0, 0, errShape
		}
		kept += n
		skipped += skip[id]
	}
	if kept == 0 {
		return 0, 0, errShape
	}
	again, err := countFrom(r.Input, skip)
	if err != nil {
		return 0, 0, err
	}
	for id := range skip {
		if again.sums[id] == nil || !bytes.Equal(again.sums[id].Sum(nil), output.sums[id].Sum(nil)) {
			return 0, 0, errShape
		}
	}
	return kept, skipped, nil
}
