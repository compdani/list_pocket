package manager

import (
	"errors"
	"io"
	"log"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/compdani/list_pocket/models"
	"github.com/paulbellamy/ratecounter"
)

type failingBatchStore struct {
	testStore
	subs      []models.Subscriber
	rollbacks int
}

func (s *failingBatchStore) NextSubscribers(int, int) ([]models.Subscriber, bool, error) {
	return s.subs, true, nil
}

func (s *failingBatchStore) RollbackCampaignLedgerInflight(int, string) error {
	s.rollbacks++
	return nil
}

func newTestPipe(m *Manager) *pipe {
	return &pipe{
		camp: &models.Campaign{Base: models.Base{RecordID: "camprid01234501"}, Messenger: "email", Body: "x"},
		rate: ratecounter.NewRateCounter(time.Minute),
		done: make(chan struct{}),
		stop: make(chan struct{}),
		m:    m,
	}
}

// A batch where every message fails to render must stop the pipe instead of
// reporting more work, otherwise Run would reclaim the same rows in a tight loop.
func TestNextSubscribersStopsWhenNothingRenders(t *testing.T) {
	store := &failingBatchStore{subs: []models.Subscriber{
		{Base: models.Base{RecordID: "subrid000000001"}, Email: "a@example.com"},
		{Base: models.Base{RecordID: "subrid000000002"}, Email: "b@example.com"},
	}}
	m := New(Config{BatchSize: 10, MaxSendErrors: 1000}, store, nil, log.New(io.Discard, "", 0))
	p := newTestPipe(m)
	// The campaign template is intentionally not compiled, so rendering fails.
	p.camp.ContentType = "html"

	has, err := p.NextSubscribers()
	if err != nil {
		t.Fatal(err)
	}
	if has {
		t.Fatal("reported more work after a batch that rendered nothing")
	}
	if !p.stopped.Load() || !p.withErrors.Load() {
		t.Fatalf("pipe should be stopped with errors, stopped=%v withErrors=%v", p.stopped.Load(), p.withErrors.Load())
	}
	if store.rollbacks != 2 {
		t.Fatalf("rollbacks = %d, want 2", store.rollbacks)
	}
}

type campaignProbe struct {
	testStore
	mu                            sync.Mutex
	prepares, resets              int
	mixed, emptyRetry, resetError bool
	sampleVariant                 string
	scheduledAt                   time.Time
	fetches                       []time.Time
	fetchErr                      error
	more                          bool
	status                        string
	rollbacks, sent               int
	writeGate                     chan struct{}
}

func (s *campaignProbe) NextSubscribers(id, limit int) ([]models.Subscriber, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fetches = append(s.fetches, time.Now())
	if id == 1 && s.fetchErr != nil {
		return nil, false, s.fetchErr
	}
	if s.emptyRetry && len(s.fetches) > 1 {
		return nil, false, nil
	}
	if s.mixed && len(s.fetches) == 1 {
		return []models.Subscriber{
			{Base: models.Base{RecordID: "subrid000000002"}, Email: "b@example.com"},
			{Base: models.Base{RecordID: "subrid000000001"}, Email: "a@example.com"},
		}, false, nil
	}
	return []models.Subscriber{{Base: models.Base{RecordID: "subrid000000001"}, Email: "a@example.com", SubjectVariant: s.sampleVariant}}, s.more, nil
}

func (s *campaignProbe) RollbackCampaignLedgerInflight(int, string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rollbacks++
	return nil
}

