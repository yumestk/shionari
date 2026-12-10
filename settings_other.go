//go:build !darwin && !windows

package main

import "errors"

func revealDirectory(string) error {
	return errors.New("opening the data directory is not supported on this platform")
}
