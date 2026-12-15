package manager

import (
	"sync"
	"sync/atomic"

	"github.com/compdani/list_pocket/models"
)

// renderAhead renders a claimed batch on a small worker pool so template
// execution no longer runs one message at a time on the producer goroutine.
// Look-ahead is bounded, so at most a few dozen rendered bodies wait in memory
// for queue space; the producer still admits messages strictly in claim order.
type renderAhead struct {
	p       *pipe
	subs    []models.Subscriber
	res     []renderResult
	pushedN []bool
	tokens  chan struct{}
	quit    chan struct{}
	next    atomic.Int64
	wg      sync.WaitGroup
	once    sync.Once
}

type renderResult struct {
	msg   CampaignMessage
	err   error
	ready chan struct{}
}

func (p *pipe) renderAhead(subs []models.Subscriber) *renderAhead {
	workers := min(max(p.m.cfg.Concurrency, 1), len(subs))
	r := &renderAhead{
		p:       p,
		subs:    subs,
		res:     make([]renderResult, len(subs)),
		pushedN: make([]bool, len(subs)),
		tokens:  make(chan struct{}, max(2*p.m.cfg.Concurrency, 4)),
		quit:    make(chan struct{}),
	}
	for i := range r.res {
		r.res[i].ready = make(chan struct{})
	}
	for range workers {
		r.wg.Go(r.work)
	}
	return r
}

func (r *renderAhead) work() {
	for {
		select {
		case r.tokens <- struct{}{}:
		case <-r.quit:
			return
		}
		i := int(r.next.Add(1) - 1)
		if i >= len(r.subs) {
			<-r.tokens
			return
		}
		res := &r.res[i]
		res.msg, res.err = r.p.newMessage(r.subs[i])
		close(res.ready)
	}
}

// get waits for message i. Indices are claimed in order after taking a
// token, and the producer frees one per get, so i is always being rendered.
func (r *renderAhead) get(i int) (CampaignMessage, error) {
	res := &r.res[i]
	<-res.ready
	<-r.tokens
	return res.msg, res.err
}

// pushed records that message i was handed to a worker, which now owns its
// wait-group slot.
func (r *renderAhead) pushed(i int) { r.pushedN[i] = true }

// close stops rendering and releases the wait-group slots of messages that
// were rendered but never admitted (their ledger claims are reset by cleanup).
func (r *renderAhead) close() {
	r.once.Do(func() {
		close(r.quit)
		r.wg.Wait()
		claimed := min(int(r.next.Load()), len(r.subs))
		for i := 0; i < claimed; i++ {
			if r.res[i].err == nil && !r.pushedN[i] {
				r.p.msgDone()
			}
		}
	})
}
