package collector

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
	_ "time/tzdata"

	"github.com/akyrey/solarino/internal/fronius"
	"github.com/akyrey/solarino/internal/store"
)

var errOffline = errors.New("inverter offline")

func ptr[T any](value T) *T { return &value }

func rome(t *testing.T) *time.Location {
	t.Helper()
	zone, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		t.Fatal(err)
	}
	return zone
}

type fakeInverter struct {
	mu        sync.Mutex
	live      func() (fronius.Live, error)
	archive   func(day string) (fronius.ArchiveDay, error)
	requested []string
	startedAt []time.Time
	peakCalls int
}

func (f *fakeInverter) Live(context.Context) (fronius.Live, error) { return f.live() }

func (f *fakeInverter) Peaks(context.Context) (fronius.Peaks, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.peakCalls++
	return fronius.Peaks{DayMaxPowerW: ptr(2000.0)}, nil
}

func (f *fakeInverter) ArchiveDay(ctx context.Context, day time.Time) (fronius.ArchiveDay, error) {
	date := day.Format(time.DateOnly)
	f.mu.Lock()
	f.requested = append(f.requested, date)
	f.startedAt = append(f.startedAt, time.Now())
	f.mu.Unlock()
	// The real client spaces archive requests like this.
	select {
	case <-time.After(fronius.ArchivePause):
	case <-ctx.Done():
		return fronius.ArchiveDay{}, ctx.Err()
	}
	if f.archive != nil {
		return f.archive(date)
	}
	return fronius.ArchiveDay{Readings: []fronius.Reading{{Time: day.Add(time.Hour).UTC(), EnergyWh: ptr(10.0)}}}, nil
}

func (f *fakeInverter) requests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.requested)
}

func producing() (fronius.Live, error) {
	return fronius.Live{Time: time.Now(), StatusCode: ptr(7), ErrorCode: ptr(0), PowerW: ptr(1500.0)}, nil
}

func asleep() (fronius.Live, error) {
	return fronius.Live{Time: time.Now(), StatusCode: ptr(3), ErrorCode: ptr(306)}, nil
}

type fixture struct {
	inverter *fakeInverter
	store    *store.Store
	config   Config
}

// The synctest clock starts at midnight UTC on 2000-01-01, which is 01:00 in Rome.
func setUp(t *testing.T) fixture {
	t.Helper()
	dir := t.TempDir()
	s, err := store.Open(t.Context(), filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return fixture{
		inverter: &fakeInverter{live: asleep},
		store:    s,
		config: Config{
			StartDate: time.Date(1999, 12, 30, 0, 0, 0, 0, rome(t)),
			BackupDir: filepath.Join(dir, "backups"),
		},
	}
}

func (f fixture) runFor(t *testing.T, duration time.Duration) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), duration)
	defer cancel()
	New(f.inverter, f.store, f.config, slog.New(slog.DiscardHandler)).Run(ctx)
}

func (f fixture) days(t *testing.T) map[string]store.DayState {
	t.Helper()
	days, err := f.store.Days(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return days
}

func TestCollectsTodayFirstThenEveryDaySinceTheStart(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := setUp(t)
		started := time.Now()

		f.runFor(t, 15*time.Minute)

		if want := []string{"2000-01-01", "1999-12-30", "1999-12-31"}; !slices.Equal(f.inverter.requests(), want) {
			t.Errorf("requested %v, want %v", f.inverter.requests(), want)
		}
		if waited := f.inverter.startedAt[0].Sub(started); waited < fronius.ArchivePause {
			t.Errorf("first archive request after %v: a restart must respect the pause too", waited)
		}
		days := f.days(t)
		if !days["1999-12-30"].Complete || !days["1999-12-31"].Complete || days["2000-01-01"].Complete {
			t.Errorf("days = %+v", days)
		}
	})
}

func TestRestartContinuesTheBackfillWithoutRepeatingDays(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := setUp(t)
		f.runFor(t, 7*time.Minute) // Stops while the second day is being downloaded or just stored.
		before := f.days(t)

		f.runFor(t, 15*time.Minute)

		requested := f.inverter.requests()
		for date, state := range before {
			if state.Complete && countOf(requested, date) != 1 {
				t.Errorf("%s was complete but requested %d times", date, countOf(requested, date))
			}
		}
		if days := f.days(t); !days["1999-12-30"].Complete || !days["1999-12-31"].Complete {
			t.Errorf("backfill is unfinished: %+v", days)
		}
	})
}

