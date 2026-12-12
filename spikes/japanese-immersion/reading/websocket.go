package reading

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"time"

	"github.com/coder/websocket"
)

const OriginPath = "/api/ws/text/origin"

func endpoint(raw string) (string, string, error) {
	bad := errors.New("只接受端口明确的本机 ws:// 地址与原文接口")
	if len(raw) > 256 {
		return "", "", bad
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "ws" || u.Path != OriginPath || u.RawPath != "" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", "", bad
	}
	host := u.Hostname()
	if host == "localhost" {
		host = "127.0.0.1"
	}
	ip, err := netip.ParseAddr(host)
	port, portErr := strconv.ParseUint(u.Port(), 10, 16)
	if err != nil || portErr != nil || port == 0 || ip.Zone() != "" || !ip.IsLoopback() {
		return "", "", bad
	}
	target := net.JoinHostPort(ip.String(), strconv.FormatUint(port, 10))
	return "ws://" + target + OriginPath, target, nil
}

func runWS(ctx context.Context, raw string, m *Manager, token Token) {
	address, target, err := endpoint(raw)
	if err != nil {
		return
	}
	dial := &net.Dialer{Timeout: time.Second}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if addr != target {
				return nil, errors.New("本机端点已变更")
			}
			return dial.DialContext(ctx, network, target)
		},
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	backoff := 250 * time.Millisecond
	for ctx.Err() == nil {
		m.update(token, func(s *Snapshot) { s.Counts.Attempts++ })
		dialCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
		conn, _, err := websocket.Dial(dialCtx, address, &websocket.DialOptions{HTTPClient: client})
		cancel()
		if err == nil {
			conn.SetReadLimit(MaxWire)
			m.update(token, func(s *Snapshot) { s.Status = "connected"; s.Counts.Connections++ })
			connectedAt := time.Now()
			for {
				kind, raw, err := conn.Read(ctx)
				if err != nil {
					if websocket.CloseStatus(err) == websocket.StatusMessageTooBig || errors.Is(err, websocket.ErrMessageTooBig) {
						m.receive(token, "", false)
					}
					break
				}
				m.receive(token, string(raw), kind == websocket.MessageText)
			}
			_ = conn.CloseNow()
			if time.Since(connectedAt) > 2*time.Second {
				backoff = 250 * time.Millisecond
			}
		}
		if ctx.Err() != nil {
			return
		}
		m.update(token, func(s *Snapshot) { s.Status = "reconnecting"; s.Gap = s.Gap || s.Counts.Connections > 0 })
		if !sleep(ctx, backoff) {
			return
		}
		backoff = min(backoff*2, 2*time.Second)
	}
}
