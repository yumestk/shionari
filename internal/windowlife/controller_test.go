package windowlife_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/yumestk/shionari/internal/windowlife"
)

type desktop struct {
	*windowlife.Controller
	tasks                               bool
	readErr, stopErr, hideErr, flushErr error
	tickets                             []windowlife.Ticket
	events                              []string
}

func newDesktop() *desktop {
	d := &desktop{tasks: true}
	d.Controller = windowlife.New(d, d)
	return d
}

func (d *desktop) HasTasks() (bool, error) {
	d.events = append(d.events, "read")
	return d.tasks, d.readErr
}

func (d *desktop) StopAndQuit() error {
	d.events = append(d.events, "stop")
	return d.stopErr
}

func (d *desktop) FlushAppearance(id windowlife.Ticket) error {
	d.tickets = append(d.tickets, id)
	d.events = append(d.events, "flush")
	return d.flushErr
}

func (d *desktop) HideToTray() error {
	d.events = append(d.events, "hide")
	return d.hideErr
}

func (d *desktop) Show() { d.events = append(d.events, "show") }
func (d *desktop) Quit() { d.events = append(d.events, "quit") }

func (d *desktop) want(t *testing.T, events ...string) {
	t.Helper()
	if !slices.Equal(d.events, events) {
		t.Fatalf("got %v, want %v", d.events, events)
	}
	d.events = nil
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (d *desktop) hide(t *testing.T) {
	t.Helper()
	ok(t, d.RequestClose())
	ok(t, d.Finish(d.tickets[len(d.tickets)-1], nil))
	d.want(t, "flush", "read", "hide")
}

func TestCloseAndWake(t *testing.T) {
	d := newDesktop()
	for range 3 {
		d.hide(t)
		ok(t, d.RequestClose())
		ok(t, d.CheckHidden())
		d.Wake()
		d.Wake()
		ok(t, d.CheckHidden())
		d.want(t, "read", "show", "show")
	}
	ok(t, d.RequestClose())
	ok(t, d.RequestClose())
	ok(t, d.Finish(d.tickets[0], nil))
	d.Wake()
	ok(t, d.Finish(d.tickets[3], nil))
	d.want(t, "flush", "show")
	d.hide(t)
}

func TestCloseCannotGrantQuit(t *testing.T) {
	d := newDesktop()
	ok(t, d.RequestClose())
	ok(t, d.RequestQuit())
	ok(t, d.RequestQuit())
	ok(t, d.RequestClose())
	ok(t, d.Finish(0, nil))
	ok(t, d.Finish(d.tickets[0], nil))
	d.want(t, "flush", "flush")
	ok(t, d.Finish(d.tickets[1], nil))
	ok(t, d.Finish(d.tickets[1], nil))
	d.Wake()
	ok(t, d.RequestQuit())
	ok(t, d.RequestClose())
	d.want(t, "stop", "quit")
}

func TestFlushFailureConsumesTicket(t *testing.T) {
	d := newDesktop()
	failure := errors.New("save")
	d.flushErr = failure
	if err := d.RequestQuit(); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	d.flushErr = nil
	ok(t, d.Finish(d.tickets[0], nil))
	ok(t, d.RequestQuit())
	if err := d.Finish(d.tickets[1], failure); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	ok(t, d.Finish(d.tickets[1], nil))
	d.want(t, "flush", "flush")
	d.hide(t)
}

func TestTrayUnavailable(t *testing.T) {
	d := newDesktop()
	d.hideErr = errors.New("tray unavailable")
	ok(t, d.RequestClose())
	if err := d.Finish(d.tickets[0], nil); !errors.Is(err, d.hideErr) {
		t.Fatal(err)
	}
	ok(t, d.CheckHidden())
	d.want(t, "flush", "read", "hide", "show")
	d.hideErr = nil
	d.hide(t)
}

func TestIdleRelease(t *testing.T) {
	d := newDesktop()
	d.tasks = false
	ok(t, d.RequestClose())
	d.tasks = true
	ok(t, d.Finish(d.tickets[0], nil))
	d.want(t, "flush", "read", "hide")
	d.tasks = false
	ok(t, d.CheckHidden())
	ok(t, d.CheckHidden())
	ok(t, d.RequestQuit())
	d.want(t, "read", "quit")

	d = newDesktop()
	ok(t, d.RequestClose())
	d.tasks = false
	ok(t, d.Finish(d.tickets[0], nil))
	d.want(t, "flush", "read", "quit")
}

func TestUnknownTaskState(t *testing.T) {
	d := newDesktop()
	d.tasks = false
	d.readErr = errors.New("busy")
	ok(t, d.RequestClose())
	if err := d.Finish(d.tickets[0], nil); !errors.Is(err, d.readErr) {
		t.Fatal(err)
	}
	d.want(t, "flush", "read")
	d.tasks, d.readErr = true, nil
	d.hide(t)
	d.tasks, d.readErr = false, errors.New("busy")
	if err := d.CheckHidden(); !errors.Is(err, d.readErr) {
		t.Fatal(err)
	}
	d.want(t, "read", "show")
}

func TestHiddenQuitFailureCanRetry(t *testing.T) {
	d := newDesktop()
	d.hide(t)
	d.stopErr = errors.New("commit unknown")
	if err := d.RequestQuit(); !errors.Is(err, d.stopErr) {
		t.Fatal(err)
	}
	d.tasks = false
	ok(t, d.CheckHidden())
	d.want(t, "stop", "show")
	d.stopErr = nil
	ok(t, d.RequestQuit())
	ok(t, d.Finish(d.tickets[1], nil))
	d.want(t, "flush", "stop", "quit")
}

func TestMaintenanceInvalidatesSave(t *testing.T) {
	d := newDesktop()
	ok(t, d.RequestQuit())
	d.SetMaintenance(windowlife.Busy)
	if !errors.Is(d.RequestClose(), windowlife.ErrMaintenance) || !errors.Is(d.RequestQuit(), windowlife.ErrMaintenance) {
		t.Fatal("accepted request during backup")
	}
	d.SetMaintenance(windowlife.Ready)
	ok(t, d.Finish(d.tickets[0], nil))
	d.want(t, "flush")
	d.hide(t)
	d.SetMaintenance(windowlife.Busy)
	d.tasks = false
	ok(t, d.CheckHidden())
	d.want(t, "show")
	d.SetMaintenance(windowlife.RestartRequired)
	d.SetMaintenance(windowlife.Busy)
	if !errors.Is(d.RequestQuit(), windowlife.ErrMaintenance) {
		t.Fatal("quit before cleanup finished")
	}
	d.SetMaintenance(windowlife.Ready)
	ok(t, d.RequestQuit())
	d.want(t, "quit")
}

func TestVisibleQuitFailureNeedsFreshConsent(t *testing.T) {
	d := newDesktop()
	d.stopErr = errors.New("transaction rolled back")
	ok(t, d.RequestQuit())
	d.Wake()
	if err := d.Finish(d.tickets[0], nil); !errors.Is(err, d.stopErr) {
		t.Fatal(err)
	}
	ok(t, d.Finish(d.tickets[0], nil))
	d.want(t, "flush", "show", "stop")

	d.stopErr = nil
	ok(t, d.RequestQuit())
	ok(t, d.Finish(d.tickets[0], nil))
	d.want(t, "flush")
	ok(t, d.Finish(d.tickets[1], nil))
	d.want(t, "stop", "quit")
}

func TestRestartDoesNotUseClosedLibrary(t *testing.T) {
	d := newDesktop()
	ok(t, d.RequestClose())
	d.SetMaintenance(windowlife.Busy)
	d.SetMaintenance(windowlife.RestartRequired)
	ok(t, d.Finish(d.tickets[0], nil))
	d.want(t, "flush")
	ok(t, d.RequestClose())
	ok(t, d.RequestQuit())
	d.want(t, "quit")
}

func TestSkipFailedSavePreservesIntent(t *testing.T) {
	d := newDesktop()
	fail := func(request func() error) windowlife.Ticket {
		t.Helper()
		ok(t, request())
		id := d.tickets[len(d.tickets)-1]
		saveErr := errors.New("failed")
		if !errors.Is(d.Finish(id, saveErr), saveErr) {
			t.Fatal("save did not fail")
		}
		return id
	}
	stale := fail(d.RequestQuit)
	current := fail(d.RequestClose)
	ok(t, d.SkipSave(stale))
	ok(t, d.SkipSave(current))
	ok(t, d.SkipSave(current))
	d.want(t, "flush", "flush", "read", "hide")
	d.Wake()
	pending := fail(d.RequestQuit)
	d.SetMaintenance(windowlife.Busy)
	d.SetMaintenance(windowlife.Ready)
	ok(t, d.SkipSave(pending))
	d.want(t, "show", "flush")
	d.stopErr = errors.New("stop failed")
	if !errors.Is(d.SkipSave(fail(d.RequestQuit)), d.stopErr) {
		t.Fatal("stop failure ignored")
	}
	d.want(t, "flush", "stop")
	d.stopErr = nil
	ok(t, d.SkipSave(fail(d.RequestQuit)))
	d.want(t, "flush", "stop", "quit")
}
