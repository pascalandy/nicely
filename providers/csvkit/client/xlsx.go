package client

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	zipLocalSig  = 0x04034b50
	zipCDSig     = 0x02014b50
	zipEOCDSig   = 0x06054b50
	zipDataSig   = 0x08074b50
	zip64LocSig  = 0x07064b50
	zipFlagDataD = 0x0008
)

func isXLSXInput(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".xlsx":
		return true
	case ".xls", ".csv", ".tsv", ".json", ".ndjson", ".geojson", ".dbf", ".fixed":
		return false
	default:
		return hasZIPSignature(path)
	}
}

func hasZIPSignature(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	var sig [4]byte
	if _, err := io.ReadFull(f, sig[:]); err != nil {
		return false
	}
	return binary.LittleEndian.Uint32(sig[:]) == zipLocalSig
}

type zipSpan struct{ start, end uint64 }

func verifyXLSX(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	totalEntries, err := verifyZIPStructure(data)
	if err != nil {
		return err
	}
	return verifyOOXML(data, totalEntries)
}

func findEOCD(data []byte) (int, error) {
	if len(data) < 22 {
		return 0, fs.ErrInvalid
	}
	minPos := max(0, len(data)-22-0xffff)
	for pos := len(data) - 22; pos >= minPos; pos-- {
		if binary.LittleEndian.Uint32(data[pos:]) != zipEOCDSig {
			continue
		}
		commentLen := int(binary.LittleEndian.Uint16(data[pos+20:]))
		if pos+22+commentLen == len(data) {
			if pos >= 20 && binary.LittleEndian.Uint32(data[pos-20:]) == zip64LocSig {
				return 0, fs.ErrInvalid
			}
			return pos, nil
		}
	}
	return 0, fs.ErrInvalid
}

func verifyZIPStructure(data []byte) (int, error) {
	eocdPos, err := findEOCD(data)
	if err != nil {
		return 0, err
	}
	diskNum := binary.LittleEndian.Uint16(data[eocdPos+4:])
	cdDisk := binary.LittleEndian.Uint16(data[eocdPos+6:])
	diskEntries := binary.LittleEndian.Uint16(data[eocdPos+8:])
	totalEntries := binary.LittleEndian.Uint16(data[eocdPos+10:])
	cdSize := binary.LittleEndian.Uint32(data[eocdPos+12:])
	cdOffset := binary.LittleEndian.Uint32(data[eocdPos+16:])
	if diskNum != 0 || cdDisk != 0 || diskEntries != totalEntries || totalEntries == 0 ||
		totalEntries == 0xffff || cdSize == 0xffffffff || cdOffset == 0xffffffff ||
		uint64(cdOffset)+uint64(cdSize) != uint64(eocdPos) {
		return 0, fs.ErrInvalid
	}
	spans := make([]zipSpan, 0, totalEntries)
	pos, cdEnd, count := int(cdOffset), eocdPos, 0
	for pos < cdEnd {
		if pos+46 > cdEnd || binary.LittleEndian.Uint32(data[pos:]) != zipCDSig {
			return 0, fs.ErrInvalid
		}
		cdFlags := binary.LittleEndian.Uint16(data[pos+8:])
		cdMethod := binary.LittleEndian.Uint16(data[pos+10:])
		cdCRC := binary.LittleEndian.Uint32(data[pos+16:])
		cdComp := binary.LittleEndian.Uint32(data[pos+20:])
		cdUncomp := binary.LittleEndian.Uint32(data[pos+24:])
		nameLen := int(binary.LittleEndian.Uint16(data[pos+28:]))
		extraLen := int(binary.LittleEndian.Uint16(data[pos+30:]))
		commentLen := int(binary.LittleEndian.Uint16(data[pos+32:]))
		diskStart := binary.LittleEndian.Uint16(data[pos+34:])
		localOff := binary.LittleEndian.Uint32(data[pos+42:])
		if diskStart != 0 || cdComp == 0xffffffff || cdUncomp == 0xffffffff || localOff == 0xffffffff ||
			pos+46+nameLen+extraLen+commentLen > cdEnd {
			return 0, fs.ErrInvalid
		}
		cdName := data[pos+46 : pos+46+nameLen]
		pos += 46 + nameLen + extraLen + commentLen
		count++
		span, err := verifyLocalHeader(data, uint64(cdOffset), localOff, cdFlags, cdMethod, cdCRC, cdComp, cdUncomp, cdName)
		if err != nil {
			return 0, err
		}
		spans = append(spans, span)
	}
	if count != int(totalEntries) || pos != cdEnd {
		return 0, fs.ErrInvalid
	}
	slices.SortFunc(spans, func(a, b zipSpan) int {
		if a.start < b.start {
			return -1
		}
		if a.start > b.start {
			return 1
		}
		return 0
	})
	for i := 1; i < len(spans); i++ {
		if spans[i-1].end > spans[i].start {
			return 0, fs.ErrInvalid
		}
	}
	return int(totalEntries), nil
}

