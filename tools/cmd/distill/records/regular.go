package records

import "errors"

var ErrRegularFile = errors.New("deliver a regular file")

// ReadError preserves the existing diagnostic unless the file is not regular.
func ReadError(err error, fallback string) string {
	if errors.Is(err, ErrRegularFile) {
		return err.Error()
	}
	return fallback
}