func (s *campaignProbe) MarkCampaignLedgerSent(int, string) error {
	if s.writeGate != nil {
		<-s.writeGate
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent++
	return nil
}

func (s *campaignProbe) UpdateCampaignStatus(_ int, status string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status = status
	return nil
}

func (s *campaignProbe) GetCampaign(int) (*models.Campaign, error) {
	return &models.Campaign{Status: models.CampaignStatusRunning}, nil
}

type probeMessenger struct {
	mu        sync.Mutex
	failOn    int
	fail      bool
	succeedOn int
	calls     int
	subjects  []string
}

func (*probeMessenger) Name() string { return "email" }
func (*probeMessenger) Close() error { return nil }
func (*probeMessenger) Flush() error { return nil }

func (m *probeMessenger) Push(msg models.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls++
	m.subjects = append(m.subjects, msg.Subject)
	if m.calls == m.failOn || (m.fail && m.calls != m.succeedOn) {
		return errors.New("delivery failed")
	}
	return nil
}

func probeCampaign(t *testing.T, store *campaignProbe, messenger *probeMessenger) (*Manager, *pipe) {
	t.Helper()
	m := New(Config{BatchSize: 1, MessageRate: 100}, store, nil, log.New(io.Discard, "", 0))
	m.fnNotify = func(string, any) error { return nil }
	if err := m.AddMessenger(messenger); err != nil {
		t.Fatal(err)
	}
	p, err := m.newPipe(&models.Campaign{Base: models.Base{ID: 1, RecordID: "camprid01234501"}, Messenger: "email", ContentType: models.CampaignContentTypeVisual, Body: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	m.nextPipes <- p
	return m, p
}

func TestStoppedCampaignNeverFetches(t *testing.T) {
	for _, auto := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			store := &campaignProbe{more: true}
			m, p := probeCampaign(t, store, &probeMessenger{})
			defer m.Close()
			if auto {
				m.cfg.MaxSendErrors = 1
				p.OnError()
			} else {
				m.StopCampaign(1)
			}
			go m.Run()
			synctest.Wait()
			if len(store.fetches) != 0 || store.rollbacks != 0 || len(m.pipes) != 0 {
				t.Fatalf("stopped campaign did work: %+v", store)
			}
			if auto && store.status != models.CampaignStatusPaused || !auto && store.status != "" {
				t.Fatalf("unexpected status %q", store.status)
			}
		})
	}
}

func TestCampaignBackoffAndPause(t *testing.T) {
	for _, mode := range []string{"fetch", "delivery", "last batch"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store := &campaignProbe{more: mode != "last batch"}
				if mode == "fetch" {
					store.fetchErr = errors.New("db busy")
				}
				m, _ := probeCampaign(t, store, &probeMessenger{fail: true})
				defer m.Close()
				go m.Run()
				time.Sleep(time.Minute)
				synctest.Wait()
				f := store.fetches
				if len(f) != 3 || f[1].Sub(f[0]) != 5*time.Second || f[2].Sub(f[1]) != 10*time.Second || store.status != models.CampaignStatusPaused || len(m.pipes) != 0 {
					t.Fatalf("unexpected retries or status: %+v", store)
				}
				if mode != "fetch" && store.rollbacks != 3 {
					t.Fatalf("rollbacks=%d", store.rollbacks)
				}
			})
		})
	}
}

func TestStopInterruptsCampaignBackoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &campaignProbe{fetchErr: errors.New("db busy")}
		m, _ := probeCampaign(t, store, &probeMessenger{})
		defer m.Close()
		go m.Run()
		synctest.Wait()
		m.StopCampaign(1)
		synctest.Wait()
		if len(m.pipes) != 0 || len(store.fetches) != 1 || store.status != "" {
			t.Fatalf("stop didn't release campaign: %+v", store)
		}
	})
}

func TestCampaignWaitsForLedgerBeforeFinishing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &campaignProbe{writeGate: make(chan struct{})}
		m, _ := probeCampaign(t, store, &probeMessenger{})
		defer m.Close()
		go m.Run()
		synctest.Wait()
		premature := store.status != "" || len(store.fetches) != 1
		close(store.writeGate)
		time.Sleep(2 * time.Minute) // Let the send-rate counter expire on the virtual clock.
		synctest.Wait()
		if premature || store.status != models.CampaignStatusFinished || store.sent != 1 || len(store.fetches) != 1 {
			t.Fatalf("invalid cleanup order: %+v", store)
		}
	})
}

func TestProgressResetsCampaignBackoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &campaignProbe{more: true}
		m, _ := probeCampaign(t, store, &probeMessenger{fail: true, succeedOn: 3})
		defer m.Close()
		go m.Run()
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		f := store.fetches
		if len(f) != 6 || store.sent != 1 || store.status != models.CampaignStatusPaused || f[4].Sub(f[3]) < 5*time.Second || f[4].Sub(f[3]) >= 6*time.Second {
			t.Fatalf("successful delivery did not reset backoff: %+v", store)
		}
	})
}

