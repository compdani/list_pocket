package manager

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/compdani/list_pocket/models"
	"github.com/paulbellamy/ratecounter"
)

type pipe struct {
	variantB     *models.Campaign
	images       InlineImages
	camp         *models.Campaign
	rate         *ratecounter.RateCounter
	wg           sync.WaitGroup // messages admitted and not yet settled
	inflight     atomic.Int64   // mirrors wg's counter for afterBatch's low-water wait
	settled      chan struct{}  // pinged (non-blocking) whenever a message settles
	sentBatch    sentBatcher
	done         chan struct{}
	stop         chan struct{}
	stopOnce     sync.Once
	progress     atomic.Bool
	rolledBack   atomic.Bool
	attempted    bool
	prepared     bool
	stalls       int
	producerDone sync.Once
	sent         atomic.Int64
	lastID       atomic.Uint64
	errors       atomic.Uint64
	stopped      atomic.Bool
	withErrors   atomic.Bool
	batchHasMore bool

	m *Manager
}

// newPipe adds a campaign to the process queue.
func (m *Manager) newPipe(c *models.Campaign) (*pipe, error) {
	// A plugin channel can be missing because its plugin failed to load or the app
	// is in safe mode. Pause rather than cancel, so the campaign can resume later.
	if models.ChannelFor(c.Messenger).Disabled {
		m.store.UpdateCampaignStatus(c.ID, models.CampaignStatusPaused)
		return nil, fmt.Errorf("channel %s is not available; paused campaign %s", c.Messenger, c.Name)
	}

	// Validate messenger.
	if !m.HasMessenger(c.Messenger) {
		m.store.UpdateCampaignStatus(c.ID, models.CampaignStatusCancelled)
		return nil, fmt.Errorf("unknown messenger %s on campaign %s", c.Messenger, c.Name)
	}

	// Prevent the minute scheduler from repeatedly rebuilding a broken campaign.
	pauseInit := func(err error) (*pipe, error) {
		if pauseErr := m.store.UpdateCampaignStatus(c.ID, models.CampaignStatusPaused); pauseErr != nil {
			return nil, fmt.Errorf("campaign initialization failed (%v), failed to pause: %w", err, pauseErr)
		}
		return nil, err
	}
	if err := c.CompileTemplate(m.TemplateFuncs(c)); err != nil {
		return pauseInit(err)
	}
	if err := m.attachMedia(c); err != nil {
		return pauseInit(err)
	}

	// Reset any stranded 'inflight' ledger rows for this campaign back to 'pending'
	// before dispatch so a previous run's dropped/aborted messages get retried
	// instead of being permanently stuck and counted as unsent.
	if n, err := m.store.ResetCampaignLedgerInflight(c.ID); err != nil {
		return pauseInit(fmt.Errorf("resetting stranded ledger rows: %w", err))
	} else if n > 0 {
		m.log.Printf("reset %d stranded inflight ledger rows back to pending (%s)", n, c.Name)
	}

	// Add the campaign to the active map.
	p := &pipe{
		camp:    c,
		rate:    ratecounter.NewRateCounter(time.Minute),
		done:    make(chan struct{}),
		stop:    make(chan struct{}),
		settled: make(chan struct{}, 1),
		m:       m,
	}

	// No worker can be added after the producer exits.
	m.pipeWG.Add(1)
	go func() {
		defer m.pipeWG.Done()
		<-p.done
		p.wg.Wait()
		p.cleanup()
	}()

	m.pipesMut.Lock()
	m.pipes[c.ID] = p
	m.pipesMut.Unlock()
	return p, nil
}

