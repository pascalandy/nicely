package client

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// pictureName starts a tag that holds a picture, in any case.
const pictureName = "METADATA_BLOCK_PICTURE="

func isPicture(tag string) bool {
	return len(tag) >= len(pictureName) && strings.EqualFold(tag[:len(pictureName)], pictureName)
}

// pictureText gives the text that opusinfo prints for a tag with a picture, as src/opusinfo.c of tag v0.2 does.
// Its description can hold any text. Another block gives false.
func pictureText(tag string) (string, bool) {
	if !isPicture(tag) {
		return "", false
	}
	block, err := base64.StdEncoding.DecodeString(tag[len(pictureName):])
	ok := err == nil
	number := func() (n uint32) {
		if ok = ok && len(block) >= 4; ok {
			n, block = binary.BigEndian.Uint32(block), block[4:]
		}
		return n
	}
	text := func() (s string) {
		if n := int64(number()); ok && n <= int64(len(block)) {
			s, block = string(block[:n]), block[n:]
			return s
		}
		ok = false
		return ""
	}
	kind, media, description := number(), text(), text()
	line := fmt.Sprintf("%s%d|%s|%s|%dx%dx%d", tag[:len(pictureName)], kind, media, description, number(), number(), number())
	if colors := number(); colors > 0 {
		line += fmt.Sprintf("/%d", colors)
	}
	data := text()
	if media == "-->" {
		return line + "|" + data, ok
	}
	return line + fmt.Sprintf("|<%d bytes of image data>", len(data)), ok
}

// pictures turns each --picture value into a full specification of opusenc, and gives the paths of the files.
// A value is a path, or [TYPE]|[MEDIA-TYPE]|[DESCRIPTION]|[SIZE]|PATH.
func (o EncodeOptions) pictures() (specs, paths []string, err error) {
	icons := map[int]bool{}
	for _, value := range o.Pictures {
		kind, description, path := 3, "", value
		if _, err := os.Lstat(value); err != nil && strings.Contains(value, "|") {
			parts := strings.SplitN(value, "|", 5)
			if len(parts) < 5 {
				return nil, nil, usage("picture", "%s has fewer than 5 parts", value)
			}
			if parts[1] == "-->" {
				return nil, nil, usage("picture", "opusenc attaches no link to a picture")
			}
			if parts[0] != "" {
				if kind, err = strconv.Atoi(parts[0]); err != nil || kind < 0 || kind > 20 {
					return nil, nil, usage("picture", "%s is not a picture type from 0 to 20", parts[0])
				}
			}
			description, path = parts[2], parts[4]
		}
		if (kind == 1 || kind == 2) && icons[kind] {
			return nil, nil, usage("picture", "a file holds only one picture of type %d", kind)
		}
		icons[kind] = true
		if platform.CheckRegularInput(path) != nil {
			return nil, nil, &FileError{CodePictureInvalid, path, "picture"}
		}
		specs = append(specs, "--picture="+strconv.Itoa(kind)+"||"+description+"||"+path)
		paths = append(paths, path)
	}
	return specs, paths, nil
}
