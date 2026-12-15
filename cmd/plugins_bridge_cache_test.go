package main

import (
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase"
)

func TestPluginBridgeSettingsCache(t *testing.T) {
	pbApp := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir()})
	if err := pbApp.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pbApp.ResetBootstrapState() })
	if err := pbApp.RunAppMigrations(); err != nil {
		t.Fatal(err)
	}
	b := &pluginBridge{pb: pbApp}
	b.bindCacheInvalidation()

	if err := b.SavePluginSettings("demo", map[string]any{"token": "abc", "nested": map[string]any{"a": 1.0}}); err != nil {
		t.Fatal(err)
	}
	gen := b.SettingsGeneration()
	got, err := b.LoadPluginSettings("demo")
	if err != nil || got["token"] != "abc" {
		t.Fatalf("load: %v %v", got, err)
	}
	// Callers can't mutate the cached copy.
	got["token"] = "changed"
	got["nested"].(map[string]any)["a"] = 2.0
	again, _ := b.LoadPluginSettings("demo")
	if again["token"] != "abc" || again["nested"].(map[string]any)["a"] != 1.0 {
		t.Fatalf("cache was mutated: %v", again)
	}

	// A write that bypasses the bridge still invalidates through the hooks.
	rec, err := pbApp.FindFirstRecordByFilter("listpocket_settings", "type={:t}", dbx.Params{"t": pluginSettingsPrefix + "demo"})
	if err != nil {
		t.Fatal(err)
	}
	rec.Set("value", `{"token":"xyz"}`)
	if err := pbApp.Save(rec); err != nil {
		t.Fatal(err)
	}
	if b.SettingsGeneration() == gen {
		t.Fatal("generation did not change after a direct record update")
	}
	fresh, _ := b.LoadPluginSettings("demo")
	if fresh["token"] != "xyz" {
		t.Fatalf("stale settings after update: %v", fresh)
	}

	if err := b.DeletePluginSettings("demo"); err != nil {
		t.Fatal(err)
	}
	if gone, _ := b.LoadPluginSettings("demo"); len(gone) != 0 {
		t.Fatalf("settings survived delete: %v", gone)
	}
}