// NextSubscribers dispatches one batch and reports whether another is due.
// afterBatch decides whether to retry once delivery outcomes are known.
func (p *pipe) NextSubscribers() (bool, error) {
	if p.stopped.Load() {
		return false, nil
	}
	p.progress.Store(false)
	p.rolledBack.Store(false)
	p.batchHasMore = false
	p.attempted = false
	batching := p.camp.Batching()
	limit := p.m.cfg.BatchSize
	if batching.Enabled && batching.BatchSize > 0 {
		limit = batching.BatchSize
	}

	if p.camp.NeedsTracking() && (p.m.cfg.DisableTracking || !p.m.cfg.IndividualTracking) {
		return false, fmt.Errorf("individual tracking is required for this activity filter")
	}
	if !p.prepared {
		if err := p.m.store.PrepareCampaign(p.camp); err != nil {
			return false, err
		}
		if p.camp.SubjectTest != nil && p.camp.SubjectTest.Awaiting {
			p.Stop(false)
			return false, nil
		}
		if p.camp.SubjectB != "" {
			b := *p.camp
			b.Subject, b.SubjectTpl = b.SubjectB, nil
			if err := b.CompileSubjectTemplate(p.m.TemplateFuncs(&b)); err != nil {
				return false, err
			}
			p.variantB = &b
		}
		p.prepared = true
		if p.stopped.Load() {
			return false, nil
		}
	}
	// Fetch the next batch of subscribers from a 'running' campaign.
	subs, hasMore, err := p.m.store.NextSubscribers(p.camp.ID, limit)
	if err != nil {
		return false, fmt.Errorf("error fetching campaign subscribers (%s): %v", p.camp.Name, err)
	}

	// There are no subscribers from the query. Either all subscribers on the campaign
	// have been processed, or the campaign has changed from 'running' to 'paused' or 'cancelled'.
	if len(subs) == 0 {
		return false, nil
	}
	p.attempted = true
	p.batchHasMore = batching.Enabled && hasMore

	// Push messages. Rendering runs on a small pool ahead of the push loop
	// (bounded look-ahead) while messages are still admitted in claim order.
	q := p.m.campaignQueue(p.camp.Messenger)
	r := p.renderAhead(subs)
	defer r.close()
	pushed := 0
	for i, s := range subs {
		if p.stopped.Load() {
			return false, nil
		}
		select {
		case <-p.m.stop:
			p.Stop(false)
			return false, nil
		default:
		}
		msg, err := r.get(i)
		if err != nil {
			p.m.log.Printf("error rendering message (%s) (%s): %v", p.camp.Name, s.Email, err)
			// The ledger row for this subscriber was just transitioned to 'inflight'
			// when the batch was claimed. Since we're not going to dispatch this
			// message, roll it back so the subscriber is retried on the next batch
			// instead of being stranded as 'inflight'.
			if rbErr := p.m.store.RollbackCampaignLedgerInflight(p.camp.ID, s.RecordID); rbErr != nil {
				p.Stop(true)
				p.m.log.Printf("error rolling back campaign ledger inflight after render error (%s): %v", p.camp.Name, rbErr)
			}
			p.rolledBack.Store(true)
			p.OnError()
			continue
		}

		// Push the message to the queue while blocking and waiting until
		// the queue is drained.
		select {
		case q <- msg:
			r.pushed(i)
		case <-p.stop:
			// Unpushed rendered messages are released by r.close; their claims
			// are reset by cleanup after this producer exits.
			return false, nil
		case <-p.m.stop:
			p.Stop(false)
			return false, nil
		}
		pushed++
	}

	// Nothing could be rendered. Requeueing would claim and roll back the same
	// rows forever, so pause the campaign instead.
	if pushed == 0 {
		p.Stop(true)
		p.m.log.Printf("no messages could be rendered for campaign %s. pausing", p.camp.Name)
		return false, nil
	}

	if batching.Enabled {
		return false, nil
	}

	return hasMore && !p.stopped.Load(), nil
}

// OnError keeps track of the number of errors that occur while sending messages
// and pauses the campaign if the error threshold is met.
func (p *pipe) OnError() {
	maxErr := p.m.cfg.MaxSendErrors
	if models.ChannelFor(p.camp.Messenger).SMSLimits {
		lim := p.m.smsSendLimits()
		if lim.MaxSendErrors > 0 {
			maxErr = lim.MaxSendErrors
		}
	}
	if maxErr < 1 {
		return
	}

	// If the error threshold is met, pause the campaign.
	count := p.errors.Add(1)
	if int(count) < maxErr {
		return
	}

	p.Stop(true)
	p.m.log.Printf("error count exceeded %d. pausing campaign %s", maxErr, p.camp.Name)
}

// Stop interrupts admission and waits. Cleanup releases any undispatched claims.
func (p *pipe) Stop(withErrors bool) {
	p.stopOnce.Do(func() {
		p.withErrors.Store(withErrors)
		p.stopped.Store(true)
		close(p.stop)
	})
}

