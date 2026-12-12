package reading

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const (
	MaxText         = 16 * 1024
	MaxWire         = 64 * 1024
	QueueLimit      = 64
	HistoryLimit    = 80
	HistoryBytes    = 128 * 1024
	duplicateWindow = 350 * time.Millisecond
	prefixWindow    = 85 * time.Millisecond
)

type Config struct {
	Work       string   `json:"work"`
	Kind       string   `json:"kind"`
	URL        string   `json:"url"`
	Replay     []string `json:"replay,omitempty"`
	IntervalMS int      `json:"intervalMs,omitempty"`
	Merge      bool     `json:"merge,omitempty"`
}

type Token struct {
	Session    uint64 `json:"session"`
	Generation uint64 `json:"generation"`
}

type Ref struct {
	Token
	Seq uint64 `json:"seq"`
}

type Line struct {
	Ref
	Text      string `json:"text"`
	Received  int64  `json:"receivedUs"`
	Committed int64  `json:"committedUs"`
}

type Counts struct {
	Received    uint64 `json:"received"`
	Committed   uint64 `json:"committed"`
	Duplicate   uint64 `json:"duplicate"`
	Rejected    uint64 `json:"rejected"`
	Dropped     uint64 `json:"dropped"`
	Evicted     uint64 `json:"evicted"`
	Merged      uint64 `json:"merged"`
	Peak        int    `json:"peak"`
	Attempts    uint64 `json:"attempts"`
	Connections uint64 `json:"connections"`
}

type Snapshot struct {
	Token
	Revision uint64 `json:"revision"`
	Work     string `json:"work"`
	Kind     string `json:"kind"`
	Status   string `json:"status"`
	Gap      bool   `json:"gap"`
	Counts   Counts `json:"counts"`
	Lines    []Line `json:"lines"`
	Queued   int    `json:"queued"`
	Bytes    int    `json:"bytes"`
}

type Manager struct {
	timings    []int64
	lifecycle  sync.Mutex
	mu         sync.Mutex
	s          Snapshot
	config     Config
	active     bool
	closed     bool
	cancel     context.CancelFunc
	sourceDone chan struct{}
	done       chan struct{}
	workerDone chan struct{}
	notify     func(uint64)
	queue      [QueueLimit]Line
	head, size int
	last       string
	lastAt     time.Time
	prefix     *Line
	pinned     Line
}

func New(notify func(uint64)) *Manager {
	m := &Manager{done: make(chan struct{}), workerDone: make(chan struct{}), notify: notify}
	m.s.Status = "stopped"
	go m.run()
	return m
}

func validate(c Config) error {
	if c.Work != "rain" && c.Work != "clock" {
		return errors.New("请选择实验作品")
	}
	switch c.Kind {
	case "manual":
		return nil
	case "replay":
		if len(c.Replay) == 0 || len(c.Replay) > 80 || c.IntervalMS < 50 || c.IntervalMS > 60000 {
			return errors.New("回放需包含 1–80 句，间隔须在 50–60000 ms 内")
		}
		total := 0
		for _, line := range c.Replay {
			total += len(line)
			if !valid(line) || total > HistoryBytes {
				return errors.New("回放文本超限或格式无效")
			}
		}
		return nil
	case "ws":
		_, _, err := endpoint(c.URL)
		return err
	default:
		return errors.New("未识别的文本来源")
	}
}

func (m *Manager) Start(c Config) (Snapshot, error) {
	if err := validate(c); err != nil {
		return m.Snapshot(), err
	}
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	return m.startLocked(c)
}

func (m *Manager) Paste(work, text string) (Snapshot, error) {
	config := Config{Work: work, Kind: "manual"}
	if !valid(text) {
		return m.Snapshot(), errors.New("请输入含内容的 UTF-8 原文，最多 4096 字符")
	}
	if err := validate(config); err != nil {
		return m.Snapshot(), err
	}
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	s, err := m.startLocked(config)
	if err != nil {
		return s, err
	}
	return s, m.Manual(s.Token, text)
}

