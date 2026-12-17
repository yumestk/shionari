package windowlife

import "errors"

type Service interface {
	HasTasks() (bool, error)
	StopAndQuit() error
}

type Ticket uint64

type Window interface {
	FlushAppearance(Ticket) error
	HideToTray() error
	Show()
	Quit()
}

type Maintenance uint8

const (
	Ready Maintenance = iota
	Busy
	RestartRequired
	busyAfterRestore
)

var ErrMaintenance = errors.New("window action blocked by maintenance")

type state uint8

const (
	visible state = iota
	savingClose
	savingQuit
	hidden
	stopped
)

// Controller belongs to one event loop. Queue callbacks, including Finish,
// on that loop. Window and Service must not call back synchronously.
type Controller struct {
	service      Service
	window       Window
	state        state
	failedIntent state
	ticket       Ticket
	maintenance  Maintenance
}

func New(service Service, window Window) *Controller {
	return &Controller{service: service, window: window}
}

func (c *Controller) SetMaintenance(m Maintenance) bool {
	if c.state == stopped {
		return false
	}
	if c.maintenance == RestartRequired || c.maintenance == busyAfterRestore {
		if m == Busy {
			m = busyAfterRestore
		} else {
			m = RestartRequired
		}
	}
	c.maintenance = m
	if m != Ready {
		c.restore()
	}
	return true
}

func (c *Controller) RequestClose() error {
	return c.request(savingClose)
}

func (c *Controller) RequestQuit() error {
	return c.request(savingQuit)
}

func (c *Controller) request(intent state) error {
	switch c.maintenance {
	case Busy, busyAfterRestore:
		return ErrMaintenance
	case RestartRequired:
		c.quit()
		return nil
	}
	switch c.state {
	case stopped, savingQuit:
		return nil
	case hidden:
		if intent == savingQuit {
			return c.stop()
		}
		return nil
	case savingClose:
		if intent == savingClose {
			return nil
		}
	}
	c.failedIntent = visible
	c.ticket++
	c.state = intent
	if err := c.window.FlushAppearance(c.ticket); err != nil {
		c.state = visible
		return err
	}
	return nil
}

func (c *Controller) Finish(ticket Ticket, saveErr error) error {
	if ticket != c.ticket || (c.state != savingClose && c.state != savingQuit) {
		return nil
	}
	intent := c.state
	c.state = visible
	if saveErr != nil {
		c.failedIntent = intent
		return saveErr
	}
	return c.proceed(intent)
}

// SkipSave requires a fresh user action for the same failed ticket.
// It cannot turn an ordinary close into a library-wide stop.
func (c *Controller) SkipSave(ticket Ticket) error {
	if ticket != c.ticket || c.state != visible || c.maintenance != Ready || c.failedIntent == visible {
		return nil
	}
	intent := c.failedIntent
	c.failedIntent = visible
	return c.proceed(intent)
}

func (c *Controller) proceed(intent state) error {
	if intent == savingQuit {
		return c.stop()
	}
	return c.checkTasks()
}

func (c *Controller) CheckHidden() error {
	if c.state != hidden {
		return nil
	}
	return c.checkTasks()
}

func (c *Controller) checkTasks() error {
	tasks, err := c.service.HasTasks()
	if err != nil {
		c.restore()
		return err
	}
	if !tasks {
		c.quit()
		return nil
	}
	if c.state == hidden {
		return nil
	}
	if err := c.window.HideToTray(); err != nil {
		c.window.Show()
		return err
	}
	c.state = hidden
	return nil
}

func (c *Controller) Wake() {
	c.failedIntent = visible
	if c.state == stopped {
		return
	}
	if c.state != savingQuit {
		c.state = visible
	}
	c.window.Show()
}

func (c *Controller) restore() {
	c.failedIntent = visible
	if c.state == hidden {
		c.window.Show()
	}
	c.state = visible
}

func (c *Controller) stop() error {
	if err := c.service.StopAndQuit(); err != nil {
		c.restore()
		return err
	}
	c.quit()
	return nil
}

func (c *Controller) quit() {
	if c.state != stopped {
		c.state = stopped
		c.window.Quit()
	}
}
