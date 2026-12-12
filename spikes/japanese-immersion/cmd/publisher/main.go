// Publisher emits only original synthetic dialogue on a loopback listener.
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/coder/websocket"
	"github.com/yumestk/shionari-immersion-spike/reading"
)

//go:embed dialogue.txt
var dialogueText string

var dialogue = strings.Split(strings.TrimSpace(dialogueText), "\n")

func main() {
	bind := flag.String("listen", "127.0.0.1:0", "literal loopback host and port")
	mode := flag.String("mode", "normal", "normal, duplicate, increment, ocr, burst, disconnect, handshake, large, invalid, slow, concurrent")
	rate := flag.Int("rate", 2, "nominal messages per second")
	count := flag.Int("count", 0, "messages across all connections, zero for continuous")
	start := flag.Int64("start", 0, "required minimum Unix epoch in milliseconds before first send")
	base := flag.Int64("base", 0, "first synthetic marker offset")
	flag.Parse()
	host, port, err := net.SplitHostPort(*bind)
	ip, ipErr := netip.ParseAddr(host)
	_, portErr := strconv.ParseUint(port, 10, 16)
	if err != nil || ipErr != nil || portErr != nil || !ip.IsLoopback() || ip.Zone() != "" || *rate < 1 || *rate > 1000 || *count < 0 || *base < 0 {
		log.Fatal("choose a literal loopback address, a valid port and rate 1–1000")
	}
	switch *mode {
	case "normal", "duplicate", "increment", "ocr", "burst", "disconnect", "handshake", "large", "invalid", "slow", "concurrent":
	default:
		log.Fatal("unknown mode")
	}
	ln, err := net.Listen("tcp", *bind)
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	output := json.NewEncoder(os.Stdout)
	var outputMu sync.Mutex
	record := func(event map[string]any) {
		outputMu.Lock()
		defer outputMu.Unlock()
		if err := output.Encode(event); err != nil {
			log.Fatal(err)
		}
	}
	record(map[string]any{"event": "ready", "address": ln.Addr().String(), "atUs": time.Now().UnixMicro(), "mode": *mode, "rate": *rate, "count": *count})
	var serial, nextConn atomic.Int64
	maxClients := 1
	if *mode == "concurrent" {
		maxClients = 4
	}
	slots := make(chan struct{}, maxClients)
	server := &http.Server{ReadHeaderTimeout: time.Second}
	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != reading.OriginPath {
			http.NotFound(w, r)
			return
		}
		if *mode == "handshake" {
			record(map[string]any{"event": "denied", "atUs": time.Now().UnixMicro()})
			http.Error(w, "injected handshake failure", http.StatusServiceUnavailable)
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			http.Error(w, "publisher is busy", http.StatusServiceUnavailable)
			return
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		connection := nextConn.Add(1)
		record(map[string]any{"event": "connected", "connection": connection, "atUs": time.Now().UnixMicro()})
		defer func() {
			record(map[string]any{"event": "closed", "connection": connection, "atUs": time.Now().UnixMicro()})
		}()
		clientCtx := conn.CloseRead(ctx)
		if *start > 0 && !wait(clientCtx, time.Until(time.UnixMilli(*start))) {
			return
		}
		interval := time.Second / time.Duration(*rate)
		batch := 1
		if *mode == "burst" {
			batch = *rate
			interval = time.Second
		}
		if *mode == "slow" {
			interval = 2 * time.Second
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-clientCtx.Done():
				return
			case <-ticker.C:
				for range batch {
					index := serial.Add(1)
					if *count > 0 && index > int64(*count) {
						<-clientCtx.Done()
						return
					}
					marker := *base + index
					line := fmt.Sprintf("%s〔%d〕", dialogue[(index-1)%int64(len(dialogue))], marker)
					kind := websocket.MessageText
					switch *mode {
					case "duplicate":
						line = fmt.Sprintf("%s〔%d〕", dialogue[0], (index+1)/2)
					case "increment":
						steps := []string{"彼", "彼女", "彼女は", "彼女は静かに", "彼女は静かに微笑んだ。"}
						line = steps[(index-1)%int64(len(steps))]
					case "ocr":
						steps := []string{"部屋で聞いた。", "部屋で間いた。", "部屋で聞た。", "部屋で聞いた。"}
						line = steps[(index-1)%int64(len(steps))]
					case "large":
						if index == 1 {
							line = strings.Repeat("あ", 6000)
						}
						if index == 2 {
							line = strings.Repeat("あ", 24000)
						}
					case "invalid":
						if index == 1 {
							line = "\xff\xfe"
						}
						if index == 2 {
							line = "制御\x00文字"
						}
						if index == 3 {
							kind = websocket.MessageBinary
						}
					}
					writeCtx, stop := context.WithTimeout(clientCtx, 2*time.Second)
					now := time.Now().UnixMicro()
					err := conn.Write(writeCtx, kind, []byte(line))
					stop()
					if err != nil {
						return
					}
					record(map[string]any{"event": "send", "id": marker, "atUs": now, "connection": connection, "bytes": len(line)})
					if *mode == "disconnect" && index%3 == 0 {
						return
					}
				}
			}
		}
	})
	go func() { <-ctx.Done(); _ = server.Close() }()
	if err := server.Serve(ln); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func wait(ctx context.Context, timeout time.Duration) bool {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
