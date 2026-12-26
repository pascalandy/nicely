package client

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// checkShape compares the sizes that a shapefile declares with its content. gpsbabel crashes on a cut
// .shp file, and drops names in silence when the .dbf file declares fewer records.
func checkShape(path string) error {
	base := strings.TrimSuffix(path, filepath.Ext(path))
	records, err := shapeRecords(part(base, ".shp"))
	if err == nil {
		err = tableRecords(part(base, ".dbf"), records)
	}
	if errors.Is(err, os.ErrNotExist) {
		// gpsbabel names the missing part itself.
		return nil
	}
	if err != nil {
		return &Refusal{Code: CodeInvalidInput, Path: path, Err: err}
	}
	return nil
}

// part finds one file of a shapefile as gpsbabel does: the extension in lower case first, then in upper case.
func part(base, extension string) string {
	if _, err := os.Stat(base + extension); err != nil {
		return base + strings.ToUpper(extension)
	}
	return base + extension
}

// shapeRecords counts the records of a .shp file. Lengths in this format count words of two bytes.
func shapeRecords(path string) (int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	bad := errors.New("the .shp file is cut, or declares another size")
	if len(data) < 100 || binary.BigEndian.Uint32(data) != 9994 || 2*int64(binary.BigEndian.Uint32(data[24:])) != int64(len(data)) {
		return 0, bad
	}
	count, at := 0, int64(100)
	for ; at+8 <= int64(len(data)); count++ {
		at += 8 + 2*int64(binary.BigEndian.Uint32(data[at+4:]))
	}
	if at != int64(len(data)) {
		return 0, bad
	}
	return count, nil
}

// tableRecords checks that a .dbf file holds one whole record for each shape.
func tableRecords(path string, want int) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(data) < 32 {
		return errors.New("the .dbf file is cut")
	}
	count := int64(binary.LittleEndian.Uint32(data[4:]))
	size := int64(binary.LittleEndian.Uint16(data[8:])) + count*int64(binary.LittleEndian.Uint16(data[10:]))
	if count != int64(want) || int64(len(data)) < size {
		return errors.New("the .dbf file is cut, or does not hold one record for each shape")
	}
	return nil
}
