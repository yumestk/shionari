package launch

import (
	"time"
	"unsafe"
)

var (
	queryInterruptTime = kernel32.NewProc("QueryInterruptTimePrecise")
	queryAwakeTime     = kernel32.NewProc("QueryUnbiasedInterruptTimePrecise")
)

func nativePlayClock() playSample {
	if queryInterruptTime.Find() != nil || queryAwakeTime.Find() != nil {
		return playSample{}
	}
	var uptime, awake uint64
	queryInterruptTime.Call(uintptr(unsafe.Pointer(&uptime)))
	queryAwakeTime.Call(uintptr(unsafe.Pointer(&awake)))
	return playSample{
		utc: time.Now().UnixMilli(), uptime: time.Duration(uptime) * 100,
		awake: time.Duration(awake) * 100, valid: true,
	}
}
