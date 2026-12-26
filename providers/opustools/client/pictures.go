package client

import (
	"os"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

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
