package events

import (
	"testing"
	"time"
)

func TestPublishDoesNotHoldLockDuringHook(t *testing.T) {
	ev := New()
	ev.SetPublishHook(func(Event) error {
		_, err := ev.Subscribe("hook-sub")
		return err
	})

	done := make(chan error, 1)
	go func() {
		done <- ev.Publish(Event{Type: TypeCampaignStats})
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Publish deadlocked holding the lock during the hook")
	}

	ch, err := ev.Subscribe("listener")
	if err != nil {
		t.Fatal(err)
	}
	if err := ev.Publish(Event{Type: TypeError, Message: "ok"}); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-ch:
		if got.Message != "ok" {
			t.Fatalf("got %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("subscriber did not receive event")
	}
}

func TestPublishSkipsFullSubscribers(t *testing.T) {
	ev := New()
	full, _ := ev.Subscribe("full")
	for len(full) < cap(full) {
		full <- Event{}
	}
	ok, _ := ev.Subscribe("ok")
	hooked := 0
	ev.SetPublishHook(func(Event) error { hooked++; return nil })

	if err := ev.Publish(Event{Type: TypeError, Message: "x"}); err == nil {
		t.Fatal("expected an error reporting the dropped subscriber")
	}
	if hooked != 1 {
		t.Fatal("publish hook skipped because one subscriber was full")
	}
	select {
	case got := <-ok:
		if got.Message != "x" {
			t.Fatalf("got %+v", got)
		}
	default:
		t.Fatal("healthy subscriber missed the event")
	}
}

func TestErrWriterIsAsyncAndReportsFullWrites(t *testing.T) {
	ev := New()
	ch, _ := ev.Subscribe("s")
	w := ev.ErrWriter()
	if n, err := w.Write([]byte("info line")); n != len("info line") || err != nil {
		t.Fatalf("non-error line: n=%d err=%v", n, err)
	}
	if n, err := w.Write([]byte("an error happened")); n != len("an error happened") || err != nil {
		t.Fatalf("error line: n=%d err=%v", n, err)
	}
	select {
	case got := <-ch:
		if got.Type != TypeError || got.Message != "an error happened" {
			t.Fatalf("got %+v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("error line was not broadcast")
	}
}