func verifyLocalHeader(data []byte, cdOffset uint64, localOff uint32, cdFlags, cdMethod uint16, cdCRC, cdComp, cdUncomp uint32, cdName []byte) (zipSpan, error) {
	base := uint64(localOff)
	if base+30 > cdOffset || binary.LittleEndian.Uint32(data[base:]) != zipLocalSig {
		return zipSpan{}, fs.ErrInvalid
	}
	lhFlags := binary.LittleEndian.Uint16(data[base+6:])
	lhMethod := binary.LittleEndian.Uint16(data[base+8:])
	lhCRC := binary.LittleEndian.Uint32(data[base+14:])
	lhComp := binary.LittleEndian.Uint32(data[base+18:])
	lhUncomp := binary.LittleEndian.Uint32(data[base+22:])
	lhNameLen := uint64(binary.LittleEndian.Uint16(data[base+26:]))
	lhExtraLen := uint64(binary.LittleEndian.Uint16(data[base+28:]))
	dataStart := base + 30 + lhNameLen + lhExtraLen
	if dataStart > cdOffset {
		return zipSpan{}, fs.ErrInvalid
	}
	lhName := data[base+30 : base+30+lhNameLen]
	if !bytes.Equal(lhName, cdName) || lhMethod != cdMethod || lhFlags != cdFlags {
		return zipSpan{}, fs.ErrInvalid
	}
	dataEnd := dataStart + uint64(cdComp)
	if dataEnd > cdOffset {
		return zipSpan{}, fs.ErrInvalid
	}
	if cdFlags&zipFlagDataD == 0 {
		if lhCRC != cdCRC || lhComp != cdComp || lhUncomp != cdUncomp {
			return zipSpan{}, fs.ErrInvalid
		}
		return zipSpan{base, dataEnd}, nil
	}
	if (lhCRC != 0 && lhCRC != cdCRC) || (lhComp != 0 && lhComp != cdComp) || (lhUncomp != 0 && lhUncomp != cdUncomp) {
		return zipSpan{}, fs.ErrInvalid
	}
	if dataEnd+16 <= cdOffset && binary.LittleEndian.Uint32(data[dataEnd:]) == zipDataSig &&
		binary.LittleEndian.Uint32(data[dataEnd+4:]) == cdCRC &&
		binary.LittleEndian.Uint32(data[dataEnd+8:]) == cdComp &&
		binary.LittleEndian.Uint32(data[dataEnd+12:]) == cdUncomp {
		return zipSpan{base, dataEnd + 16}, nil
	}
	if dataEnd+12 <= cdOffset &&
		binary.LittleEndian.Uint32(data[dataEnd:]) == cdCRC &&
		binary.LittleEndian.Uint32(data[dataEnd+4:]) == cdComp &&
		binary.LittleEndian.Uint32(data[dataEnd+8:]) == cdUncomp {
		return zipSpan{base, dataEnd + 12}, nil
	}
	return zipSpan{}, fs.ErrInvalid
}

func verifyOOXML(data []byte, expectedEntries int) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(zr.File) != expectedEntries {
		return fs.ErrInvalid
	}
	var hasContentTypes, hasRootRels, hasWorkbook bool
	for _, f := range zr.File {
		plain, err := readZIPMember(f)
		if err != nil {
			return err
		}
		switch strings.ToLower(f.Name) {
		case "[content_types].xml":
			hasContentTypes = len(plain) > 0
		case "_rels/.rels":
			hasRootRels = len(plain) > 0
		case "xl/workbook.xml":
			hasWorkbook = len(plain) > 0
		}
		ext := strings.ToLower(filepath.Ext(f.Name))
		if ext == ".xml" || ext == ".rels" {
			if err := verifyStrictXML(plain); err != nil {
				return err
			}
		}
	}
	if !hasContentTypes || !hasRootRels || !hasWorkbook {
		return fs.ErrInvalid
	}
	return nil
}

func readZIPMember(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, fs.ErrInvalid
	}
	plain, readErr := io.ReadAll(rc)
	closeErr := rc.Close()
	if readErr != nil || closeErr != nil ||
		uint64(len(plain)) != f.UncompressedSize64 ||
		crc32.ChecksumIEEE(plain) != f.CRC32 {
		return nil, fs.ErrInvalid
	}
	return plain, nil
}

func verifyStrictXML(data []byte) error {
	if len(data) == 0 || !utf8.Valid(data) {
		return fs.ErrInvalid
	}
	body := bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	dec := xml.NewDecoder(bytes.NewReader(body))
	dec.Strict = true
	sawElement := false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fs.ErrInvalid
		}
		if _, ok := tok.(xml.StartElement); ok {
			sawElement = true
		}
	}
	if !sawElement {
		return fs.ErrInvalid
	}
	return nil
}
