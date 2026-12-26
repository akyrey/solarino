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
	if got.DatabasePath != "data/solarino.db" || got.BackupDir != "data/backups" {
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

func TestLocationAndNotificationsAreOptionalButComplete(t *testing.T) {
	for name, c := range map[string]struct {
		extra map[string]string
		want  string
	}{
		"none":           {nil, ""},
		"all":            {map[string]string{"LATITUDE": "45.1", "LONGITUDE": "9.2", "HOME_ASSISTANT_URL": "u", "HOME_ASSISTANT_TOKEN": "secret", "HOME_ASSISTANT_NOTIFY_SERVICE": "s"}, ""},
		"half a place":   {map[string]string{"LATITUDE": "45.1"}, "LONGITUDE"},
		"decimal comma":  {map[string]string{"LATITUDE": "45,1", "LONGITUDE": "9,2"}, "LATITUDE"},
		"not a number":   {map[string]string{"LATITUDE": "NaN", "LONGITUDE": "9.2"}, "LATITUDE"},
		"out of range":   {map[string]string{"LATITUDE": "95", "LONGITUDE": "9.2"}, "LATITUDE"},
		"only the token": {map[string]string{"HOME_ASSISTANT_TOKEN": "secret"}, "HOME_ASSISTANT_URL"},
	} {
		values := map[string]string{"INVERTER_URL": "http://inverter.test", "START_DATE": "2026-12-01"}
		for key, value := range c.extra {
			values[key] = value
		}

		got, err := Load(lookup(values))

		if c.want == "" {
			if err != nil || got.Latitude == 0 || got.Longitude == 0 {
				t.Errorf("%s: got %v, %v, error %v", name, got.Latitude, got.Longitude, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: got error %v, want one about %s without the token", name, err, c.want)
		}
	}
}
