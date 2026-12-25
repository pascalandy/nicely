package client

import (
	"encoding/binary"
	"io"
)

const sectorSize = 512

// partitionEnd returns the first sector after the last partition, because the volume descriptor does not count an appended one.
func partitionEnd(f io.ReaderAt) (int64, error) {
	head := make([]byte, 2*sectorSize)
	if _, err := f.ReadAt(head, 0); err != nil {
		return 0, err
	}
	if head[510] != 0x55 || head[511] != 0xaa {
		return 0, nil
	}
	var end int64
	for row := head[446:510]; len(row) > 0; row = row[16:] {
		start, count := binary.LittleEndian.Uint32(row[8:]), binary.LittleEndian.Uint32(row[12:])
		// A GPT is behind a row of type 0xee, whose count can be the largest number.
		if row[4] != 0 && row[4] != 0xee {
			end = max(end, int64(start)+int64(count))
		}
	}
	if gpt := head[sectorSize:]; string(gpt[:8]) == "EFI PART" {
		// The second copy of the GPT is behind each partition.
		end = max(end, int64(binary.LittleEndian.Uint64(gpt[32:])&(1<<40-1))+1)
	}
	return end, nil
}
