// Package events implements a simple event broadcasting mechanism
// for usage in broadcasting error messages, postbacks etc. various
// channels.
package events

import (
	"bytes"
	"fmt"
	"io"
	"sync"
)

const (
	TypeError         = "error"
	TypeCampaignStats = "campaign-stats"
)

// Event represents a single event in the system.
type Event struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	Message  string   `json:"message"`
	Data     any      `json:"data"`
	Channels []string `json:"-"`
}

type Events struct {
	subs        map[string]chan Event
	publishHook func(Event) error
	sync.RWMutex

	errOnce  sync.Once
	errQueue chan Event
}

// errQueueSize bounds error-log events waiting to be broadcast. When full,
// further error lines are dropped from the stream (they are still logged).
const errQueueSize = 256

// New returns a new instance of Events.
func New() *Events {
	return &Events{
		subs: make(map[string]chan Event),
	}
}

// Subscribe returns a channel to which the given event `types` are streamed.
// id is the unique identifier for the caller. A caller can only register
// for subscription once.
func (ev *Events) Subscribe(id string) (chan Event, error) {
	ev.Lock()
	defer ev.Unlock()

	if ch, ok := ev.subs[id]; ok {
		return ch, nil
	}

	ch := make(chan Event, 100)
	ev.subs[id] = ch

	return ch, nil
}

// Unsubscribe unsubscribes a subscriber (obviously).
func (ev *Events) Unsubscribe(id string) {
	ev.Lock()
	defer ev.Unlock()
	delete(ev.subs, id)
}

// Publish publishes an event to all subscribers.
func (ev *Events) Publish(e Event) error {
	ev.Lock()
	hook := ev.publishHook
	chans := make([]chan Event, 0, len(ev.subs))
	for _, ch := range ev.subs {
		chans = append(chans, ch)
	}
	ev.Unlock()

	// A slow subscriber only misses this event; it must not stop delivery to
	// everyone else or to the publish hook.
	dropped := 0
	for _, ch := range chans {
		select {
		case ch <- e:
		default:
			dropped++
		}
	}

	if hook != nil {
		if err := hook(e); err != nil {
			return err
		}
	}

	if dropped > 0 {
		return fmt.Errorf("event queue full for type %s on %d subscriber(s)", e.Type, dropped)
	}
	return nil
}

func (ev *Events) SetPublishHook(fn func(Event) error) {
	ev.Lock()
	defer ev.Unlock()
	if fn == nil {
		ev.publishHook = nil
		return
	}
	ev.publishHook = fn
}

// This implements an io.Writer specifically for receiving error messages
// mirrored (io.MultiWriter) from error log writing.
type wri struct {
	ev *Events
}

func (w *wri) Write(b []byte) (n int, err error) {
	// Report the whole line as written either way: io.MultiWriter treats a
	// short count as io.ErrShortWrite and would stop writing to later sinks.
	if !bytes.Contains(b, []byte("error")) {
		return len(b), nil
	}

	// Hand off to the broadcaster without blocking: the logger's mutex is
	// held during Write, and broadcasting (SSE fan-out, publish hook) must
	// never run under it. string(b) copies, as the logger reuses b.
	select {
	case w.ev.errQueue <- Event{Type: TypeError, Message: string(b)}:
	default:
	}

	return len(b), nil
}

// ErrWriter returns a writer that streams error log lines as events.
func (ev *Events) ErrWriter() io.Writer {
	ev.errOnce.Do(func() {
		ev.errQueue = make(chan Event, errQueueSize)
		go func() {
			for e := range ev.errQueue {
				_ = ev.Publish(e)
			}
		}()
	})
	return &wri{ev: ev}
}
