package reading

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func waitFor(t *testing.T, m *Manager, predicate func(Snapshot) bool) Snapshot {
	t.Helper()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	poll := time.NewTicker(5 * time.Millisecond)
	defer poll.Stop()
	for {
		s := m.Snapshot()
		if predicate(s) {
			return s
		}
		select {
		case <-deadline.C:
			t.Fatalf("condition did not converge: %+v", s)
		case <-poll.C:
		}
	}
}

func start(t *testing.T, m *Manager, c Config) Snapshot {
	t.Helper()
	s, err := m.Start(c)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestUnicodeDuplicateAndManual(t *testing.T) {
	m := New(nil)
	defer m.Close()
	native := "咲：　か\u3099、と。\r\n「待って」\t"
	s := start(t, m, Config{Work: "rain", Kind: "replay", Replay: []string{native, "咲：　が、と。\n「待って」\t"}, IntervalMS: 65})
	s = waitFor(t, m, func(s Snapshot) bool { return s.Counts.Duplicate == 1 && len(s.Lines) == 1 })
	if got := s.Lines[0].Text; got != native {
		t.Fatalf("original changed: %q", got)
	}
	for _, text := range []string{"\xff", "あ\x00", "　\n", strings.Repeat("文", 4097)} {
		m.receive(s.Token, text, true)
	}
	if got := m.Snapshot().Counts.Rejected; got != 4 {
		t.Fatalf("rejected = %d", got)
	}
	m.mu.Lock()
	m.lastAt = time.Now().Add(-duplicateWindow)
	m.mu.Unlock()
	m.receive(s.Token, native, true)
	s = waitFor(t, m, func(s Snapshot) bool { return len(s.Lines) == 2 })
	if s.Lines[1].Seq <= s.Lines[0].Seq {
		t.Fatal("local sequences must increase")
	}
	manual := start(t, m, Config{Work: "rain", Kind: "manual"})
	for range 2 {
		if err := m.Manual(manual.Token, native); err != nil {
			t.Fatal(err)
		}
	}
	s = waitFor(t, m, func(s Snapshot) bool { return len(s.Lines) == 2 })
	if s.Counts.Duplicate != 0 || s.Lines[0].Text != s.Lines[1].Text {
		t.Fatal("manual repeat suppressed")
	}
	t.Logf("normalization preserved original bytes; natural repetition and manual duplicates kept")
}

func TestPrefixTradeoff(t *testing.T) {
	cases := []struct {
		name         string
		lines        []string
		keptIfMerged int
	}{
		{"increment", []string{"彼", "彼女", "彼女は", "彼女は静かに", "彼女は静かに微笑んだ。"}, 1},
		{"independent prefix", []string{"待って", "待っている。"}, 1},
		{"OCR drift", []string{"部屋で聞いた。", "部屋で間いた。", "部屋で聞た。", "部屋で聞いた。"}, 4},
	}
	for _, c := range cases {
		for _, merge := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/merge=%t", c.name, merge), func(t *testing.T) {
				m := New(nil)
				defer m.Close()
				s := start(t, m, Config{Work: "rain", Kind: "replay", Replay: c.lines, IntervalMS: 50, Merge: merge})
				want := len(c.lines)
				if merge {
					want = c.keptIfMerged
				}
				s = waitFor(t, m, func(s Snapshot) bool { return s.Counts.Committed+s.Counts.Merged == uint64(len(c.lines)) })
				if len(s.Lines) != want || s.Lines[len(s.Lines)-1].Text != c.lines[len(c.lines)-1] {
					t.Fatalf("bad prefix result %+v", s)
				}
				t.Logf("input=%d kept=%d merged=%d final receive-to-commit=%s", len(c.lines), len(s.Lines), s.Counts.Merged, time.Duration(s.Lines[len(s.Lines)-1].Committed-s.Lines[len(s.Lines)-1].Received)*time.Microsecond)
			})
		}
	}
}

