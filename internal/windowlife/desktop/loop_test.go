package desktop

import (
	"errors"
	"testing"
	"time"

	"github.com/yumestk/shionari/internal/windowlife"
)

type fake struct {
	blocked                     chan struct{}
	reads                       int
	ticket                      windowlife.Ticket
	shown, hidden, quits, stops int
}

func (f *fake) HasTasks() (bool, error) { f.reads++; return true, nil }
func (f *fake) StopAndQuit() error {
	f.stops++
	if f.blocked != nil {
		<-f.blocked
	}
	return nil
}
func (f *fake) FlushAppearance(id windowlife.Ticket) error { f.ticket = id; return nil }
func (f *fake) HideToTray() error                          { f.hidden++; return nil }
func (f *fake) Show()                                      { f.shown++ }
func (f *fake) Quit()                                      { f.quits++ }

func TestMaintenanceAndStaleReply(t *testing.T) {
	f := new(fake)
	var failure error
	l := newLoop(windowlife.New(f, f), func(err error) { failure = err })

	l.post(l.controller.RequestClose)
	if !l.maintenance(windowlife.Busy) {
		t.Fatal("backup blocked")
	}
	id := f.ticket
	l.maintenance(windowlife.Ready)
	l.finish(id, nil)
	l.post(l.controller.RequestClose)
	l.sync(func() {})
	if f.ticket == id || f.reads != 0 {
		t.Fatal("stale callback consumed")
	}
	saveErr := errors.New("save failed")
	l.finish(f.ticket, saveErr)
	if !errors.Is(failure, saveErr) || f.hidden+f.quits != 0 {
		t.Fatal("save failure lost")
	}
	l.post(l.controller.RequestClose)
	l.sync(func() {})
	l.finish(f.ticket, nil)
	if f.hidden != 1 {
		t.Fatal("retry did not hide")
	}
}

func TestCallbacksDoNotBlockBehindService(t *testing.T) {
	f := &fake{blocked: make(chan struct{})}
	l := newLoop(windowlife.New(f, f), func(error) {})

	l.post(l.controller.RequestQuit)
	l.sync(func() {})
	l.post(func() error { return l.controller.Finish(f.ticket, nil) })
	posted := make(chan struct{})
	go func() {
		for range 64 {
			l.post(l.controller.RequestClose)
		}
		close(posted)
	}()
	select {
	case <-posted:
	case <-time.After(2 * time.Second):
		close(f.blocked)
		t.Fatal("UI blocked")
	}
	close(f.blocked)
	if l.maintenance(windowlife.Busy) {
		t.Fatal("accepted maintenance after quit")
	}
	if f.quits != 1 || f.stops != 1 {
		t.Fatal("repeated stop or quit")
	}
}
