package main

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func TestAIBuilderEvictsFinishedJobs(t *testing.T) {
	s := &aiBuilderService{jobs: map[string]*aiBuilderJob{}}
	now := time.Now()
	s.jobs["old"] = &aiBuilderJob{ID: "old", Status: aiBuilderStatusSuccess, UpdatedAt: now.Add(-2 * aiBuilderJobTTL)}
	s.jobs["running"] = &aiBuilderJob{ID: "running", Status: aiBuilderStatusRunning, UpdatedAt: now.Add(-2 * aiBuilderJobTTL)}
	for i := 0; i < aiBuilderMaxJobs+5; i++ {
		id := strings.Repeat("x", 1) + time.Duration(i).String()
		s.jobs[id] = &aiBuilderJob{ID: id, Status: aiBuilderStatusFailed, UpdatedAt: now.Add(time.Duration(i) * time.Millisecond)}
	}
	s.evictJobsLocked(now)
	if _, ok := s.jobs["old"]; ok {
		t.Fatal("expired job kept")
	}
	if _, ok := s.jobs["running"]; !ok {
		t.Fatal("running job evicted")
	}
	if len(s.jobs) > aiBuilderMaxJobs {
		t.Fatalf("jobs = %d, cap %d", len(s.jobs), aiBuilderMaxJobs)
	}
}

func TestAIBuilderAttachmentSizeWithoutDecode(t *testing.T) {
	for _, n := range []int{1, 2, 3, 4, 100} {
		enc := base64.StdEncoding.EncodeToString(make([]byte, n))
		if got := base64DecodedLen(enc); got != n {
			t.Fatalf("base64DecodedLen(%d bytes) = %d", n, got)
		}
	}
	req := &aiBuilderGenerateReq{StatusAttachments: []aiBuilderStatusAttachment{{Filename: "a.png", MimeType: "image/png", Data: "!!!!"}}}
	if err := validateAIBuilderStatusAttachments(req); err == nil {
		t.Fatal("invalid base64 accepted")
	}
	req.StatusAttachments[0].Data = base64.StdEncoding.EncodeToString([]byte("png"))
	if err := validateAIBuilderStatusAttachments(req); err != nil {
		t.Fatal(err)
	}
	req.StatusAttachments[0].Data = base64.StdEncoding.EncodeToString(make([]byte, aiBuilderMaxStatusAttachmentBytes+1))
	if err := validateAIBuilderStatusAttachments(req); err == nil {
		t.Fatal("oversized attachment accepted")
	}
}

// Stream watchers are woken by job changes instead of polling.
func TestAIBuilderWatchSignalsChanges(t *testing.T) {
	s := &aiBuilderService{jobs: map[string]*aiBuilderJob{}, cancels: map[string]context.CancelFunc{}}
	s.jobs["j"] = &aiBuilderJob{ID: "j", Status: aiBuilderStatusQueued}
	ch := s.Watch("j")
	if again := s.Watch("j"); again != ch {
		t.Fatal("watchers of one job should share a signal")
	}
	select {
	case <-ch:
		t.Fatal("signalled before any change")
	default:
	}
	if _, err := s.Cancel("j"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatal("cancel did not wake watchers")
	}
	if next := s.Watch("j"); next == ch {
		t.Fatal("a fired signal must be replaced")
	}
}
