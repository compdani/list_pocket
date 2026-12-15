package main

import "sync"

// User-triggered system e-mails (password reset, opt-in confirmation,
// self-service data export) go out off the request path so SMTP latency
// doesn't hold HTTP handlers, and so a forgot-password response takes the same
// time whether or not the address exists. A few workers drain a bounded
// queue; when it is full the send runs inline (nothing is dropped), which also
// applies backpressure. Shutdown and tests drain it with wait.
const (
	bgMailWorkers   = 2
	bgMailQueueSize = 256
)

type bgMailer struct {
	once sync.Once
	jobs chan func()
	wg   sync.WaitGroup // pending sends
}

func (q *bgMailer) send(fn func()) {
	q.once.Do(func() {
		q.jobs = make(chan func(), bgMailQueueSize)
		for i := 0; i < bgMailWorkers; i++ {
			go func() {
				for job := range q.jobs {
					job()
					q.wg.Done()
				}
			}()
		}
	})
	q.wg.Add(1)
	select {
	case q.jobs <- fn:
	default:
		fn()
		q.wg.Done()
	}
}

// wait blocks until every queued send has been handed to the messenger.
func (q *bgMailer) wait() { q.wg.Wait() }

// waitBackgroundMail drains queued system e-mails (shutdown and tests).
func (a *App) waitBackgroundMail() {
	if a.bgMail != nil {
		a.bgMail.wait()
	}
}

// sendMailAsync queues fn on the app's background mailer, falling back to a
// synchronous send when none is configured.
func (a *App) sendMailAsync(fn func()) {
	if a.bgMail == nil {
		fn()
		return
	}
	a.bgMail.send(fn)
}
