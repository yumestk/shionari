//go:build !windows

package launch

import "github.com/yumestk/shionari/internal/library"

func nativePlatform() platform { return nil }

func nativePlayClock() playSample { return playSample{} }

func inspectProcess(library.ProcessIdentity, bool) (library.PlayBinding, bool) {
	return library.PlayBinding{}, false
}