func (m *Manager) startLocked(c Config) (Snapshot, error) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return Snapshot{}, errors.New("阅读窗已关闭")
	}
	if m.active && c.Work == m.config.Work && c.Kind == m.config.Kind && c.URL == m.config.URL &&
		c.Merge == m.config.Merge && c.IntervalMS == m.config.IntervalMS && slices.Equal(c.Replay, m.config.Replay) {
		m.mu.Unlock()
		return m.Snapshot(), nil
	}
	m.revokeLocked()
	session := m.s.Session
	if c.Work != m.s.Work {
		session++
	}
	m.s = Snapshot{Token: Token{Session: session, Generation: m.s.Generation}, Revision: m.s.Revision, Work: c.Work, Kind: c.Kind, Status: "reading"}
	m.active = true
	c.Replay = slices.Clone(c.Replay)
	m.config = c
	m.last = ""
	token := m.s.Token
	if c.Kind == "ws" {
		m.s.Status = "connecting"
	}
	m.mu.Unlock()
	m.joinSource()
	if c.Kind != "manual" {
		ctx, cancel := context.WithCancel(context.Background())
		m.cancel = cancel
		m.sourceDone = make(chan struct{})
		go func(done chan struct{}) {
			defer close(done)
			if c.Kind == "ws" {
				runWS(ctx, c.URL, m, token)
				return
			}
			for i, line := range c.Replay {
				if i > 0 && !sleep(ctx, time.Duration(c.IntervalMS)*time.Millisecond) {
					return
				}
				m.receive(token, line, true)
			}
			m.update(token, func(s *Snapshot) { s.Status = "finished" })
		}(m.sourceDone)
	}
	return m.Snapshot(), nil
}

func (m *Manager) revokeLocked() {
	m.active = false
	m.s.Generation++
	m.s.Revision++
	clear(m.queue[:])
	m.head, m.size = 0, 0
	m.prefix = nil
	m.pinned = Line{}
	m.timings = m.timings[:0]
}

func (m *Manager) joinSource() {
	if m.cancel != nil {
		m.cancel()
		<-m.sourceDone
		m.cancel = nil
	}
}

func (m *Manager) Stop() Snapshot {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	m.mu.Lock()
	if m.active {
		m.revokeLocked()
		m.s.Status = "stopped"
		for i := range m.s.Lines {
			m.s.Lines[i].Token = m.s.Token
		}
	}
	m.mu.Unlock()
	m.joinSource()
	return m.Snapshot()
}

func (m *Manager) Close() {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	m.revokeLocked()
	m.mu.Unlock()
	m.joinSource()
	close(m.done)
	<-m.workerDone
}

func (m *Manager) Snapshot() Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.s
	s.Lines = append([]Line{}, s.Lines...)
	s.Queued = m.size
	return s
}

// PinLine retains one validated lookup context in addition to the history ring.
func (m *Manager) PinLine(ref Ref, text string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	line, err := m.findLineLocked(ref, text)
	if err != nil {
		return err
	}
	m.pinned = line
	return nil
}

func (m *Manager) Current(token Token) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return !m.closed && token == m.s.Token
}

func (m *Manager) findLineLocked(ref Ref, text string) (Line, error) {
	if !m.closed && ref.Token == m.s.Token && ref.Seq != 0 {
		if m.pinned.Ref == ref && m.pinned.Text == text {
			return m.pinned, nil
		}
		for _, line := range m.s.Lines {
			if line.Ref == ref && line.Text == text {
				return line, nil
			}
		}
	}
	return Line{}, errors.New("原句已离开当前阅读会话，请重新查词")
}

// WithLine serializes a short save commit against work/source changes.
func (m *Manager) WithLine(ref Ref, text string, commit func() error) error {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	m.mu.Lock()
	_, err := m.findLineLocked(ref, text)
	m.mu.Unlock()
	if err != nil {
		return err
	}
	return commit()
}

func (m *Manager) Manual(token Token, text string) error {
	if !m.enqueue(token, text, valid(text), "manual") {
		return errors.New("请选择手动来源并输入有效原文")
	}
	return nil
}