func TestQueueHistoryAndStop(t *testing.T) {
	m := New(nil)
	defer m.Close()
	s := start(t, m, Config{Work: "rain", Kind: "manual"})
	if err := m.Manual(s.Token, "時計"); err != nil {
		t.Fatal(err)
	}
	original := waitFor(t, m, func(s Snapshot) bool { return len(s.Lines) == 1 }).Lines[0]
	var senders sync.WaitGroup
	for j := range 8 {
		senders.Go(func() {
			for i := range 500 {
				if err := m.Manual(s.Token, fmt.Sprint(j, "・", i, strings.Repeat("甲", 1000))); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	senders.Wait()
	end := waitFor(t, m, func(s Snapshot) bool { return s.Queued == 0 && s.Counts.Committed+s.Counts.Dropped == 4001 })
	if end.Counts.Peak != QueueLimit || end.Counts.Dropped == 0 || end.Counts.Evicted == 0 || end.Bytes > HistoryBytes || len(end.Lines) > HistoryLimit || end.Lines[len(end.Lines)-1].Seq != 4001 {
		t.Fatalf("bounds violated: %+v, size=%d bytes=%d", end.Counts, len(end.Lines), end.Bytes)
	}
	if err := m.WithLine(original.Ref, original.Text, func() error { t.Fatal("evicted line saved"); return nil }); err == nil {
		t.Fatal("evicted line accepted")
	}
	stop := m.Stop()
	if stop.Generation <= s.Generation || stop.Status != "stopped" || len(stop.Lines) != len(end.Lines) {
		t.Fatal("stop should revoke ingress and retain history")
	}
	if err := m.Manual(s.Token, "古い"); err == nil {
		t.Fatal("stale submit accepted")
	}
	for _, line := range stop.Lines {
		if err := m.WithLine(line.Ref, line.Text, func() error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	switched := start(t, m, Config{Work: "clock", Kind: "manual"})
	if switched.Session == stop.Session || len(switched.Lines) != 0 {
		t.Fatal("work switch kept prior session")
	}
	if err := m.WithLine(stop.Lines[0].Ref, stop.Lines[0].Text, func() error { t.Fatal("foreign line saved"); return nil }); err == nil {
		t.Fatal("previous work line accepted")
	}
}

func TestEndpoint(t *testing.T) {
	for _, raw := range []string{"wss://127.0.0.1:36", "ws://192.0.2.1:80", "ws://127.0.0.1.nip.io:80",
		"ws://user@127.0.0.1:80", "ws://127.0.0.1", "ws://127.0.0.1:0", "ws://127.0.0.1:70000", "ws://0.0.0.0:80", "ws://[::]:80"} {
		if _, _, err := endpoint(raw + OriginPath); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
	if _, _, err := endpoint("ws://127.0.0.1:36"); err == nil {
		t.Fatal("accepted missing origin route")
	}
	for _, suffix := range []string{"?x", "?", "#other", "/", "%2F"} {
		if _, _, err := endpoint("ws://127.0.0.1:80" + OriginPath + suffix); err == nil {
			t.Errorf("accepted suffix %q", suffix)
		}
	}
	for _, raw := range []string{"ws://127.0.0.1:80", "ws://localhost:80", "ws://[::1]:80"} {
		if _, _, err := endpoint(raw + OriginPath); err != nil {
			t.Error(err)
		}
	}
}

func TestWebSocketCancellationAndReconnect(t *testing.T) {
	var active, peak, attempts atomic.Int32
	fail := make(chan struct{}, 1)
	// Unbuffered delivery lets the test control the server-side ordering.
	send := make(chan string)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != OriginPath {
			t.Error(r.URL.Path)
			http.NotFound(w, r)
			return
		}
		attempts.Add(1)
		count := active.Add(1)
		defer active.Add(-1)
		for prev := peak.Load(); count > prev; prev = peak.Load() {
			if peak.CompareAndSwap(prev, count) {
				break
			}
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		ctx := conn.CloseRead(r.Context())
		for {
			select {
			case <-ctx.Done():
				return
			case <-fail:
				return
			case data := <-send:
				if conn.Write(ctx, websocket.MessageText, []byte(data)) != nil {
					return
				}
			}
		}
	}))
	defer upstream.Close()
	m := New(nil)
	defer m.Close()
	a := Config{Work: "rain", Kind: "ws", URL: "ws" + strings.TrimPrefix(upstream.URL, "http") + OriginPath}
	s := start(t, m, a)
	waitFor(t, m, func(s Snapshot) bool { return s.Status == "connected" })
	select {
	case send <- "同じ接続":
	case <-time.After(time.Second):
		t.Fatal("publisher failed")
	}
	waitFor(t, m, func(s Snapshot) bool { return s.Counts.Committed == 1 })
	var starts sync.WaitGroup
	for range 15 {
		starts.Go(func() {
			same, err := m.Start(a)
			if err != nil || same.Token != s.Token {
				t.Errorf("duplicate start changed token: %v", err)
			}
		})
	}
	starts.Wait()
	if attempts.Load() != 1 {
		t.Fatalf("opened %d connections", attempts.Load())
	}
	fail <- struct{}{}
	waitFor(t, m, func(s Snapshot) bool { return s.Status == "reconnecting" && s.Gap })
	reconnected := waitFor(t, m, func(s Snapshot) bool { return s.Status == "connected" && s.Counts.Connections == 2 })
	if len(reconnected.Lines) != 1 {
		t.Fatal("reconnect lost history")
	}
	fail <- struct{}{}
	waitFor(t, m, func(s Snapshot) bool { return s.Status == "reconnecting" })
	b := a
	b.Work = "clock"
	second := start(t, m, b)
	m.receive(s.Token, "旧代からの遅延メッセージ", true)
	waitFor(t, m, func(s Snapshot) bool { return s.Status == "connected" })
	if got := m.Snapshot(); got.Token != second.Token || got.Counts.Received != 0 {
		t.Fatalf("late frame admitted %+v", got)
	}
	m.Stop()
	got := attempts.Load()
	time.Sleep(550 * time.Millisecond)
	if end := m.Snapshot(); end.Status != "stopped" || end.Counts.Received != 0 || attempts.Load() != got || active.Load() != 0 || peak.Load() != 1 {
		t.Fatalf("stop recovered a connection or overlapped peers: attempts %d -> %d active=%d peak=%d", got, attempts.Load(), active.Load(), peak.Load())
	}
}

func TestWebSocketFaultsAndRedirect(t *testing.T) {
	var accepted, redirectHits atomic.Int32
	redirectTarget := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirectHits.Add(1)
		http.Error(w, "unexpected redirect", http.StatusTeapot)
	}))
	defer redirectTarget.Close()
	reached := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch accepted.Add(1) {
		case 1:
			http.Redirect(w, r, redirectTarget.URL+OriginPath, http.StatusTemporaryRedirect)
		case 2:
			http.Error(w, "injected handshake failure", http.StatusServiceUnavailable)
		case 3:
			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer conn.CloseNow()
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			for _, frame := range []struct {
				kind websocket.MessageType
				text string
			}{
				{websocket.MessageText, "\xff"},
				{websocket.MessageBinary, "計測"},
				{websocket.MessageText, strings.Repeat("大", 6000)},
				{websocket.MessageText, "正常な原文"},
				{websocket.MessageText, strings.Repeat("大", 25000)},
			} {
				if err := conn.Write(ctx, frame.kind, []byte(frame.text)); err != nil {
					return
				}
			}
			<-conn.CloseRead(ctx).Done()
		case 4:
			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer conn.CloseNow()
			close(reached)
			<-conn.CloseRead(r.Context()).Done()
		}
	}))
	defer upstream.Close()
	m := New(nil)
	defer m.Close()
	start(t, m, Config{Work: "rain", Kind: "ws", URL: "ws" + strings.TrimPrefix(upstream.URL, "http") + OriginPath})
	select {
	case <-reached:
	case <-time.After(5 * time.Second):
		t.Fatal("failed to recover from injected faults")
	}
	s := waitFor(t, m, func(s Snapshot) bool { return s.Counts.Rejected >= 4 && s.Counts.Committed == 1 })
	if s.Counts.Rejected != 4 || s.Lines[0].Text != "正常な原文" || s.Counts.Attempts != 4 || !s.Gap || redirectHits.Load() != 0 {
		t.Fatalf("unexpected faults %+v", s)
	}
	m.Close()
	if _, err := m.Start(Config{Work: "rain", Kind: "manual"}); err == nil {
		t.Fatal("start after close succeeded")
	}
}