func TestTodayIsRefreshedEveryHalfHour(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := setUp(t)
		f.config.StartDate = time.Date(2000, 1, 1, 0, 0, 0, 0, rome(t))

		f.runFor(t, 2*time.Hour)

		if n := len(f.inverter.requests()); n < 3 || n > 4 {
			t.Errorf("requested today %d times in two hours, want 3 or 4", n)
		}
	})
}

func TestOutageIsFilledAfterwards(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := setUp(t)
		recovery := time.Now().Add(49 * time.Hour)
		f.inverter.archive = func(date string) (fronius.ArchiveDay, error) {
			if time.Now().Before(recovery) {
				return fronius.ArchiveDay{}, errOffline
			}
			start, err := time.ParseInLocation(time.DateOnly, date, rome(t))
			return fronius.ArchiveDay{Readings: []fronius.Reading{{Time: start.UTC()}}}, err
		}

		f.runFor(t, 51*time.Hour)

		days := f.days(t)
		for _, date := range []string{"1999-12-30", "1999-12-31", "2000-01-01", "2000-01-02"} {
			if !days[date].Complete {
				t.Errorf("%s was not filled: %+v", date, days[date])
			}
		}
	})
}

func TestOneBrokenDayDoesNotBlockTheOthers(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := setUp(t)
		f.inverter.archive = func(date string) (fronius.ArchiveDay, error) {
			if date == "1999-12-30" {
				return fronius.ArchiveDay{}, errOffline
			}
			return fronius.ArchiveDay{Readings: []fronius.Reading{{Time: time.Date(1999, 12, 31, 12, 0, 0, 0, time.UTC)}}}, nil
		}

		f.runFor(t, 20*time.Minute)

		if days := f.days(t); !days["1999-12-31"].Complete || days["1999-12-30"].Complete {
			t.Errorf("days = %+v", days)
		}
	})
}

func TestManyBrokenDaysDoNotBlockTheOthers(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := setUp(t)
		f.config.StartDate = time.Date(1999, 12, 1, 0, 0, 0, 0, rome(t))
		f.inverter.archive = func(date string) (fronius.ArchiveDay, error) {
			if date <= "1999-12-20" {
				return fronius.ArchiveDay{}, errOffline
			}
			start, err := time.ParseInLocation(time.DateOnly, date, rome(t))
			return fronius.ArchiveDay{Readings: []fronius.Reading{{Time: start.UTC()}}}, err
		}

		f.runFor(t, 3*time.Hour)

		days := f.days(t)
		for day := 21; day <= 31; day++ {
			date := time.Date(1999, 12, day, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
			if !days[date].Complete {
				t.Errorf("%s was never collected", date)
			}
		}
	})
}

func TestOldEmptyDayIsTriedForAWeek(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := setUp(t)
		day := time.Date(1999, 12, 1, 0, 0, 0, 0, rome(t))
		f.config.StartDate = day
		f.inverter.archive = func(string) (fronius.ArchiveDay, error) { return fronius.ArchiveDay{}, nil }
		almostAWeekAgo := time.Now().Add(-7*24*time.Hour + 3*time.Hour)
		if err := f.store.MarkAttempt(t.Context(), day, almostAWeekAgo); err != nil {
			t.Fatal(err)
		}

		f.runFor(t, 150*time.Minute)
		if state := f.days(t)["1999-12-01"]; state.Complete || !state.AttemptedAt.After(almostAWeekAgo) {
			t.Errorf("before the week is over: %+v, want tried again but unfinished", state)
		}

		f.runFor(t, 150*time.Minute)
		if days := f.days(t); !days["1999-12-01"].Complete || days["1999-12-02"].Complete {
			t.Error("only the day tried for a week should be accepted as empty")
		}
	})
}

func TestReadingsOutsideTheDayAreDropped(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := setUp(t)
		start := f.config.StartDate
		inside, outside := start.Add(time.Hour), start.AddDate(0, 0, 1)
		f.inverter.archive = func(string) (fronius.ArchiveDay, error) {
			return fronius.ArchiveDay{Readings: []fronius.Reading{{Time: inside}, {Time: outside}}}, nil
		}

		f.runFor(t, 7*time.Minute)

		got, err := f.store.Readings(t.Context(), start, start.AddDate(0, 0, 2))
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || !got[0].Time.Equal(inside) {
			t.Errorf("stored %+v, want only the reading inside the day", got)
		}
	})
}

