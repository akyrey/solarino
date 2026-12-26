package store

import (
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/akyrey/solarino/internal/fronius"
)

func TestDayTotalsFollowLocalDaysWhenTheClockChanges(t *testing.T) {
	s := newStore(t)
	rome, err := time.LoadLocation("Europe/Rome")
	must(t, err)
	first := time.Date(2027, 10, 31, 0, 0, 0, 0, rome) // 25 hours long.
	next := time.Date(2027, 11, 1, 0, 0, 0, 0, rome)
	reading := func(at time.Time, power float64) fronius.Reading {
		return fronius.Reading{Time: at, IntervalSeconds: ptr(3600.0), EnergyWh: &power, PowerW: &power,
			DC1VoltageV: ptr(100.0), DC1CurrentA: ptr(2.0), TemperatureC: ptr(30.0)}
	}
	must(t, s.SaveArchive(t.Context(), first, fronius.ArchiveDay{Readings: []fronius.Reading{
		reading(first, 100), reading(next.Add(-time.Minute), 300), reading(next, 1000),
	}}, DayState{}))
	must(t, s.SavePeaks(t.Context(), first, fronius.Peaks{DayMaxPowerW: ptr(350.0)}))

	got, err := s.DayTotals(t.Context(), first, next.AddDate(0, 0, 1))

	must(t, err)
	if len(got) != 3 {
		t.Fatalf("got %d days, want 3", len(got))
	}
	if d := got[0]; d.EnergyWh != 400 || *d.PeakPowerW != 300 || *d.MomentaryPeakW != 350 || d.Readings != 2 ||
		d.RecordedSeconds != 7200 || *d.DC1EnergyWh != 400 || d.DC2EnergyWh != nil {
		t.Errorf("first day = %+v", d)
	}
	if got[1].EnergyWh != 1000 || !got[1].Day.Equal(next) {
		t.Errorf("second day = %+v", got[1])
	}
	if d := got[2]; d.Readings != 0 || d.EnergyWh != 0 || d.PeakPowerW != nil {
		t.Errorf("empty day = %+v", d)
	}
}

func TestEventsAreNewestFirst(t *testing.T) {
	s := newStore(t)
	must(t, s.SaveArchive(t.Context(), day, fronius.ArchiveDay{Events: []fronius.Event{
		{Time: noon, Kind: fronius.KindError, Code: 1},
		{Time: noon.Add(time.Hour), Kind: fronius.KindEvent, Code: 2, Description: "limit", Details: []byte(`{"a":"b"}`)},
		{Time: noon.AddDate(0, 0, 5), Kind: fronius.KindError, Code: 3},
	}}, DayState{}))

	got, err := s.Events(t.Context(), day, day.AddDate(0, 0, 1))

	must(t, err)
	if len(got) != 2 || got[0].Code != 2 || string(got[0].Details) != `{"a":"b"}` || got[1].Code != 1 || got[1].Details != nil {
		t.Errorf("got %+v", got)
	}
}

func TestContactChangesIgnoreStatusCodes(t *testing.T) {
	s := newStore(t)
	for i, status := range []Status{
		{State: StateOnline, StatusCode: ptr(2)}, {State: StateOnline, StatusCode: ptr(3)}, {State: StateUnreachable},
		{State: StateOnline, StatusCode: ptr(2)}, {State: StateOnline, StatusCode: ptr(3)},
	} {
		status.Time = noon.Add(time.Duration(i) * time.Minute)
		must(t, s.RecordStatus(t.Context(), status))
	}

	got, err := s.ContactChanges(t.Context(), day, day.AddDate(0, 0, 1))

	must(t, err)
	if len(got) != 2 || got[0].State != StateOnline || got[1].State != StateUnreachable {
		t.Errorf("got %+v", got)
	}
	must(t, s.Ping(t.Context()))
}
