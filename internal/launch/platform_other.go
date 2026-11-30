//go:build !windows

package launch

func nativePlatform() platform { return nil }
