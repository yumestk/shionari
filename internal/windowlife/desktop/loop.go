package desktop

import (
	"sync"

	"github.com/yumestk/shionari/internal/windowlife"
)

// Native callbacks must return while the current action is waiting for
// Wails to dispatch work back to the UI thread.
type loop struct {
	controller *windowlife.Controller
	report     func(error)
	mu         sync.Mutex
	queue      []func() error
}

func newLoop(c *windowlife.Controller, report func(error)) *loop {
	return &loop{controller: c, report: report}
}

func (l *loop) post(action func() error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.queue = append(l.queue, action)
	if len(l.queue) == 1 {
		go l.drain()
	}
}

func (l *loop) drain() {
	l.mu.Lock()
	for len(l.queue) != 0 {
		action := l.queue[0]
		l.mu.Unlock()
		if err := action(); err != nil {
			l.report(err)
		}
		l.mu.Lock()
		l.queue[0] = nil
		l.queue = l.queue[1:]
	}
	l.mu.Unlock()
}

func (l *loop) sync(action func()) {
	done := make(chan struct{})
	l.post(func() error {
		action()
		close(done)
		return nil
	})
	<-done
}

func (l *loop) maintenance(m windowlife.Maintenance) bool {
	var allowed bool
	l.sync(func() { allowed = l.controller.SetMaintenance(m) })
	return allowed
}

func (l *loop) finish(id windowlife.Ticket, saveErr error) {
	l.sync(func() {
		if err := l.controller.Finish(id, saveErr); err != nil {
			l.report(err)
		}
	})
}
