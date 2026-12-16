package main

import (
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
	"github.com/compdani/list_pocket/internal/apperr"
)

const defaultOptinMinutes = 30

func optinMinutes(n int) int {
	if n < 1 || n > 1440 {
		return defaultOptinMinutes
	}
	return n
}

// rollingLimit retains only accepted attempts. The lock covers both checking
// and reservation, including when several requests arrive before mail queues.
type rollingLimit struct {
	mu      sync.Mutex
	entries map[string][]time.Time
	cleanup time.Time
}

func (l *rollingLimit) reserve(key string, now time.Time, capacity int, window, cooldown time.Duration) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.entries == nil {
		l.entries = make(map[string][]time.Time)
	}
	cutoff := now.Add(-window)
	if !now.Before(l.cleanup) {
		for k, times := range l.entries {
			if !times[len(times)-1].After(cutoff) {
				delete(l.entries, k)
			}
		}
		l.cleanup = now.Add(time.Minute)
	}
	times := l.entries[key]
	// Bound memory even with a stream of distinct source addresses.
	if len(times) == 0 && len(l.entries) >= 100000 {
		return time.Minute
	}
	for len(times) > 0 && !times[0].After(cutoff) {
		times = times[1:]
	}
	var wait time.Duration
	if len(times) >= capacity {
		wait = times[0].Add(window).Sub(now)
	}
	if len(times) > 0 {
		wait = max(wait, times[len(times)-1].Add(cooldown).Sub(now))
	}
	if wait > 0 {
		return wait
	}
	l.entries[key] = append(times, now)
	return 0
}

func (a *App) limitRequests(limit *rollingLimit) func(*pbcore.RequestEvent) error {
	return func(re *pbcore.RequestEvent) error {
		return a.checkRequestLimit(limit, re, re.Next)
	}
}

// Use the same budget for native password requests, including collection ID aliases.
func (a *App) bindPasswordLimit() {
	a.pb.OnRecordAuthWithPasswordRequest("users").Bind(&hook.Handler[*pbcore.RecordAuthWithPasswordRequestEvent]{
		Id: "listpocket-password-limit",
		Func: func(e *pbcore.RecordAuthWithPasswordRequestEvent) error {
			return a.checkRequestLimit(&a.authLimit, e.RequestEvent, e.Next)
		},
	})
}

func (a *App) checkRequestLimit(limit *rollingLimit, re *pbcore.RequestEvent, next func() error) error {
	wait := limit.reserve(clientIP(re), time.Now(), 10, time.Minute, 0)
	if wait == 0 {
		return next()
	}
	re.Response.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
	msg := a.i18n.T("globals.messages.rateLimited")
	if re.Request.URL.Path == "/subscription/form" {
		return renderTpl(re, http.StatusTooManyRequests, tplMessage, makeMsgTpl(a.i18n.T("public.errorTitle"), "", msg))
	}
	return writeAppError(re, apperr.New(http.StatusTooManyRequests, msg))
}

func (l *rollingLimit) allowOptin(email string, minutes int, now time.Time) bool {
	return l.reserve(strings.ToLower(strings.TrimSpace(email)), now, 3, 24*time.Hour, time.Duration(optinMinutes(minutes))*time.Minute) == 0
}