func TestPeaksAreReadOnlyWhileProducing(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := setUp(t)
		f.runFor(t, 20*time.Minute)
		if f.inverter.peakCalls != 0 {
			t.Errorf("read peaks %d times while asleep", f.inverter.peakCalls)
		}

		f.inverter.live = producing
		f.runFor(t, 21*time.Minute)

		if n := f.inverter.peakCalls; n < 4 || n > 5 {
			t.Errorf("read peaks %d times in 21 minutes, want 4 or 5", n)
		}
	})
}

func TestLatestKeepsTheLastReadingWhenContactIsLost(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := setUp(t)
		lost := time.Now().Add(time.Minute)
		f.inverter.live = func() (fronius.Live, error) {
			if time.Now().Before(lost) {
				return producing()
			}
			return fronius.Live{}, errOffline
		}
		c := New(f.inverter, f.store, f.config, slog.New(slog.DiscardHandler))
		if c.Latest().Live != nil {
			t.Error("a snapshot exists before the first request")
		}
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
		defer cancel()

		c.Run(ctx)

		got := c.Latest()
		if got.State != store.StateUnreachable || got.Live == nil || *got.Live.PowerW != 1500 || !got.CheckedAt.After(got.Live.Time) {
			t.Errorf("got %+v", got)
		}
	})
}

func TestStatusOf(t *testing.T) {
	t.Parallel()
	live, _ := asleep()
	cases := map[string]struct {
		err  error
		want store.State
	}{
		"answers":           {nil, store.StateOnline},
		"device is missing": {&fronius.StatusError{Code: 12}, store.StateDeviceError},
		"no connection":     {errOffline, store.StateUnreachable},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := statusOf(live, c.err, time.Now())

			if got.State != c.want {
				t.Errorf("state = %s, want %s", got.State, c.want)
			}
			if c.want == store.StateDeviceError && (got.APICode == nil || *got.APICode != 12) {
				t.Errorf("API code = %v, want 12", got.APICode)
			}
			if c.want == store.StateOnline && *got.ErrorCode != 306 {
				t.Errorf("error code = %d, want 306", *got.ErrorCode)
			}
		})
	}
}

func TestIsComplete(t *testing.T) {
	t.Parallel()
	zone := rome(t)
	for name, c := range map[string]struct {
		day      time.Time
		now      time.Time
		first    time.Time
		readings int
		want     bool
	}{
		"during the day":  {time.Date(2027, 1, 5, 0, 0, 0, 0, zone), time.Date(2027, 1, 5, 23, 59, 0, 0, zone), time.Time{}, 280, false},
		"right after":     {time.Date(2027, 1, 5, 0, 0, 0, 0, zone), time.Date(2027, 1, 6, 0, 5, 0, 0, zone), time.Time{}, 288, false},
		"settled":         {time.Date(2027, 1, 5, 0, 0, 0, 0, zone), time.Date(2027, 1, 6, 0, 15, 0, 0, zone), time.Time{}, 288, true},
		"empty":           {time.Date(2027, 1, 5, 0, 0, 0, 0, zone), time.Date(2027, 1, 7, 0, 0, 0, 0, zone), time.Time{}, 0, false},
		"empty for long":  {time.Date(2027, 1, 5, 0, 0, 0, 0, zone), time.Date(2027, 1, 13, 0, 0, 0, 0, zone), time.Date(2027, 1, 6, 0, 0, 0, 0, zone), 0, true},
		"25-hour day":     {time.Date(2027, 10, 31, 0, 0, 0, 0, zone), time.Date(2027, 10, 31, 23, 30, 0, 0, zone), time.Time{}, 288, false},
		"23-hour day":     {time.Date(2027, 3, 28, 0, 0, 0, 0, zone), time.Date(2027, 3, 29, 0, 20, 0, 0, zone), time.Time{}, 276, true},
		"old, empty, new": {time.Date(2026, 1, 5, 0, 0, 0, 0, zone), time.Date(2027, 1, 13, 0, 0, 0, 0, zone), time.Time{}, 0, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := isComplete(c.day, c.now, c.first, c.readings); got != c.want {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestBacksUpEveryDay(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := setUp(t)

		f.runFor(t, 49*time.Hour)

		entries, err := os.ReadDir(f.config.BackupDir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 3 {
			t.Errorf("found %d backups after three calendar days, want 3", len(entries))
		}
	})
}

func countOf(items []string, item string) int {
	n := 0
	for _, candidate := range items {
		if candidate == item {
			n++
		}
	}
	return n
}
