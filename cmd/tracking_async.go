package main

import (
	"sync"

	"github.com/compdani/list_pocket/internal/core"
)

// Open-pixel requests come from mail clients in bursts and don't need the
// write's result, so views are recorded off the request path. A few workers
// resolve each hit (reads), and a single writer commits the resulting inserts
// in short transactions of up to trackingBatchMax rows instead of one SQLite
// autocommit per open. The writer never waits on a timer: it takes whatever
// has queued up since its last commit, so a lone open is written immediately
// and bursts coalesce naturally. When the queue is full the hit is recorded
// inline instead (no event is dropped), which also applies backpressure.
const (
	trackingWorkers   = 2
	trackingQueueSize = 1024
	trackingBatchMax  = 100
)

// trackingWrite is a prepared write plus the error log line for it.
type trackingWrite struct {
	w      core.PendingWrite
	errFmt string
}

type trackingQueue struct {
	once   sync.Once
	jobs   chan func()
	writes chan trackingWrite
	wg     sync.WaitGroup // hits not yet committed, for tests and shutdown
}

// trackWrite records an open-tracking hit asynchronously. prepare resolves
// the hit to its insert (nil to record nothing); errFmt logs a failed write.
func (a *App) trackWrite(prepare func() (*core.PendingWrite, error), errFmt string) {
	q := &a.tracking
	q.once.Do(func() {
		q.jobs = make(chan func(), trackingQueueSize)
		q.writes = make(chan trackingWrite, trackingQueueSize)
		for i := 0; i < trackingWorkers; i++ {
			go func() {
				for job := range q.jobs {
					job()
				}
			}()
		}
		go a.trackingWriter()
	})
	q.wg.Add(1)
	job := func() {
		w, err := prepare()
		if err != nil {
			a.log.Printf(errFmt, err)
		}
		if err != nil || w == nil {
			q.wg.Done()
			return
		}
		select {
		case q.writes <- trackingWrite{w: *w, errFmt: errFmt}:
		default:
			// Writer backlog is full: commit this one inline.
			a.commitTracking([]trackingWrite{{w: *w, errFmt: errFmt}})
			q.wg.Done()
		}
	}
	select {
	case q.jobs <- job:
	default:
		job()
	}
}

// trackingWriter batches prepared writes into short transactions.
func (a *App) trackingWriter() {
	q := &a.tracking
	batch := make([]trackingWrite, 0, trackingBatchMax)
	for first := range q.writes {
		batch = append(batch[:0], first)
	fill:
		for len(batch) < trackingBatchMax {
			select {
			case w := <-q.writes:
				batch = append(batch, w)
			default:
				break fill
			}
		}
		a.commitTracking(batch)
		for range batch {
			q.wg.Done()
		}
	}
}

func (a *App) commitTracking(batch []trackingWrite) {
	writes := make([]core.PendingWrite, len(batch))
	for i, w := range batch {
		writes[i] = w.w
	}
	if err := a.core.ExecPendingWrites(writes); err != nil {
		a.log.Printf(batch[0].errFmt, err)
	}
}

// waitTracking blocks until queued tracking hits have been committed. The
// writer never holds a partial batch back, so this returns as soon as the
// queued work is done.
func (a *App) waitTracking() {
	a.tracking.wg.Wait()
}
