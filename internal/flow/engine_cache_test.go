package flow

import (
	"sync"
	"testing"
)

func TestWaitEventSetIsConservativeUntilSeeded(t *testing.T) {
	e := &Engine{}
	if !e.mayHaveWaiters("contact.updated") {
		t.Fatal("unseeded engine must always look for waiters")
	}
	e.noteWaitEvent("order.paid")
	if !e.mayHaveWaiters("contact.updated") {
		t.Fatal("noting a wait must not make an unseeded engine skip lookups")
	}
	e.waitEventsMu.Lock()
	e.waitEventsSeeded = true
	e.waitEventsMu.Unlock()
	if e.mayHaveWaiters("contact.updated") {
		t.Fatal("seeded engine should skip events nobody waits on")
	}
	if !e.mayHaveWaiters("order.paid") {
		t.Fatal("seeded engine must keep noted wait events")
	}
}

func TestLockRunReleasesEntries(t *testing.T) {
	e := &Engine{runLocks: map[string]*runLock{}}
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer e.lockRun("r1")()
		}()
	}
	wg.Wait()
	if len(e.runLocks) != 0 {
		t.Fatalf("run locks leaked: %d", len(e.runLocks))
	}
}

func TestCompileCodeCachesPrograms(t *testing.T) {
	a, err := compileCode("return 1")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := compileCode("return 1")
	if a != b {
		t.Fatal("expected the cached program")
	}
	if _, err := compileCode("return ("); err == nil {
		t.Fatal("syntax errors must still be reported")
	}
}
