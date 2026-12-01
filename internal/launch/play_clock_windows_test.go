package launch

import (
	"testing"
	"time"
)

func TestNativePlayClockSmoke(t *testing.T) {
	clocks := windowsInterruptClocks()
	if clocks.source == "" {
		t.Fatal("Windows interrupt clock pair unavailable; see module diagnostics")
	}
	if clocks.source != realtimeAPISet {
		if _, _, err := loadSystemInterruptClocks(realtimeAPISet); err != nil {
			t.Logf("API set via NewLazySystemDLL: unresolved (%v)", err)
		} else {
			t.Fatal("API set resolves successfully but was not selected")
		}
	} else {
		t.Log("API set via NewLazySystemDLL: resolved")
	}
	start := time.Now()
	first := nativePlayClock()
	time.Sleep(100 * time.Millisecond)
	second := nativePlayClock()
	interval := time.Since(start)
	uptime, awake := second.uptime-first.uptime, second.awake-first.awake
	t.Logf("clock source=%s; first (100ns) uptime=%d awake=%d; second (100ns) uptime=%d awake=%d; deltas uptime=%v awake=%v reference=%v",
		clocks.source, first.uptime/interruptTimeUnit, first.awake/interruptTimeUnit,
		second.uptime/interruptTimeUnit, second.awake/interruptTimeUnit, uptime, awake, interval)
	if !first.valid || !second.valid || first.uptime <= 0 || first.awake <= 0 ||
		uptime < 50*time.Millisecond || awake < 50*time.Millisecond ||
		!within(uptime-interval, 100*time.Millisecond) || !within(awake-interval, 100*time.Millisecond) {
		t.Fatal("invalid or implausible native clock readings")
	}
}
