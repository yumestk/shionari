package launch

import (
	"errors"
	"fmt"
	"time"
)

const (
	realtimeAPISet    = "api-ms-win-core-realtime-l1-1-1.dll"
	interruptTimeProc = "QueryInterruptTimePrecise"
	awakeTimeProc     = "QueryUnbiasedInterruptTimePrecise"
	interruptTimeUnit = 100 * time.Nanosecond
)

type interruptCounter func() uint64

type interruptClocks struct {
	source        string
	uptime, awake interruptCounter
}

func resolveInterruptClocks(load func(string) (interruptCounter, interruptCounter, error)) (interruptClocks, error) {
	var diagnostics []error
	for _, source := range [...]string{realtimeAPISet, "kernel32.dll", "kernelbase.dll"} {
		uptime, awake, err := load(source)
		if err == nil && uptime != nil && awake != nil {
			return interruptClocks{source: source, uptime: uptime, awake: awake}, nil
		}
		if err == nil {
			err = errors.New("missing one or both Precise counters")
		}
		diagnostics = append(diagnostics, fmt.Errorf("%s: %w", source, err))
	}
	return interruptClocks{}, errors.Join(diagnostics...)
}

func (clocks interruptClocks) sample() playSample {
	if clocks.uptime == nil || clocks.awake == nil {
		return playSample{}
	}
	uptime, awake := clocks.uptime(), clocks.awake()
	return playSample{
		utc: time.Now().UnixMilli(), uptime: time.Duration(uptime) * interruptTimeUnit,
		awake: time.Duration(awake) * interruptTimeUnit, valid: true,
	}
}
