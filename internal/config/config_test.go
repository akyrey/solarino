package config

import (
	"strings"
	"testing"
	"time"
)

func lookup(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func TestLoadUsesDefaultsForOptionalSettings(t *testing.T) {
	got, err := Load(lookup(map[string]string{"INVERTER_URL": "http://inverter.test", "START_DATE": "2026-12-01"}))

	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 11, 30, 23, 0, 0, 0, time.UTC); !got.StartDate.Equal(want) {
		t.Errorf("start = %v, want midnight in Rome, %v", got.StartDate, want)
	}
	if got.DatabasePath != "data/fronius.db" || got.BackupDir != "data/backups" {
		t.Errorf("paths = %q, %q", got.DatabasePath, got.BackupDir)
	}
	if got.ListenAddress != "127.0.0.1:8080" {
		t.Errorf("address = %q, want one that other computers cannot reach", got.ListenAddress)
	}
}

func TestLoadReportsEveryProblemAtOnce(t *testing.T) {
	_, err := Load(lookup(map[string]string{"START_DATE": "01/12/2026"}))

	if err == nil {
		t.Fatal("got no error")
	}
	for _, want := range []string{"INVERTER_URL", "START_DATE"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q does not mention %s", err, want)
		}
	}
}