func (p *pipe) wait(delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-p.stop:
	case <-p.m.stop:
	case <-timer.C:
		return !p.stopped.Load()
	}
	return false
}

const maxStalledAttempts = 3

// Wait for ledger updates before evaluating progress. Only this campaign waits,
// leaving the manager free to dispatch other campaigns during delivery or backoff.
func (p *pipe) afterBatch(more, fetchFailed bool) {
	// Pipelining: when the claim says more rows are pending and this batch
	// already delivered something, fetch the next batch once the tail is
	// down to a few messages instead of stalling every worker behind the
	// slowest recipient. Each message still settles its ledger row before it
	// leaves the wait group, and a batch that shows no progress, a failed
	// fetch, a final batch or a stop falls back to waiting for everything.
	if more && !fetchFailed && p.attempted && !p.camp.Batching().Enabled && p.waitLowWater() && p.progress.Load() {
		p.stalls = 0
		select {
		case p.m.nextPipes <- p:
			return
		case <-p.stop:
		case <-p.m.stop:
			p.Stop(false)
		}
		p.finishProducing()
		return
	}
	p.wg.Wait()
	select {
	case <-p.m.stop:
		p.Stop(false)
	default:
	}
	if p.stopped.Load() {
		p.finishProducing()
		return
	}
	if fetchFailed || (p.attempted && !p.progress.Load()) {
		p.stalls++
		if p.stalls >= maxStalledAttempts {
			p.m.log.Printf("campaign (%s) made no progress in %d attempts. pausing", p.camp.Name, p.stalls)
			p.Stop(true)
			p.finishProducing()
			return
		}
		delay := p.m.fetchRetryDelay << (p.stalls - 1)
		p.m.log.Printf("campaign (%s) made no progress. retrying in %s", p.camp.Name, delay)
		if !p.wait(delay) {
			p.Stop(false)
			p.finishProducing()
			return
		}
		// A fetch can fail after SQLite claimed rows (e.g. loading channel
		// addresses). No workers are active here. Release those claims before
		// retrying so an empty result cannot incorrectly finish the campaign.
		if fetchFailed {
			if _, err := p.m.store.ResetCampaignLedgerInflight(p.camp.ID); err != nil {
				p.m.log.Printf("cannot release failed batch (%s). pausing: %v", p.camp.Name, err)
				p.Stop(true)
				p.finishProducing()
				return
			}
		}
	} else {
		p.stalls = 0
		// The claim's hasMore predates any render/delivery rollbacks.
		if p.rolledBack.Load() {
			if p.camp.Batching().Enabled {
				p.batchHasMore = true
			} else {
				more = true
			}
		}
		if !more {
			p.finishProducing()
			return
		}
	}
	select {
	case p.m.nextPipes <- p:
		return
	case <-p.stop:
	case <-p.m.stop:
		p.Stop(false)
	}
	p.finishProducing()
}

// newMessage returns a campaign message while internally incrementing the
// number of messages in the pipe wait group so that the status of every
// message can be atomically tracked.
func (p *pipe) newMessage(s models.Subscriber) (CampaignMessage, error) {
	camp := p.camp
	if p.variantB != nil && (s.SubjectVariant == "B" || (s.SubjectVariant == "" && camp.SubjectTest != nil && camp.SubjectTest.Winner == "B")) {
		camp = p.variantB
	}
	msg, err := p.m.NewCampaignMessage(camp, s)
	if err != nil {
		return msg, err
	}

	p.m.EmbedImages(&msg, &p.images)
	msg.pipe = p
	p.inflight.Add(1)
	p.wg.Add(1)

	return msg, nil
}

// msgDone settles one admitted message (see newMessage).
func (p *pipe) msgDone() {
	p.inflight.Add(-1)
	p.wg.Done()
	select {
	case p.settled <- struct{}{}:
	default:
	}
}

// pipelineLowWater is how many of a batch's messages may still be in flight
// when the next batch is fetched.
func (p *pipe) pipelineLowWater() int64 {
	return int64(max(2*p.m.cfg.Concurrency, 1))
}

// waitLowWater waits until at most pipelineLowWater messages are in flight.
// It returns false if the pipe or manager stopped first.
func (p *pipe) waitLowWater() bool {
	for p.inflight.Load() > p.pipelineLowWater() {
		select {
		case <-p.settled:
		case <-p.stop:
			return false
		case <-p.m.stop:
			return false
		}
	}
	return !p.stopped.Load()
}

