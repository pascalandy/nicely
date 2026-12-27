//go:build !linux && !darwin

package client

import "errors"

func publishDir(_, _ string) error { return errors.ErrUnsupported }
