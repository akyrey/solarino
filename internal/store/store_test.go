package store

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/akyrey/solarino/internal/fronius"
)

var (
	noon = time.Date(2026, 12, 25, 11, 0, 0, 0, time.UTC)
	day  = time.Date(2026, 12, 25, 0, 0, 0, 0, time.FixedZone("CET", 3600))
)

func ptr[T any](value T) *T { return &value }

func open(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func newStore(t *testing.T) *Store {
	t.Helper()
	return open(t, filepath.Join(t.TempDir(), "nested", "test.db"))
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, s *Store, table string) int {
	t.Helper()
	var n int
	must(t, s.db.QueryRowContext(t.Context(), "SELECT count(*) FROM "+table).Scan(&n))
	return n
}

func TestDataSurvivesReopening(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	first, err := Open(t.Context(), path)
	must(t, err)
	reading := fronius.Reading{
		Time: noon, IntervalSeconds: ptr(300.0), EnergyWh: ptr(160.5), PowerW: ptr(1900.0),
		DC1VoltageV: ptr(117.0), DC1CurrentA: ptr(17.6), DC2VoltageV: ptr(116.0), DC2CurrentA: ptr(12.0),
		ACVoltageV: ptr(238.0), ACCurrentA: ptr(8.3), TemperatureC: ptr(39.0),
	}
	must(t, first.SaveArchive(t.Context(), day, fronius.ArchiveDay{Readings: []fronius.Reading{reading}}, DayState{AttemptedAt: noon}))
	must(t, first.Close())

	got, err := open(t, path).Readings(t.Context(), day, day.AddDate(0, 0, 1))

	must(t, err)
	if len(got) != 1 || !got[0].Time.Equal(noon) {
		t.Fatalf("got %+v", got)
	}
	for name, pair := range map[string][2]*float64{
		"interval": {got[0].IntervalSeconds, reading.IntervalSeconds}, "energy": {got[0].EnergyWh, reading.EnergyWh},
		"power": {got[0].PowerW, reading.PowerW}, "DC1 V": {got[0].DC1VoltageV, reading.DC1VoltageV},
		"DC1 A": {got[0].DC1CurrentA, reading.DC1CurrentA}, "DC2 V": {got[0].DC2VoltageV, reading.DC2VoltageV},
		"DC2 A": {got[0].DC2CurrentA, reading.DC2CurrentA}, "AC V": {got[0].ACVoltageV, reading.ACVoltageV},
		"AC A": {got[0].ACCurrentA, reading.ACCurrentA}, "temperature": {got[0].TemperatureC, reading.TemperatureC},
	} {
		if pair[0] == nil || *pair[0] != *pair[1] {
			t.Errorf("%s was not stored correctly", name)
		}
	}
}

func TestReadingsExcludesTheEndAndKeepsMissingValues(t *testing.T) {
	s := newStore(t)
	next := day.AddDate(0, 0, 1)
	must(t, s.SaveArchive(t.Context(), day, fronius.ArchiveDay{Readings: []fronius.Reading{{Time: next}, {Time: day}}}, DayState{}))

	got, err := s.Readings(t.Context(), day, next)

	must(t, err)
	if len(got) != 1 || !got[0].Time.Equal(day) || got[0].PowerW != nil {
		t.Errorf("got %+v, want only the first reading, without power", got)
	}
}

func TestSavingADayAgainUpdatesItWithoutDuplicates(t *testing.T) {
	s := newStore(t)
	event := fronius.Event{Time: noon, Kind: fronius.KindError, Code: 482, Details: []byte(`{"a":1}`)}
	for _, power := range []float64{100, 200} {
		must(t, s.SaveArchive(t.Context(), day, fronius.ArchiveDay{
			Readings: []fronius.Reading{{Time: noon, PowerW: &power}},
			Events:   []fronius.Event{event},
		}, DayState{AttemptedAt: noon}))
	}

	got, err := s.Readings(t.Context(), day, day.AddDate(0, 0, 1))

	must(t, err)
	if len(got) != 1 || *got[0].PowerW != 200 {
		t.Errorf("got %+v, want one reading of 200 W", got)
	}
	if n := count(t, s, "inverter_events"); n != 1 {
		t.Errorf("stored %d events, want 1", n)
	}
}

func TestFailedSaveChangesNothing(t *testing.T) {
	s := newStore(t)

	err := s.SaveArchive(t.Context(), day, fronius.ArchiveDay{
		Readings: []fronius.Reading{{Time: noon}},
		Events:   []fronius.Event{{Time: noon, Kind: "unknown"}},
	}, DayState{Complete: true})

	if err == nil {
		t.Fatal("got no error")
	}
	if count(t, s, "readings") != 0 || count(t, s, "collection_days") != 0 {
		t.Error("a failed save left data behind")
	}
}

func TestFailedAttemptKeepsADayComplete(t *testing.T) {
	s := newStore(t)
	must(t, s.SaveArchive(t.Context(), day, fronius.ArchiveDay{}, DayState{AttemptedAt: noon, Complete: true}))
	later := noon.Add(time.Hour)

	must(t, s.MarkAttempt(t.Context(), day, later))
	must(t, s.MarkAttempt(t.Context(), day.AddDate(0, 0, 1), later))

	days, err := s.Days(t.Context())
	must(t, err)
	if got := days["2026-12-25"]; !got.Complete || !got.AttemptedAt.Equal(later) {
		t.Errorf("25 December = %+v", got)
	}
	if got, ok := days["2026-12-26"]; !ok || got.Complete {
		t.Errorf("26 December = %+v", got)
	}
}

func TestPeaksKeepTheLatestValues(t *testing.T) {
	s := newStore(t)
	must(t, s.SavePeaks(t.Context(), day, fronius.Peaks{DayMaxPowerW: ptr(2364.0)}))
	must(t, s.SavePeaks(t.Context(), day, fronius.Peaks{DayMaxPowerW: ptr(50.0)}))

	var power float64
	must(t, s.db.QueryRowContext(t.Context(), "SELECT max_power_w FROM daily_peaks WHERE day='2026-12-25'").Scan(&power))

	if power != 50 {
		t.Errorf("peak = %v, want the latest value: yesterday's peak may still be reported at dawn", power)
	}
}

func TestStatusIsRecordedOnlyWhenItChanges(t *testing.T) {
	s := newStore(t)
	statuses := []Status{
		{State: StateOnline, StatusCode: ptr(7), ErrorCode: ptr(0)},
		{State: StateOnline, StatusCode: ptr(7), ErrorCode: ptr(0)},
		{State: StateOnline, StatusCode: ptr(3), ErrorCode: ptr(306)},
		{State: StateUnreachable},
		{State: StateUnreachable},
		{State: StateDeviceError, APICode: ptr(12)},
		{State: StateOnline, StatusCode: ptr(7), ErrorCode: ptr(0)},
	}
	for i, status := range statuses {
		status.Time = noon.Add(time.Duration(i) * time.Minute)
		must(t, s.RecordStatus(t.Context(), status))
	}

	if n := count(t, s, "status_changes"); n != 5 {
		t.Errorf("recorded %d changes, want 5", n)
	}
}

func TestBackupIsACompleteDatabase(t *testing.T) {
	s := newStore(t)
	must(t, s.SaveArchive(t.Context(), day, fronius.ArchiveDay{Readings: []fronius.Reading{{Time: noon}}}, DayState{}))
	dir := filepath.Join(t.TempDir(), "backups")

	created, err := s.Backup(t.Context(), dir, day)

	must(t, err)
	if !created {
		t.Error("no backup was created")
	}
	copied := open(t, filepath.Join(dir, "solarino-2026-12-25.db"))
	if n := count(t, copied, "readings"); n != 1 {
		t.Errorf("backup holds %d readings, want 1", n)
	}
	if created, err = s.Backup(t.Context(), dir, day); err != nil || created {
		t.Errorf("second backup of the day: created %v, error %v", created, err)
	}
}

func TestBackupReplacesAnInterruptedOneAndKeepsThirty(t *testing.T) {
	s := newStore(t)
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "solarino-2026-12-25.db.partial"), []byte("half"), 0o600))
	must(t, os.WriteFile(filepath.Join(dir, "solarino-notes.db"), []byte("mine"), 0o600))
	for i := range 35 {
		name := "solarino-" + day.AddDate(0, 0, -1-i).Format(time.DateOnly) + ".db"
		must(t, os.WriteFile(filepath.Join(dir, name), []byte("old"), 0o600))
	}

	_, err := s.Backup(t.Context(), dir, day)

	must(t, err)
	entries, err := os.ReadDir(dir)
	must(t, err)
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if len(names) != 31 || !slices.Contains(names, "solarino-notes.db") || !slices.Contains(names, "solarino-2026-12-25.db") ||
		!slices.Contains(names, "solarino-2026-11-26.db") || slices.Contains(names, "solarino-2026-11-25.db") {
		t.Errorf("kept %v", names)
	}
}

func TestOpenRefusesANewerDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	s := open(t, path)
	_, err := s.db.ExecContext(t.Context(), "PRAGMA user_version = 999")
	must(t, err)
	must(t, s.Close())

	if _, err := Open(t.Context(), path); err == nil {
		t.Error("opened a database from a newer version")
	}
}
