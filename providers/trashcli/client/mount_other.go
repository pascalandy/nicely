//go:build !linux

package client

// mountOf finds nothing here. These systems have no bind mount, so the device check is enough.
func mountOf(string) (mount, error) { return mount{}, nil }