func TestSwitchSourceDuringHandshake(t *testing.T) {
	started := make(chan struct{})
	cancelled := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		close(cancelled)
	}))
	defer upstream.Close()
	m := New(nil)
	defer m.Close()
	s := start(t, m, Config{Work: "rain", Kind: "ws", URL: "ws" + strings.TrimPrefix(upstream.URL, "http") + OriginPath})
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("handshake not started")
	}
	end := start(t, m, Config{Work: "rain", Kind: "manual"})
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("handshake not cancelled")
	}
	if end.Session != s.Session || end.Generation <= s.Generation {
		t.Fatal("switch did not revoke old source")
	}
	m.receive(s.Token, "残ってはいけない", true)
	if err := m.Manual(end.Token, "新しい原文"); err != nil {
		t.Fatal(err)
	}
	snapshot := waitFor(t, m, func(s Snapshot) bool { return s.Counts.Committed == 1 })
	if snapshot.Counts.Received != 1 || snapshot.Lines[0].Text != "新しい原文" {
		t.Fatal("old source entered new snapshot")
	}
	if err := m.WithLine(snapshot.Lines[0].Ref, "違う語", func() error { return errors.New("wrong commit") }); err == nil || err.Error() == "wrong commit" {
		t.Fatal("matching reference allowed wrong sentence")
	}
}

