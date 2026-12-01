package launch

import (
	"errors"
	"log"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

func loadSystemInterruptClocks(source string) (interruptCounter, interruptCounter, error) {
	// A bare API set contract name allows Windows to route the virtual DLL.
	// NewLazySystemDLL constrains filesystem lookup to System32.
	module := windows.NewLazySystemDLL(source)
	uptime, awake := module.NewProc(interruptTimeProc), module.NewProc(awakeTimeProc)
	if err := errors.Join(uptime.Find(), awake.Find()); err != nil {
		return nil, nil, err
	}
	read := func(proc *windows.LazyProc) interruptCounter {
		return func() uint64 {
			var ticks uint64
			// VOID with an out PULONGLONG. Call's registers and LastError
			// are irrelevant and can contain unrelated values.
			proc.Call(uintptr(unsafe.Pointer(&ticks)))
			return ticks
		}
	}
	return read(uptime), read(awake), nil
}

var windowsInterruptClocks = sync.OnceValue(func() interruptClocks {
	clocks, err := resolveInterruptClocks(loadSystemInterruptClocks)
	if err != nil {
		log.Printf("Windows play clock unavailable: %v", err)
	} else {
		log.Printf("Windows play clock source: %s", clocks.source)
	}
	return clocks
})

func nativePlayClock() playSample { return windowsInterruptClocks().sample() }
