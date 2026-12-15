package manager

import (
	"errors"
	"fmt"
	"io"
	"log"
	"sync"
	"testing"
	"time"

	"github.com/compdani/list_pocket/models"
)

// Every mark returns only after a flush that contained its id, concurrent
// marks share flushes, and no id is written twice.
func TestSentBatcherGroupCommits(t *testing.T) {
	var (
		b       sentBatcher
		mu      sync.Mutex
		flushed = map[string]int{}
		flushes int
	)
	flush := func(ids []string) error {
		time.Sleep(2 * time.Millisecond)
		mu.Lock()
		defer mu.Unlock()
		flushes++
		for _, id := range ids {
			flushed[id]++
		}
		return nil
	}
	const n = 200
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			id := fmt.Sprint(i)
			if err := b.mark(id, flush); err != nil {
				t.Error(err)
			}
			mu.Lock()
			defer mu.Unlock()
			if flushed[id] != 1 {
				t.Errorf("mark %s returned before its flush committed", id)
			}
		})
	}
	wg.Wait()
	if len(flushed) != n {
		t.Fatalf("flushed %d ids, want %d", len(flushed), n)
	}
	for id, c := range flushed {
		if c != 1 {
			t.Fatalf("id %s flushed %d times", id, c)
		}
	}
	if flushes >= n {
		t.Fatalf("no batching: %d flushes for %d marks", flushes, n)
	}
}

func TestSentBatcherPropagatesErrors(t *testing.T) {
	var b sentBatcher
	want := errors.New("disk full")
	if err := b.mark("a", func([]string) error { return want }); !errors.Is(err, want) {
		t.Fatalf("err = %v", err)
	}
	// A failed flush must not leave the batcher stuck.
	if err := b.mark("b", func([]string) error { return nil }); err != nil {
		t.Fatal(err)
	}
}

type batchProbe struct {
	campaignProbe
	batches [][]string
}

func (s *batchProbe) MarkCampaignLedgerSentBatch(_ int, ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.batches = append(s.batches, ids)
	s.sent += len(ids)
	return nil
}

func TestPipeMarkSentUsesBatchStore(t *testing.T) {
	store := &batchProbe{}
	m := New(Config{BatchSize: 10}, store, nil, log.New(io.Discard, "", 0))
	p := newTestPipe(m)
	if err := p.markSent("subrid000000001"); err != nil {
		t.Fatal(err)
	}
	// A lone mark goes through the single-row path.
	if store.sent != 1 || len(store.batches) != 0 {
		t.Fatalf("sent=%d batches=%v", store.sent, store.batches)
	}
}

// Messages rendered ahead but never admitted (the pipe stopped) must give
// their wait-group slots back, or cleanup would wait forever.
func TestRenderAheadReleasesUnpushedMessages(t *testing.T) {
	m := New(Config{BatchSize: 10, Concurrency: 2}, &testStore{}, nil, log.New(io.Discard, "", 0))
	p := newTestPipe(m)
	p.camp.ContentType = models.CampaignContentTypeVisual
	if err := p.camp.CompileTemplate(m.TemplateFuncs(p.camp)); err != nil {
		t.Fatal(err)
	}
	subs := make([]models.Subscriber, 20)
	for i := range subs {
		subs[i] = models.Subscriber{Base: models.Base{RecordID: fmt.Sprintf("subrid%09d", i)}, Email: fmt.Sprintf("%d@example.com", i), LedgerMessageID: "x"}
	}
	r := p.renderAhead(subs)
	for i := range 3 {
		if _, err := r.get(i); err != nil {
			t.Fatal(err)
		}
		r.pushed(i)
	}
	r.close()
	if got := p.inflight.Load(); got != 3 {
		t.Fatalf("inflight = %d, want only the 3 pushed messages", got)
	}
	for range 3 {
		p.msgDone()
	}
	done := make(chan struct{})
	go func() { p.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("wait group not released")
	}
}
