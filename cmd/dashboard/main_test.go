package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunCreatesTheDatabaseAndStopsCleanly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "test.db")
	settings := map[string]string{
		"INVERTER_URL": "http://127.0.0.1:1", "START_DATE": "2026-12-01",
		"DATABASE_PATH": path, "BACKUP_DIR": filepath.Join(t.TempDir(), "backups"),
		"LISTEN_ADDRESS": "127.0.0.1:0",
	}
	ctx, cancel := context.WithCancel(t.Context())
	logs := &cancelOnWrite{cancel: cancel}

	err := run(ctx, func(name string) string { return settings[name] }, logs)

	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Error(err)
	}
	if !strings.Contains(logs.text.String(), "stopped") {
		t.Errorf("logs = %s", logs.text.String())
	}
}

func TestRunReportsMissingSettings(t *testing.T) {
	err := run(t.Context(), func(string) string { return "" }, &strings.Builder{})

	if err == nil || !strings.Contains(err.Error(), "INVERTER_URL") {
		t.Errorf("got %v, want an error about INVERTER_URL", err)
	}
}

// cancelOnWrite stops the program as soon as it logs that it has started.
type cancelOnWrite struct {
	text   strings.Builder
	cancel context.CancelFunc
}

func (c *cancelOnWrite) Write(p []byte) (int, error) {
	defer c.cancel()
	return c.text.Write(p)
}