// cleanup finishes the campaign and updates the campaign status in the DB
// and also triggers a notification to the admin. This only triggers once
// a pipe's wg counter is fully exhausted, draining all messages in its queue.
func (p *pipe) cleanup() {
	defer func() {
		p.m.pipesMut.Lock()
		delete(p.m.pipes, p.camp.ID)
		p.m.pipesMut.Unlock()
	}()

	// Finish any scan that claimed a sent delta before reconciling the ledger.
	// Later scans see a zero delta because all workers have drained by now.
	p.m.scanMu.Lock()
	remaining := p.sent.Swap(0)
	p.m.scanMu.Unlock()
	if err := p.m.store.UpdateCampaignCounts(p.camp.ID, 0, int(remaining), int(p.lastID.Load())); err != nil {
		p.m.log.Printf("error updating campaign counts (%s): %v", p.camp.Name, err)
	}

	// Defensive: roll back any ledger rows that are still 'inflight' at cleanup time.
	// A correctly behaving worker converts every inflight row to 'sent' or 'pending'
	// before calling wg.Done, so this should be a no-op, but if a MarkSent/Rollback
	// call silently failed upstream (only logged) or a path was missed, we don't want
	// subscribers stranded in 'inflight' forever after the pipe exits.
	if n, err := p.m.store.ResetCampaignLedgerInflight(p.camp.ID); err != nil {
		p.m.log.Printf("error resetting residual inflight ledger rows on cleanup (%s): %v", p.camp.Name, err)
	} else if n > 0 {
		p.m.log.Printf("reset %d residual inflight ledger rows on cleanup (%s)", n, p.camp.Name)
	}

	if err := p.m.store.FinalizeCampaignLedgerStats(p.camp.ID); err != nil {
		p.m.log.Printf("error finalizing campaign ledger stats (%s): %v", p.camp.Name, err)
	}

	// The campaign was auto-paused due to errors.
	if p.withErrors.Load() {
		if err := p.m.store.UpdateCampaignStatus(p.camp.ID, models.CampaignStatusPaused); err != nil {
			p.m.log.Printf("error updating campaign (%s) status to %s: %v", p.camp.Name, models.CampaignStatusPaused, err)
			return
		} else {
			p.m.log.Printf("set campaign (%s) to %s", p.camp.Name, models.CampaignStatusPaused)
		}

		reason := "Too many errors"
		if p.stalls >= maxStalledAttempts {
			reason = "No progress after repeated campaign attempts"
		}
		_ = p.m.sendNotif(p.camp, models.CampaignStatusPaused, reason)
		return
	}

	// The campaign was manually stopped (pause, cancel).
	if p.stopped.Load() {
		p.m.log.Printf("stop processing campaign (%s)", p.camp.Name)
		return
	}

	if test := p.camp.SubjectTest; test != nil && test.Winner == "" {
		next := time.Now().Add(time.Duration(p.camp.SubjectSettings.Defaults().Hours) * time.Hour)
		if test.DecideAt != "" {
			next, _ = time.Parse(time.RFC3339, test.DecideAt)
		}
		if err := p.m.store.ScheduleCampaignBatch(p.camp.ID, next); err != nil {
			p.m.log.Printf("error scheduling subject decision (%s): %v", p.camp.Name, err)
		}
		return
	}
	if p.batchHasMore {
		nextAt := nextBatchScheduleTime(p.camp.SendAt.Time, time.Now(), p.camp.Batching())
		if err := p.m.store.ScheduleCampaignBatch(p.camp.ID, nextAt); err != nil {
			p.m.log.Printf("error scheduling next campaign batch (%s): %v", p.camp.Name, err)
			return
		}
		p.m.log.Printf("scheduled next campaign batch (%s) at %s", p.camp.Name, nextAt.Format(time.RFC3339))
		return
	}

	// Campaign wasn't manually stopped and subscribers were naturally exhausted.
	// Fetch the up-to-date campaign status from the DB.
	c, err := p.m.store.GetCampaign(p.camp.ID)
	if err != nil {
		p.m.log.Printf("error fetching campaign (%s) for ending: %v", p.camp.Name, err)
		return
	}

	// If a running campaign has exhausted subscribers, it's finished.
	if c.Status == models.CampaignStatusRunning {
		c.Status = models.CampaignStatusFinished
		if err := p.m.store.UpdateCampaignStatus(p.camp.ID, models.CampaignStatusFinished); err != nil {
			p.m.log.Printf("error finishing campaign (%s): %v", p.camp.Name, err)
			return
		} else {
			p.m.log.Printf("campaign (%s) finished", p.camp.Name)
		}
	} else {
		p.m.log.Printf("finish processing campaign (%s)", p.camp.Name)
		return
	}

	// Notify admin.
	_ = p.m.sendNotif(c, c.Status, "")
}

