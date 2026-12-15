// Package queue is a small durable job queue on the jobs collection.
// Jobs survive restarts: a claimed job's lock expires, so a crashed worker's
// job is picked up again. At most one job per target runs at a time.
package queue

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

const collection = "flow_jobs"

type Job struct {
	ID       string
	Kind     string
	Target   string
	Payload  map[string]any
	Attempts int
}

type Handler func(ctx context.Context, job Job) error

type Queue struct {
	App         core.App
	Workers     int
	LockFor     time.Duration // how long a claimed job stays locked
	MaxAttempts int
	Poll        time.Duration
	// OnDead is called when a job exhausts its attempts.
	OnDead func(job Job, err error)
	// FinalizeDead must persist terminal state before acknowledgement.
	FinalizeDead func(job Job, err error) error

	id       string
	handlers map[string]Handler
	wake     chan struct{}
	rescan   chan struct{} // tells the idle poller the next due time may have moved
	wg       sync.WaitGroup
}

func New(app core.App) *Queue {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return &Queue{
		App:         app,
		Workers:     4,
		LockFor:     30 * time.Minute,
		MaxAttempts: 5,
		// One read-only probe bounds discovery latency for delayed jobs and retries.
		Poll:     time.Second,
		id:       "w-" + hex.EncodeToString(b),
		handlers: map[string]Handler{},
		wake:     make(chan struct{}, 1),
		rescan:   make(chan struct{}, 1),
	}
}

func (q *Queue) Handle(kind string, h Handler) {
	q.handlers[kind] = h
}

func dbTime(t time.Time) string {
	dt, _ := types.ParseDateTime(t.UTC())
	return dt.String()
}

// Enqueue adds a job available at `at` (zero = now). An identical pending
// job (same kind and target, not yet claimed, due no later) makes this a
// no-op, so repeated "advance this run" requests collapse into one.
func (q *Queue) Enqueue(kind, target string, payload map[string]any, at time.Time) error {
	if err := q.EnqueueWithApp(q.App, kind, target, payload, at); err != nil {
		return err
	}
	q.Notify()
	return nil
}