func TestCampaignBackoffDoesNotBlockOtherCampaigns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &campaignProbe{fetchErr: errors.New("db busy")}
		m, _ := probeCampaign(t, store, &probeMessenger{})
		defer m.Close()
		go m.Run()
		synctest.Wait()
		other, err := m.newPipe(&models.Campaign{Base: models.Base{ID: 2, RecordID: "camprid01234502"}, Messenger: "email", ContentType: models.CampaignContentTypeVisual, Body: "hello"})
		if err != nil {
			t.Fatal(err)
		}
		m.nextPipes <- other
		synctest.Wait()
		finished := store.sent == 1 && store.status == models.CampaignStatusFinished && len(store.fetches) == 2
		m.StopCampaign(1)
		time.Sleep(2 * time.Minute)
		if !finished {
			t.Fatal("second campaign did not finish during backoff")
		}
	})
}

func (s *campaignProbe) PrepareCampaign(*models.Campaign) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prepares++
	return nil
}

func (s *campaignProbe) ResetCampaignLedgerInflight(int) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resets++
	if s.resetError && s.resets == 2 {
		return 0, errors.New("reset failed")
	}
	return 0, nil
}

func (s *campaignProbe) ScheduleCampaignBatch(id int, at time.Time) error {
	s.scheduledAt = at
	return s.UpdateCampaignStatus(id, models.CampaignStatusScheduled)
}

func TestMixedLastBatchRetainsPending(t *testing.T) {
	for _, scheduled := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			store := &campaignProbe{mixed: true}
			m, p := probeCampaign(t, store, &probeMessenger{failOn: 2})
			defer m.Close()
			m.cfg.BatchSize = 2
			if scheduled {
				p.camp.Attribs = models.MergeCampaignBatching(nil, models.CampaignBatching{Enabled: true, BatchSize: 2, RepeatValue: 1})
			}
			go m.Run()
			time.Sleep(2 * time.Minute)
			synctest.Wait()
			if store.prepares != 1 || store.rollbacks != 1 {
				t.Fatalf("prepares=%d rollbacks=%d", store.prepares, store.rollbacks)
			}
			if scheduled {
				if store.status != models.CampaignStatusScheduled || store.sent != 1 {
					t.Fatal("pending recipient not scheduled")
				}
			} else if store.status != models.CampaignStatusFinished || store.sent != 2 || len(store.fetches) != 2 {
				t.Fatal("mixed last batch finished before retry")
			}
		})
	}
}

func TestEmptyRetryClearsSchedule(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &campaignProbe{more: true, emptyRetry: true}
		m, p := probeCampaign(t, store, &probeMessenger{fail: true})
		defer m.Close()
		p.camp.Attribs = models.MergeCampaignBatching(nil, models.CampaignBatching{Enabled: true, BatchSize: 1, RepeatValue: 1})
		go m.Run()
		time.Sleep(time.Minute)
		synctest.Wait()
		if store.status != models.CampaignStatusFinished || len(store.fetches) != 2 {
			t.Fatal("empty retry scheduled a phantom batch")
		}
	})
}

func TestResetFailurePausesBeforeReclaim(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &campaignProbe{fetchErr: errors.New("fetch failed"), resetError: true}
		m, _ := probeCampaign(t, store, &probeMessenger{})
		defer m.Close()
		go m.Run()
		time.Sleep(time.Minute)
		synctest.Wait()
		if len(store.fetches) != 1 || store.status != models.CampaignStatusPaused {
			t.Fatal("retried after failed claim reset")
		}
	})
}

func TestShutdownInterruptsCampaignRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &campaignProbe{fetchErr: errors.New("busy")}
		m, _ := probeCampaign(t, store, &probeMessenger{})
		go m.Run()
		synctest.Wait()
		start := time.Now()
		m.Close()
		if time.Since(start) != 0 || len(store.fetches) != 1 || store.status != "" {
			t.Fatal("shutdown waited or retried")
		}
	})
}

func TestStoppedRateWaitDoesNotConsumeSlot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := New(Config{MessageRate: 1}, testStore{}, nil, log.New(io.Discard, "", 0))
		defer m.Close()
		p := newTestPipe(m)
		msg := models.Message{Messenger: "email"}
		start := time.Now()
		if !m.deliverySlot(msg, nil) {
			t.Fatal("first slot unavailable")
		}
		done := make(chan bool, 1)
		go func() { done <- m.deliverySlot(msg, p) }()
		synctest.Wait()
		p.Stop(false)
		if <-done || !m.deliverySlot(msg, nil) || time.Since(start) != time.Second {
			t.Fatal("cancelled reservation consumed a slot")
		}
	})
}

