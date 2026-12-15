package pbdb

import (
	"context"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"github.com/jmoiron/sqlx"
	_ "modernc.org/sqlite"
)

func TestIsReadOnlySQL(t *testing.T) {
	cases := []struct {
		sql  string
		want bool
	}{
		{"SELECT * FROM subscribers", true},
		{"  select id from lists where id = ?", true},
		{"-- count\nSELECT COUNT(*) FROM subscribers", true},
		{"/* stats */ SELECT 1", true},
		{"WITH s AS (SELECT id FROM subscribers) SELECT COUNT(*) FROM s", true},
		{"INSERT INTO lists (name) VALUES (?) RETURNING id", false},
		{"UPDATE subscribers SET status = ?", false},
		{"DELETE FROM bounces", false},
		{"WITH s AS (SELECT id FROM subscribers) DELETE FROM lists WHERE id IN s", false},
		{"WITH s AS (SELECT id FROM t) UPDATE x SET y = 1", false},
		{"PRAGMA optimize", false},
		{"VACUUM", false},
		{"", false},
	}
	for _, c := range cases {
		if got := isReadOnlySQL(c.sql); got != c.want {
			t.Errorf("isReadOnlySQL(%q) = %v, want %v", c.sql, got, c.want)
		}
	}
}

func TestNewFromPocketBaseRoutesReads(t *testing.T) {
	pb := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir()})
	if err := pb.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pb.ResetBootstrapState() })

	db, err := NewFromPocketBase(pb)
	if err != nil {
		t.Fatal(err)
	}
	if db.reader == nil || db.reader.DB == db.DB.DB {
		t.Fatal("expected a separate read pool")
	}
	if db.pick("SELECT 1") != db.reader || db.pick("DELETE FROM t") != db.DB {
		t.Fatal("queries routed to the wrong pool")
	}

	if _, err := db.Exec(`CREATE TABLE pbdb_t (v TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO pbdb_t (v) VALUES (?)`, "x"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.Get(&n, `SELECT COUNT(*) FROM pbdb_t`); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("read pool saw %d rows, want 1", n)
	}
}

func TestContextQueriesRouteToReader(t *testing.T) {
	open := func(v string) *sqlx.DB {
		db, err := sqlx.Open("sqlite", ":memory:")
		if err != nil {
			t.Fatal(err)
		}
		db.SetMaxOpenConns(1)
		t.Cleanup(func() { _ = db.Close() })
		if _, err := db.Exec(`CREATE TABLE pool (v TEXT)`); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO pool (v) VALUES (?)`, v); err != nil {
			t.Fatal(err)
		}
		return db
	}
	db := &DB{DB: open("writer"), reader: open("reader")}
	ctx := context.Background()

	var got string
	if err := sqlx.GetContext(ctx, db, &got, `SELECT v FROM pool`); err != nil || got != "reader" {
		t.Fatalf("sqlx.GetContext = %q, %v; want reader", got, err)
	}
	var all []string
	if err := sqlx.SelectContext(ctx, db, &all, `SELECT v FROM pool`); err != nil || len(all) != 1 || all[0] != "reader" {
		t.Fatalf("sqlx.SelectContext = %v, %v; want [reader]", all, err)
	}
	if err := db.QueryRowxContext(ctx, `SELECT v FROM pool`).Scan(&got); err != nil || got != "reader" {
		t.Fatalf("QueryRowxContext = %q, %v", got, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT v FROM pool`).Scan(&got); err != nil || got != "reader" {
		t.Fatalf("QueryRowContext = %q, %v", got, err)
	}
	rows, err := db.QueryContext(ctx, `SELECT v FROM pool`)
	if err != nil {
		t.Fatal(err)
	}
	rows.Next()
	_ = rows.Scan(&got)
	rows.Close()
	if got != "reader" {
		t.Fatalf("QueryContext = %q", got)
	}
	// Writes (and RETURNING) stay on the writer.
	if err := db.QueryRowxContext(ctx, `INSERT INTO pool (v) VALUES ('w2') RETURNING v`).Scan(&got); err != nil || got != "w2" {
		t.Fatalf("RETURNING = %q, %v", got, err)
	}
	var n int
	if err := db.DB.Get(&n, `SELECT COUNT(*) FROM pool`); err != nil || n != 2 {
		t.Fatalf("writer rows = %d, %v; want 2", n, err)
	}
}
