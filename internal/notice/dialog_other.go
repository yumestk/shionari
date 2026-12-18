//go:build !windows

package notice

import "log"

func Message(message string, failed bool) { log.Print(message) }

func ConfirmNew() bool { return false }