func TestRapidConcurrentOperations(t *testing.T) {
	m := New(nil)
	defer m.Close()
	var operations sync.WaitGroup
	for i := range 10 {
		operations.Go(func() {
			for j := range 25 {
				work := "rain"
				if (i+j)%2 == 0 {
					work = "clock"
				}
				s, err := m.Start(Config{Work: work, Kind: "manual"})
				if err != nil {
					t.Error(err)
					return
				}
				_ = m.Manual(s.Token, work)
				s = m.Snapshot()
				for _, line := range s.Lines {
					if line.Token != s.Token || line.Text != s.Work {
						t.Errorf("crossing: %v, line=%v", s.Token, line)
					}
				}
				if j%4 == 0 {
					m.Stop()
				}
			}
		})
	}
	operations.Wait()
}

func BenchmarkIngress(b *testing.B) {
	m := New(nil)
	defer m.Close()
	s, err := m.Start(Config{Work: "rain", Kind: "manual"})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		_ = m.Manual(s.Token, "雨音に紛れて、扉が開いた。")
	}
}

func TestPinnedLineSurvivesEvictionAndRevokes(t *testing.T) {
	m := New(nil)
	defer m.Close()
	s := start(t, m, Config{Work: "rain", Kind: "manual"})
	if err := m.Manual(s.Token, "最初の原文。"); err != nil {
		t.Fatal(err)
	}
	line := waitFor(t, m, func(s Snapshot) bool { return len(s.Lines) == 1 }).Lines[0]
	if err := m.PinLine(line.Ref, line.Text); err != nil {
		t.Fatal(err)
	}
	for i := range 48 {
		if err := m.Manual(s.Token, fmt.Sprint(i, strings.Repeat("甲", 2000))); err != nil {
			t.Fatal(err)
		}
	}
	end := waitFor(t, m, func(s Snapshot) bool { return s.Counts.Committed == 49 })
	if end.Counts.Evicted == 0 || end.Lines[0].Seq <= line.Seq {
		t.Fatal("original line not evicted")
	}
	commits := 0
	commit := func() error { commits++; return nil }
	if err := m.WithLine(line.Ref, line.Text, commit); err != nil || commits != 1 {
		t.Fatalf("pinned context could not save: %v", err)
	}
	if err := m.WithLine(line.Ref, end.Lines[0].Text, commit); err == nil {
		t.Fatal("different sentence used the pinned ref")
	}
	start(t, m, Config{Work: "clock", Kind: "manual"})
	if err := m.WithLine(line.Ref, line.Text, commit); err == nil || commits != 1 {
		t.Fatal("pin survived a generation change")
	}
}

func TestInvalidPastePreservesCurrentSource(t *testing.T) {
	m := New(nil)
	defer m.Close()
	s := start(t, m, Config{Work: "rain", Kind: "replay", Replay: []string{"扉の向こうに雨が降っていた。", "灯りが揺れた。"}, IntervalMS: 65})
	for _, text := range []string{"　", "\x00", strings.Repeat("雪", 4097)} {
		if _, err := m.Paste("clock", text); err == nil {
			t.Fatal("invalid paste accepted")
		}
	}
	current := waitFor(t, m, func(s Snapshot) bool { return len(s.Lines) == 2 })
	if current.Token != s.Token || current.Kind != "replay" {
		t.Fatal("invalid paste changed source")
	}
	if _, err := m.Paste("clock", "明日は晴れる。"); err != nil {
		t.Fatal(err)
	}
	pasted := waitFor(t, m, func(s Snapshot) bool { return s.Kind == "manual" && len(s.Lines) == 1 })
	if pasted.Token == s.Token || pasted.Work != "clock" || pasted.Lines[0].Text != "明日は晴れる。" {
		t.Fatal("valid paste didn't enter the manual session")
	}
}