func valid(text string) bool {
	return len(text) <= MaxText && utf8.ValidString(text) && utf8.RuneCountInString(text) <= 4096 &&
		strings.TrimSpace(text) != "" && !strings.ContainsFunc(text, func(r rune) bool {
		return unicode.IsControl(r) && r != '\r' && r != '\n' && r != '\t'
	})
}

func (m *Manager) update(token Token, fn func(*Snapshot)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.active || token != m.s.Token {
		return
	}
	fn(&m.s)
	m.s.Revision++
}

func (m *Manager) receive(token Token, text string, isText bool) {
	m.enqueue(token, text, isText && valid(text), "")
}

func (m *Manager) enqueue(token Token, text string, ok bool, kind string) bool {
	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.active || token != m.s.Token || (kind != "" && kind != m.s.Kind) {
		return false
	}
	m.s.Counts.Received++
	m.s.Revision++
	if !ok {
		m.s.Counts.Rejected++
		return false
	}
	if m.s.Kind != "manual" {
		normalized := norm.NFC.String(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"))
		if normalized == m.last && now.Sub(m.lastAt) < duplicateWindow {
			m.s.Counts.Duplicate++
			return true
		}
		m.last, m.lastAt = normalized, now
	}
	if m.size == QueueLimit {
		m.s.Counts.Dropped++
		m.head = (m.head + 1) % QueueLimit
		m.size--
	}
	m.queue[(m.head+m.size)%QueueLimit] = Line{Ref: Ref{Token: token, Seq: m.s.Counts.Received}, Text: text, Received: now.UnixMicro()}
	m.size++
	m.s.Counts.Peak = max(m.s.Counts.Peak, m.size)
	return true
}

// EnableTimings opts a QA instance into a bounded sample of commit latencies.
func (m *Manager) EnableTimings() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.timings = make([]int64, 0, 24000)
}

func (m *Manager) Timings() []int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]int64{}, m.timings...)
}

func (m *Manager) commit(line Line) {
	line.Committed = time.Now().UnixMicro()
	if len(m.timings) < cap(m.timings) {
		m.timings = append(m.timings, line.Committed-line.Received)
	}
	m.s.Lines = append(m.s.Lines, line)
	m.s.Bytes += len(line.Text)
	m.s.Counts.Committed++
	m.s.Revision++
	for len(m.s.Lines) > HistoryLimit || m.s.Bytes > HistoryBytes {
		m.s.Bytes -= len(m.s.Lines[0].Text)
		m.s.Lines[0] = Line{}
		m.s.Lines = m.s.Lines[1:]
		m.s.Counts.Evicted++
	}
}

func (m *Manager) flush(now time.Time) uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	for m.size > 0 {
		line := m.queue[m.head]
		m.queue[m.head] = Line{}
		m.head = (m.head + 1) % QueueLimit
		m.size--
		if !m.config.Merge || m.s.Kind == "manual" {
			m.commit(line)
			continue
		}
		if m.prefix != nil {
			if line.Received-m.prefix.Received < prefixWindow.Microseconds() &&
				len(line.Text) > len(m.prefix.Text) && strings.HasPrefix(line.Text, m.prefix.Text) {
				m.s.Counts.Merged++
			} else {
				m.commit(*m.prefix)
			}
		}
		m.prefix = &line
	}
	if m.prefix != nil && now.UnixMicro()-m.prefix.Received >= prefixWindow.Microseconds() {
		m.commit(*m.prefix)
		m.prefix = nil
	}
	return m.s.Revision
}

func (m *Manager) run() {
	defer close(m.workerDone)
	ticker := time.NewTicker(16 * time.Millisecond)
	defer ticker.Stop()
	var sent uint64
	for {
		select {
		case <-m.done:
			return
		case now := <-ticker.C:
			if revision := m.flush(now); revision != sent {
				sent = revision
				if m.notify != nil {
					m.notify(revision)
				}
			}
		}
	}
}

func sleep(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
