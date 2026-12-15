package main

import (
	"io"
	"log"
	"sync"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase"
	appcore "github.com/compdani/list_pocket/internal/core"
	"github.com/compdani/list_pocket/internal/pbdb"
)

// Concurrent hits are committed (possibly in shared transactions) and
// waitTracking returns only after every one of them is durable.
func TestTrackWriteBatchesAndDrains(t *testing.T) {
	a := newSetupTestApp(t)
	pb := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir()})
	if err := pb.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pb.ResetBootstrapState() })
	db, err := pbdb.NewFromPocketBase(pb)
	if err != nil {
		t.Fatal(err)
	}
	logger := log.New(io.Discard, "", 0)
	a.core = appcore.New(&appcore.Opt{DB: db, I18n: a.i18n, Log: logger}, &appcore.Hooks{})
	if _, err := db.Exec(`CREATE TABLE track_probe (n INTEGER NOT NULL)`); err != nil {
		t.Fatal(err)
	}

	const hits = 500
	var wg sync.WaitGroup
	for i := range hits {
		wg.Go(func() {
			a.trackWrite(func() (*appcore.PendingWrite, error) {
				if i%50 == 0 {
					return nil, nil // unknown target: nothing to record
				}
				return &appcore.PendingWrite{Query: `INSERT INTO track_probe (n) VALUES (?)`, Args: []any{i}}, nil
			}, "track probe: %v")
		})
	}
	wg.Wait()
	a.waitTracking()

	var n int
	if err := db.Get(&n, `SELECT COUNT(*) FROM track_probe`); err != nil {
		t.Fatal(err)
	}
	if want := hits - hits/50; n != want {
		t.Fatalf("recorded %d views, want %d", n, want)
	}

	// A failing write in a batch must not drop its neighbours.
	if err := a.core.ExecPendingWrites([]appcore.PendingWrite{
		{Query: `INSERT INTO track_probe (n) VALUES (?)`, Args: []any{-1}},
		{Query: `INSERT INTO missing_table (n) VALUES (?)`, Args: []any{-2}},
		{Query: `INSERT INTO track_probe (n) VALUES (?)`, Args: []any{-3}},
	}); err == nil {
		t.Fatal("expected the bad write's error")
	}
	if err := db.Get(&n, `SELECT COUNT(*) FROM track_probe WHERE n < 0`); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("good writes in a failed batch = %d, want 2", n)
	}
}
