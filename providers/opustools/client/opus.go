package client

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"strings"
)

// Link is one Opus stream. A chained file holds several, one after the other. Each length counts samples at 48 kHz.
type Link struct {
	Channels, Rate, PreSkip, Family, Gain int
	Serial                                uint32
	Comments                              []string
	// Padding is the room that the tags leave for later changes.
	Padding                                   int
	Packets, Pages, Bytes, Speech             int64
	SmallestPacket, LargestPacket, PacketTime int
	// Length is what a player plays, without the pre-skip and the trimmed end.
	Length int64

	decoded, start, end int64
	timed, open, ended  bool
	packet              []byte
	headers             int
}

// packetLimit bounds one packet. Only tags with pictures come near it.
const packetLimit = 1 << 27

// readOpus reads every page of a file. With an error, it gives the streams before the problem. strict refuses bytes after the last page, which the decoder ignores.
func readOpus(file io.Reader, strict bool) ([]*Link, error) {
	r := bufio.NewReaderSize(file, 1<<16)
	var links []*Link
	var link *Link
	for {
		p, err := readPage(r)
		switch {
		case errors.Is(err, io.EOF) && link == nil:
			return links, errUnsupported
		case errors.Is(err, io.EOF) && !link.ended:
			return links, errCut
		case errors.Is(err, io.EOF):
			return links, nil
		case errors.Is(err, errNoPage) && link == nil:
			return links, errUnsupported
		case errors.Is(err, errNoPage) && link.ended && !strict:
			return links, noMorePages(r)
		case errors.Is(err, errNoPage):
			return links, errDamaged
		case err != nil:
			return links, err
		}
		if p.flags&pageFirst != 0 {
			if link != nil && !link.ended {
				if link.headers < 2 {
					// Two streams that start together share the file, as in a video.
					return links, errUnsupported
				}
				return links, errDamaged
			}
			link = &Link{Serial: p.serial}
			links = append(links, link)
		}
		if link == nil || link.ended || link.Serial != p.serial || int64(p.number) != link.Pages || link.open != (p.flags&pageContinued != 0) {
			return links, errDamaged
		}
		if err := link.page(p); err != nil {
			return links, err
		}
	}
}

func (l *Link) page(p page) error {
	l.Pages++
	before, body := l.Packets, p.body
	for _, n := range p.sizes {
		if len(l.packet)+int(n) > packetLimit {
			return errDamaged
		}
		l.packet = append(l.packet, body[:n]...)
		body = body[n:]
		if l.open = n == 255; l.open {
			continue
		}
		if err := l.take(l.packet); err != nil {
			return err
		}
		l.packet = l.packet[:0]
	}
	last := p.flags&pageLast != 0
	if l.Packets > before {
		if !l.timed {
			// A recording that starts in the middle of a broadcast has a later start.
			l.timed, l.start = true, max(0, p.granule-l.decoded)
		}
		// Only the last page can count less than its packets hold.
		if held := l.start + l.decoded; p.granule > held || p.granule < held && !last {
			return errDamaged
		}
		l.end = p.granule
	}
	if !last {
		return nil
	}
	l.ended, l.Length = true, l.end-l.start-int64(l.PreSkip)
	if l.open || l.headers < 2 || l.Length < 0 {
		return errDamaged
	}
	return nil
}

func (l *Link) take(packet []byte) error {
	switch l.headers {
	case 0:
		if !strings.HasPrefix(string(packet[:min(8, len(packet))]), "OpusHead") {
			return errUnsupported
		}
		if len(packet) < 19 || packet[9] == 0 {
			return errDamaged
		}
		if packet[8]>>4 != 0 {
			return errUnsupported
		}
		l.Channels, l.Family = int(packet[9]), int(packet[18])
		l.PreSkip, l.Rate = int(binary.LittleEndian.Uint16(packet[10:])), int(binary.LittleEndian.Uint32(packet[12:]))
		l.Gain = int(int16(binary.LittleEndian.Uint16(packet[16:])))
		l.headers++
		return nil
	case 1:
		l.headers++
		return l.tags(packet)
	}
	samples := packetSamples(packet)
	if samples == 0 {
		return errDamaged
	}
	if l.Packets == 0 || len(packet) < l.SmallestPacket {
		l.SmallestPacket = len(packet)
	}
	l.LargestPacket, l.PacketTime = max(l.LargestPacket, len(packet)), max(l.PacketTime, samples)
	l.Packets++
	l.Bytes += int64(len(packet))
	l.decoded += int64(samples)
	if packet[0]>>3 < 16 {
		l.Speech++
	}
	return nil
}

func (l *Link) tags(packet []byte) error {
	rest, found := strings.CutPrefix(string(packet), "OpusTags")
	if !found {
		return errDamaged
	}
	ok := true
	number := func() (n int) {
		if ok = ok && len(rest) >= 4; ok {
			n, rest = int(binary.LittleEndian.Uint32([]byte(rest[:4]))), rest[4:]
		}
		return n
	}
	text := func() (s string) {
		if n := number(); ok && n <= len(rest) {
			s, rest = rest[:n], rest[n:]
			return s
		}
		ok = false
		return ""
	}
	text()
	for count := number(); ok && count > 0; count-- {
		l.Comments = append(l.Comments, text())
	}
	if !ok {
		return errDamaged
	}
	l.Padding = len(rest)
	return nil
}

// packetSamples reads the length of a packet from its first bytes, as RFC 6716 defines it. It gives 0 for a bad packet.
func packetSamples(packet []byte) int {
	if len(packet) == 0 {
		return 0
	}
	mode := int(packet[0] >> 3)
	samples := 120 << (mode & 3)
	switch {
	case mode < 12:
		samples = [4]int{480, 960, 1920, 2880}[mode&3]
	case mode < 16:
		samples = 480 << (mode & 1)
	}
	switch packet[0] & 3 {
	case 0:
	case 1, 2:
		samples *= 2
	default:
		if len(packet) < 2 {
			return 0
		}
		samples *= int(packet[1] & 63)
	}
	if samples > 5760 {
		return 0
	}
	return samples
}
