package manager

import "sync"

// LedgerBatchStore is optionally implemented by a Store that can mark many
// ledger rows sent in one write. The manager then group-commits concurrent
// workers' MarkCampaignLedgerSent calls instead of serializing one autocommit
// UPDATE per message on SQLite's single writer.
type LedgerBatchStore interface {
	MarkCampaignLedgerSentBatch(campaignID int, subscriberRecordIDs []string) error
}

// sentBatcher group-commits ledger "sent" marks for one campaign. Every caller
// still blocks until the write containing its row has committed, so the
// ledger is exactly as durable as with per-row updates when the worker calls
// wg.Done (and therefore before afterBatch, pause or cleanup look at it).
// There is no timer: the first caller flushes immediately and calls that
// arrive meanwhile ride on the next flush, so batching only happens under
// contention and never adds latency.
type sentBatcher struct {
	mu       sync.Mutex
	pending  []*sentReq
	flushing bool
}

type sentReq struct {
	id   string
	done chan error
	lead chan struct{}
}

func (b *sentBatcher) mark(id string, flush func([]string) error) error {
	r := &sentReq{id: id, done: make(chan error, 1), lead: make(chan struct{}, 1)}
	b.mu.Lock()
	b.pending = append(b.pending, r)
	if b.flushing {
		b.mu.Unlock()
		select {
		case err := <-r.done:
			return err
		case <-r.lead:
			// The previous flusher handed over; r is still pending.
		}
		b.mu.Lock()
	} else {
		b.flushing = true
	}
	batch := b.pending
	b.pending = nil
	b.mu.Unlock()

	ids := make([]string, len(batch))
	for i, q := range batch {
		ids[i] = q.id
	}
	err := flush(ids)
	for _, q := range batch {
		if q != r {
			q.done <- err
		}
	}

	// Hand leadership to the oldest waiter instead of looping here, so this
	// worker goes back to sending.
	b.mu.Lock()
	if len(b.pending) > 0 {
		b.pending[0].lead <- struct{}{}
	} else {
		b.flushing = false
	}
	b.mu.Unlock()
	return err
}

// markSent records a delivered message in the campaign ledger, batching with
// concurrent workers when the store supports it.
func (p *pipe) markSent(subscriberRecordID string) error {
	bs, ok := p.m.store.(LedgerBatchStore)
	if !ok {
		return p.m.store.MarkCampaignLedgerSent(p.camp.ID, subscriberRecordID)
	}
	return p.sentBatch.mark(subscriberRecordID, func(ids []string) error {
		if len(ids) == 1 {
			return p.m.store.MarkCampaignLedgerSent(p.camp.ID, ids[0])
		}
		return bs.MarkCampaignLedgerSentBatch(p.camp.ID, ids)
	})
}
