package reading

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func publisherProcess(t *testing.T, mode string, rate, count int) string {
	t.Helper()
	bin := os.Getenv("SHIONARI_SPIKE_PUBLISHER")
	if bin == "" {
		t.Skip("set SHIONARI_SPIKE_PUBLISHER to the compiled loopback publisher")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	cmd := exec.CommandContext(ctx, bin, "-mode="+mode, fmt.Sprintf("-rate=%d", rate), fmt.Sprintf("-count=%d", count))
	out, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); _ = cmd.Wait() })
	type ready struct {
		Address string `json:"address"`
	}
	lines := bufio.NewScanner(out)
	header := make(chan ready, 1)
	go func() {
		defer close(header)
		if lines.Scan() {
			var row ready
			if json.Unmarshal(lines.Bytes(), &row) == nil {
				header <- row
			}
		}
		for lines.Scan() {
		} // Drain the producer's per-frame evidence log.
	}()
	select {
	case row := <-header:
		if row.Address != "" {
			return "ws://" + row.Address + OriginPath
		}
		t.Fatal("publisher did not emit a readiness record")
	case <-ctx.Done():
		t.Fatal("publishing process did not become ready")
	}
	return ""
}

func TestIndependentPublisherModes(t *testing.T) {
	cases := []struct {
		name        string
		rate, count int
		accept      func(Snapshot) bool
	}{
		{"duplicate", 20, 4, func(s Snapshot) bool { return s.Counts.Duplicate == 2 && s.Counts.Committed == 2 }},
		{"increment", 20, 5, func(s Snapshot) bool {
			return s.Counts.Committed == 5 && strings.HasPrefix(s.Lines[4].Text, "彼女は静かに")
		}},
		{"ocr", 20, 4, func(s Snapshot) bool { return s.Counts.Committed == 4 }},
		{"invalid", 10, 4, func(s Snapshot) bool { return s.Counts.Rejected == 3 && s.Counts.Committed == 1 }},
		{"large", 10, 4, func(s Snapshot) bool {
			return s.Counts.Rejected == 2 && s.Counts.Connections >= 2 && s.Counts.Committed >= 1
		}},
		{"handshake", 10, 2, func(s Snapshot) bool {
			return s.Status == "reconnecting" && s.Counts.Attempts >= 2 && s.Counts.Connections == 0
		}},
		{"disconnect", 20, 6, func(s Snapshot) bool { return s.Counts.Committed == 6 && s.Gap && s.Counts.Connections >= 2 }},
		{"slow", 2, 1, func(s Snapshot) bool { return s.Counts.Committed == 1 && !s.Gap }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			endpoint := publisherProcess(t, tc.name, tc.rate, tc.count)
			m := New(nil)
			defer m.Close()
			start(t, m, Config{Work: "rain", Kind: "ws", URL: endpoint})
			s := waitFor(t, m, tc.accept)
			t.Logf("received=%d committed=%d rejected=%d duplicate=%d connectionAttempts=%d connections=%d",
				s.Counts.Received, s.Counts.Committed, s.Counts.Rejected, s.Counts.Duplicate, s.Counts.Attempts, s.Counts.Connections)
		})
	}
}

func TestIndependentPublisherConnectionCap(t *testing.T) {
	address := publisherProcess(t, "concurrent", 1, 0)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	results := make(chan *websocket.Conn, 10)
	for range 10 {
		go func() {
			conn, _, _ := websocket.Dial(ctx, address, nil)
			results <- conn
		}()
	}
	opened := 0
	for range 10 {
		if conn := <-results; conn != nil {
			opened++
			defer conn.CloseNow()
		}
	}
	if opened != 4 {
		t.Fatalf("publisher opened %d concurrent sockets, want 4", opened)
	}
}
