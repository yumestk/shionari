package launch

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestResolveInterruptClocks(t *testing.T) {
	kernel32, kernelbase := "kernel32.dll", "kernelbase.dll"
	unavailable := errors.New("procedure not found")
	tests := []struct {
		name, source string
		partial      string
		attempts     []string
	}{
		{"API set", realtimeAPISet, "", []string{realtimeAPISet}},
		{"kernel32 fallback", kernel32, "", []string{realtimeAPISet, kernel32}},
		{"kernelbase fallback", kernelbase, realtimeAPISet, []string{realtimeAPISet, kernel32, kernelbase}},
		{"partial pair rejected", "", realtimeAPISet, []string{realtimeAPISet, kernel32, kernelbase}},
		{"all unavailable", "", "", []string{realtimeAPISet, kernel32, kernelbase}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var attempts []string
			uptime := func() uint64 { return 20_000_001 }
			awake := func() uint64 { return 10_000_002 }
			clocks, err := resolveInterruptClocks(func(source string) (interruptCounter, interruptCounter, error) {
				attempts = append(attempts, source)
				switch source {
				case tt.source:
					return uptime, awake, nil
				case tt.partial:
					return func() uint64 {
						t.Error("read from a partial clock pair")
						return 0
					}, nil, nil
				default:
					return nil, nil, unavailable
				}
			})
			if !reflect.DeepEqual(attempts, tt.attempts) || clocks.source != tt.source {
				t.Fatalf("attempts %v, selected %q", attempts, clocks.source)
			}
			sample := clocks.sample()
			if tt.source == "" {
				if err == nil || sample.valid {
					t.Fatalf("incomplete clocks yielded a sample: %+v %v", sample, err)
				}
				for _, source := range tt.attempts {
					if !strings.Contains(err.Error(), source) {
						t.Errorf("diagnostic missing %s: %v", source, err)
					}
				}
				return
			}
			if err != nil || !sample.valid || sample.uptime != 2*time.Second+100*time.Nanosecond ||
				sample.awake != time.Second+200*time.Nanosecond {
				t.Fatalf("expected precise 100 ns conversion: %+v %v", sample, err)
			}
		})
	}
}

func TestUnavailableClockLeavesRunningJobAndNoPlayTime(t *testing.T) {
	lib := openTestLibrary(t, t.TempDir())
	game := &fakeJob{count: 1}
	platform := gamePlatform(31, game)
	clock := newManualPlayClock()
	clock.point.valid = false
	s := playTestService(t, lib, platform, clock)
	work := createTestWork(t, lib, "fixture")
	startPlayFixture(t, s, work.ID)
	clock.advance(t, 6, s)
	status := testStatus(t, s, work.ID)
	if status.State != Running || !status.PlayClockUnavailable {
		t.Fatalf("expected running Job with unavailable timing: %+v", status)
	}
	game.update(0, nil)
	requireState(t, s, work.ID, Idle)
	if history := playHistory(t, lib, work.ID); history.Current != nil || len(history.History) != 0 || history.SettledMs != 0 {
		t.Fatalf("invalid clock produced play history: %+v", history)
	}
}