func nextBatchScheduleTime(anchor time.Time, now time.Time, cfg models.CampaignBatching) time.Time {
	if !cfg.Enabled || cfg.RepeatValue < 1 {
		return now
	}

	loc := batchLocation(anchor, cfg)
	next := anchor
	if next.IsZero() {
		next = now
	}
	next = next.In(loc)
	now = now.In(loc)

	for i := 0; i < 4096; i++ {
		if !batchDayAllowed(next, cfg.Days) {
			next = startOfNextDay(next, cfg.StartTime)
			continue
		}

		if adjusted, ok := batchWindowAdjusted(next, cfg.StartTime, cfg.EndTime); ok {
			if adjusted.After(now) {
				return adjusted
			}
			next = addBatchInterval(adjusted, cfg)
			continue
		}
		next = startOfNextDay(next, cfg.StartTime)
	}

	return next
}

func addBatchInterval(t time.Time, cfg models.CampaignBatching) time.Time {
	switch cfg.RepeatUnit {
	case "days":
		return t.AddDate(0, 0, cfg.RepeatValue)
	case "quarter_hours":
		return t.Add(time.Duration(cfg.RepeatValue*15) * time.Minute)
	default:
		return t.Add(time.Duration(cfg.RepeatValue) * time.Hour)
	}
}

func batchLocation(base time.Time, cfg models.CampaignBatching) *time.Location {
	if strings.TrimSpace(cfg.Timezone) != "" {
		if loc, err := time.LoadLocation(strings.TrimSpace(cfg.Timezone)); err == nil {
			return loc
		}
	}
	if !base.IsZero() && base.Location() != nil {
		return base.Location()
	}
	return time.Local
}

func batchDayAllowed(t time.Time, days []string) bool {
	if len(days) == 0 {
		return true
	}
	day := strings.ToLower(t.Weekday().String()[:3])
	for _, allowed := range days {
		if strings.ToLower(allowed) == day {
			return true
		}
	}
	return false
}

func batchWindowAdjusted(t time.Time, startTime string, endTime string) (time.Time, bool) {
	startHour, startMinute, hasStart := parseClock(startTime)
	endHour, endMinute, hasEnd := parseClock(endTime)

	if hasStart {
		start := time.Date(t.Year(), t.Month(), t.Day(), startHour, startMinute, 0, 0, t.Location())
		if t.Before(start) {
			t = start
		}
	}

	if hasEnd {
		end := time.Date(t.Year(), t.Month(), t.Day(), endHour, endMinute, 0, 0, t.Location())
		if t.After(end) {
			return time.Time{}, false
		}
	}

	return t, true
}

func startOfNextDay(t time.Time, startTime string) time.Time {
	next := t.AddDate(0, 0, 1)
	hour, minute, ok := parseClock(startTime)
	if !ok {
		// If startTime is invalid or empty, reset to start-of-day.
		// Keeping the current hour can lock scheduling out when endTime is earlier.
		return time.Date(next.Year(), next.Month(), next.Day(), 0, 0, 0, 0, next.Location())
	}
	return time.Date(next.Year(), next.Month(), next.Day(), hour, minute, 0, 0, next.Location())
}

func parseClock(value string) (int, int, bool) {
	if strings.TrimSpace(value) == "" {
		return 0, 0, false
	}
	parsed, err := time.Parse("15:04", value)
	if err != nil {
		return 0, 0, false
	}
	return parsed.Hour(), parsed.Minute(), true
}

// finishProducing releases cleanup once, including during shutdown.
func (p *pipe) finishProducing() { p.producerDone.Do(func() { close(p.done) }) }