// EnqueueWithApp participates in the caller's transaction. Notify workers only
// after that transaction commits; polling also discovers committed jobs.
func (q *Queue) EnqueueWithApp(app core.App, kind, target string, payload map[string]any, at time.Time) error {
	if at.IsZero() {
		at = time.Now()
	}
	var existing int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM flow_jobs WHERE kind = {:kind} AND target_id = {:target}
		AND (locked_until = '' OR locked_until IS NULL) AND available_at <= {:at}`).
		Bind(dbx.Params{"kind": kind, "target": target, "at": dbTime(at)}).Row(&existing); err != nil {
		return err
	}
	// An earlier unclaimed job already advances this target; extra rows only
	// grow the table and keep workers spinning.
	if existing > 0 {
		return nil
	}

	col, err := app.FindCachedCollectionByNameOrId(collection)
	if err != nil {
		return err
	}
	rec := core.NewRecord(col)
	rec.Set("kind", kind)
	rec.Set("target_id", target)
	rec.Set("payload", payload)
	rec.Set("available_at", at.UTC())
	rec.Set("max_attempts", q.MaxAttempts)
	if err := app.Save(rec); err != nil {
		return err
	}
	return nil
}

// Notify wakes an idle worker and lets the idle poller recompute when the
// next delayed job becomes due.
func (q *Queue) Notify() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
	select {
	case q.rescan <- struct{}{}:
	default:
	}
}

// maxIdlePolls bounds how long the poller sleeps with no known due job: a
// safety net for jobs written without Notify (e.g. by another process).
const maxIdlePolls = 30

// nextDueQuery is when the earliest job becomes claimable: its available_at,
// or its lease expiry if it is locked past that.
const nextDueQuery = `SELECT COALESCE(MIN(CASE
		WHEN locked_until IS NOT NULL AND locked_until != '' AND locked_until > available_at THEN locked_until
		ELSE available_at END), '') FROM flow_jobs`

// The idle probe and atomic claim must agree on target leases.
const claimCandidate = `SELECT j.id FROM flow_jobs j
			WHERE j.available_at <= {:now}
			  AND (j.locked_until = '' OR j.locked_until IS NULL OR j.locked_until < {:now})
			  AND NOT EXISTS (
				SELECT 1 FROM flow_jobs o WHERE o.target_id = j.target_id AND o.id != j.id AND o.locked_until > {:now})
			ORDER BY j.available_at LIMIT 1`

// A single reader checks for scheduled or recovered jobs. Enqueue still
// wakes workers immediately; only the atomic UPDATE grants a lease. When
// nothing is due the poller sleeps until the next job's due time (or a
// Notify) instead of probing SQLite every Poll interval.
func (q *Queue) poll(ctx context.Context) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	<-timer.C
	for ctx.Err() == nil {
		wait := q.idleWait()
		timer.Reset(wait)
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-q.rescan:
			if !timer.Stop() {
				<-timer.C
			}
		}
	}
}

// idleWait wakes a worker if a job is claimable now and returns how long the
// poller may sleep before it should look again.
func (q *Queue) idleWait() time.Duration {
	db := q.App.ConcurrentDB()
	now := time.Now()
	var id string
	if err := db.NewQuery(claimCandidate).Bind(dbx.Params{"now": dbTime(now)}).Row(&id); err == nil {
		q.wakeWorker()
		return q.Poll
	}
	maxIdle := q.Poll * maxIdlePolls
	var next string
	if err := db.NewQuery(nextDueQuery).Row(&next); err != nil || next == "" {
		return maxIdle
	}
	due, err := types.ParseDateTime(next)
	if err != nil || due.IsZero() {
		return q.Poll
	}
	// A due job that isn't claimable is waiting on its target's lease; keep
	// the regular cadence for it.
	return min(max(due.Time().Sub(now), q.Poll), maxIdle)
}

// wakeWorker wakes an idle worker without signalling the poller itself.
func (q *Queue) wakeWorker() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// Start runs workers until ctx is cancelled.
func (q *Queue) Start(ctx context.Context) {
	q.wg.Go(func() { q.poll(ctx) })
	for i := 0; i < q.Workers; i++ {
		q.wg.Add(1)
		go q.loop(ctx, fmt.Sprintf("%s-%d", q.id, i))
	}
}

// Wait blocks until workers stop (after ctx cancellation).
func (q *Queue) Wait() { q.wg.Wait() }

func (q *Queue) loop(ctx context.Context, worker string) {
	defer q.wg.Done()
	for {
		select {
		case <-ctx.Done():
			return
		case <-q.wake:
		}
		for ctx.Err() == nil {
			job, ok := q.claim(worker)
			if !ok {
				break
			}
			// Pass the wakeup on so a burst uses all available workers.
			q.wakeWorker()
			q.run(ctx, job)
		}
	}
}

// RunOnce claims and runs one due job synchronously (tests, CLI).
func (q *Queue) RunOnce(ctx context.Context) bool {
	job, ok := q.claim(q.id + "-sync")
	if !ok {
		return false
	}
	q.run(ctx, job)
	return true
}

// Drain runs due jobs until none are left or ctx ends.
func (q *Queue) Drain(ctx context.Context) {
	for ctx.Err() == nil && q.RunOnce(ctx) {
	}
}

func (q *Queue) claim(worker string) (Job, bool) {
	now := dbTime(time.Now())
	until := dbTime(time.Now().Add(q.LockFor))
	var row struct {
		ID       string `db:"id"`
		Kind     string `db:"kind"`
		Target   string `db:"target_id"`
		Payload  string `db:"payload"`
		Attempts int    `db:"attempts"`
	}
	err := q.App.DB().NewQuery(`
		UPDATE flow_jobs SET locked_by = {:worker}, locked_until = {:until}
		WHERE id = (
			` + claimCandidate + `)
		RETURNING id, kind, target_id, payload, attempts`).
		Bind(dbx.Params{"worker": worker, "until": until, "now": now}).One(&row)
	if err != nil {
		return Job{}, false
	}
	job := Job{ID: row.ID, Kind: row.Kind, Target: row.Target, Attempts: row.Attempts}
	_ = json.Unmarshal([]byte(row.Payload), &job.Payload)
	return job, true
}

func (q *Queue) run(ctx context.Context, job Job) {
	h, ok := q.handlers[job.Kind]
	var err error
	if !ok {
		err = fmt.Errorf("no handler for job kind %q", job.Kind)
	} else {
		err = safeCall(ctx, h, job)
	}
	if err == nil {
		if _, ackErr := q.App.DB().Delete(collection, dbx.HashExp{"id": job.ID}).Execute(); ackErr != nil {
			// Leave the lease intact for recovery; never report an unpersisted ack.
			q.App.Logger().Error("job acknowledgement failed; lease retained", "job", job.ID, "error", ackErr)
			return
		}
		return
	}

	attempts := job.Attempts + 1
	if attempts >= q.MaxAttempts || !ok {
		if q.FinalizeDead != nil {
			if finalizeErr := q.FinalizeDead(job, err); finalizeErr != nil {
				q.App.Logger().Error("dead job finalization failed; lease retained", "job", job.ID, "error", finalizeErr)
				return
			}
		}
		if _, ackErr := q.App.DB().Delete(collection, dbx.HashExp{"id": job.ID}).Execute(); ackErr != nil {
			// Leave the lease intact for recovery; never report an unpersisted ack.
			q.App.Logger().Error("job acknowledgement failed; lease retained", "job", job.ID, "error", ackErr)
			return
		}
		q.App.Logger().Error("job failed permanently", "kind", job.Kind, "target", job.Target, "error", err)
		if q.OnDead != nil {
			q.OnDead(job, err)
		}
		return
	}
	backoff := time.Duration(1<<attempts) * time.Second
	_, retryErr := q.App.DB().Update(collection, dbx.Params{
		"attempts":     attempts,
		"available_at": dbTime(time.Now().Add(backoff)),
		"locked_by":    "",
		"locked_until": "",
		"last_error":   err.Error(),
	}, dbx.HashExp{"id": job.ID}).Execute()
	if retryErr != nil {
		q.App.Logger().Error("job retry persistence failed; lease retained", "job", job.ID, "error", retryErr)
		return
	}
	// The retry's due time may be earlier than the poller's current sleep.
	select {
	case q.rescan <- struct{}{}:
	default:
	}
	q.App.Logger().Warn("job failed; will retry", "kind", job.Kind, "target", job.Target, "attempt", attempts, "error", err)
}

func safeCall(ctx context.Context, h Handler, job Job) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return h(ctx, job)
}
