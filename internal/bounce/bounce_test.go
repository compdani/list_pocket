package bounce

import (
	"io"
	"log"
	"sync/atomic"
	"testing"
	"time"

	"github.com/compdani/list_pocket/models"
)

func TestStopDrainsQueueAndEndsRun(t *testing.T) {
	var recorded atomic.Int32
	m, err := New(Opt{RecordBounceCB: func(models.Bounce) error { recorded.Add(1); return nil }}, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if err := m.Record(models.Bounce{Email: "a@example.com"}); err != nil {
			t.Fatal(err)
		}
	}
	done := make(chan struct{})
	go func() { m.Run(); close(done) }()
	m.Stop()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after Stop")
	}
	if recorded.Load() != 3 {
		t.Fatalf("recorded %d bounces, want the 3 queued before Stop", recorded.Load())
	}
}

func TestRecordDoesNotBlockForeverWhenStopped(t *testing.T) {
	m, err := New(Opt{RecordBounceCB: func(models.Bounce) error { return nil }}, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	for range cap(m.queue) {
		_ = m.Record(models.Bounce{})
	}
	m.Stop()
	if err := m.Record(models.Bounce{}); err == nil {
		t.Fatal("expected an error from a full, stopped queue")
	}
}