func TestInvalidCampaignTemplatePauses(t *testing.T) {
	store := &statusRecordingStore{}
	m := New(Config{}, store, nil, log.New(io.Discard, "", 0))
	defer m.Close()
	if err := m.AddMessenger(&probeMessenger{}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.newPipe(&models.Campaign{Messenger: "email", ContentType: models.CampaignContentTypeVisual, Body: "{{ invalid"}); err == nil || store.status != models.CampaignStatusPaused {
		t.Fatalf("invalid template: err=%v status=%s", err, store.status)
	}
}

func TestBeginShutdownDuringLastBatch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &campaignProbe{mixed: true}
		m, _ := probeCampaign(t, store, &probeMessenger{})
		defer m.Close()
		go m.Run()
		synctest.Wait()
		m.BeginShutdown()
		synctest.Wait()
		time.Sleep(2 * time.Minute)
		if store.status != "" || store.sent != 1 || store.rollbacks != 1 {
			t.Fatalf("interrupted batch status %q, sent=%d, pending=%d", store.status, store.sent, store.rollbacks)
		}
	})
}

func TestRateLimitedCampaignLeavesTransactionalWorkerAvailable(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &campaignProbe{mixed: true}
		msgr := &probeMessenger{}
		m, _ := probeCampaign(t, store, msgr)
		defer m.Close()
		m.cfg.SlidingWindow = true
		m.cfg.SlidingWindowRate = 1
		m.cfg.SlidingWindowDuration = time.Hour
		go m.Run()
		synctest.Wait()
		if err := m.PushMessage(models.Message{Messenger: "email"}); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		calls := msgr.calls
		m.StopCampaign(1)
		time.Sleep(2 * time.Minute)
		if calls != 2 {
			t.Fatalf("transactional delivery starved: %d calls", calls)
		}
	})
}

type supersededStore struct {
	testStore
	status string
	writes int
}

func (s *supersededStore) GetCampaign(int) (*models.Campaign, error) {
	return &models.Campaign{Status: s.status}, nil
}
func (s *supersededStore) UpdateCampaignStatus(int, string) error {
	s.writes++
	return errors.New("status changed concurrently")
}

func TestSupersededCampaignDoesNotNotify(t *testing.T) {
	for _, scenario := range []string{"rescheduled", "cancelled during finish", "cancelled during pause"} {
		t.Run(scenario, func(t *testing.T) {
			store := &supersededStore{status: models.CampaignStatusRunning}
			if scenario == "rescheduled" {
				store.status = models.CampaignStatusScheduled
			}
			m := New(Config{}, store, nil, log.New(io.Discard, "", 0))
			defer m.Close()
			m.fnNotify = func(string, any) error { t.Fatal("unexpected notification"); return nil }
			p := newTestPipe(m)
			if scenario == "cancelled during pause" {
				p.Stop(true)
			}
			p.cleanup()
			if scenario == "rescheduled" && store.writes != 0 {
				t.Fatal("tried to finish a scheduled campaign")
			}
		})
	}
}

func TestSubjectWinnerDelivery(t *testing.T) {
	for _, winner := range []string{"", "A", "B"} {
		synctest.Test(t, func(t *testing.T) {
			store := &campaignProbe{}
			messenger := &probeMessenger{}
			m, p := probeCampaign(t, store, messenger)
			defer m.Close()
			m.cfg.IndividualTracking = true
			p.camp.Subject = "First"
			p.camp.SubjectB = "Second {{ .Subscriber.Email }}"
			p.camp.SubjectTest = &models.SubjectTest{Winner: winner}
			p.camp.SubjectSettings.Hours = 6
			deadline := time.Now().Add(6 * time.Hour)
			if winner == "" {
				store.sampleVariant = "B"
			}
			go m.Run()
			time.Sleep(2 * time.Minute)
			synctest.Wait()
			status, want := models.CampaignStatusFinished, "First"
			if winner == "" {
				want = "Second a@example.com"
				status = models.CampaignStatusScheduled
				if !store.scheduledAt.Equal(deadline) {
					t.Fatalf("scheduled at %v want %v", store.scheduledAt, deadline)
				}
			}
			if winner == "B" {
				want = "Second a@example.com"
			}
			if store.status != status || len(messenger.subjects) != 1 || messenger.subjects[0] != want {
				t.Fatalf("winner %q, status %q, subjects %v", winner, store.status, messenger.subjects)
			}
		})
	}
}
