package alert

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	_ "time/tzdata"

	"github.com/akyrey/solarino/internal/collector"
	"github.com/akyrey/solarino/internal/fronius"
	"github.com/akyrey/solarino/internal/store"
)

var place = Location{42.5, 12.5}

type recorder struct {
	titles []string
	err    error
}

func (r *recorder) Notify(_ context.Context, title, _ string) error {
	if r.err != nil {
		return r.err
	}
	r.titles = append(r.titles, title)
	return nil
}

type scene struct {
	*Watcher
	sent     *recorder
	now      time.Time
	snapshot collector.Snapshot
}

func newScene(t *testing.T, start time.Time) *scene {
	t.Helper()
	database, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	s := &scene{sent: &recorder{}, now: start}
	s.Watcher = &Watcher{
		Store: database, Latest: func() collector.Snapshot { return s.snapshot }, Notifier: s.sent, Place: place,
		StartDate: time.Date(start.Year()-1, 1, 1, 0, 0, 0, 0, rome(t)), Log: slog.New(slog.DiscardHandler),
	}
	return s
}

func rome(t *testing.T) *time.Location {
	t.Helper()
	zone, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		t.Fatal(err)
	}
	return zone
}

// pass lets time go by in steps of a minute, with a check at each.
func (s *scene) pass(t *testing.T, duration time.Duration, snapshot collector.Snapshot) {
	t.Helper()
	s.snapshot = snapshot
	for range int(duration / time.Minute) {
		s.now = s.now.Add(time.Minute)
		if err := s.check(t.Context(), s.now); err != nil {
			t.Fatal(err)
		}
		_ = s.deliver(t.Context())
	}
}

func (s *scene) expect(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(s.sent.titles, want) {
		t.Errorf("sent %q, want %q", s.sent.titles, want)
	}
}

func online(live fronius.Live) collector.Snapshot {
	return collector.Snapshot{CheckedAt: time.Now(), State: store.StateOnline, Live: &live}
}

var (
	producing   = online(fronius.Live{StatusCode: new(7), ErrorCode: new(0), PowerW: new(900.0)})
	dusk        = online(fronius.Live{StatusCode: new(3), ErrorCode: new(306)})
	starting    = online(fronius.Live{StatusCode: new(2), ErrorCode: new(0)})
	fault       = online(fronius.Live{StatusCode: new(10), ErrorCode: new(482)})
	unreachable = collector.Snapshot{CheckedAt: time.Now(), State: store.StateUnreachable}
	noon        = time.Date(2027, 1, 10, 11, 0, 0, 0, time.UTC)
	evening     = time.Date(2027, 1, 10, 16, 0, 0, 0, time.UTC)
)

func TestSunElevation(t *testing.T) {
	t.Parallel()
	romeCity := Location{41.9, 12.5}
	for name, c := range map[string]struct {
		at   time.Time
		want float64
	}{
		"summer noon": {time.Date(2027, 6, 21, 11, 12, 0, 0, time.UTC), 71.5},
		"winter noon": {time.Date(2027, 12, 21, 11, 8, 0, 0, time.UTC), 24.7},
		"spring dawn": {time.Date(2027, 3, 20, 5, 17, 0, 0, time.UTC), 0},
	} {
		if got := sunElevation(c.at, romeCity); math.Abs(got-c.want) > 1 {
			t.Errorf("%s: %.1f°, want %.1f°", name, got, c.want)
		}
	}
	if got := sunElevation(time.Date(2027, 6, 21, 23, 0, 0, 0, time.UTC), romeCity); got > -20 {
		t.Errorf("midnight: %.1f°, want well below the horizon", got)
	}
}

func TestNormalNightsSendNothing(t *testing.T) {
	t.Parallel()
	for _, date := range []time.Time{evening, time.Date(2027, 6, 21, 19, 0, 0, 0, time.UTC), time.Date(2027, 12, 21, 16, 0, 0, 0, time.UTC)} {
		t.Run(date.Format(time.DateOnly), func(t *testing.T) {
			t.Parallel()
			s := newScene(t, date)
			// The inverter flips between two states at dusk, may vanish at night, and starts again after sunrise.
			for range 60 {
				s.pass(t, time.Minute, dusk)
				s.pass(t, time.Minute, starting)
			}
			for sunElevation(s.now, place) < 4 {
				s.pass(t, 10*time.Minute, unreachable)
			}
			s.pass(t, 30*time.Minute, dusk)
			s.pass(t, time.Hour, producing)

			s.expect(t)
		})
	}
}

func TestFaultIsReportedOnceWhenItStartsAndEnds(t *testing.T) {
	t.Parallel()
	s := newScene(t, noon)
	s.pass(t, 4*time.Minute, fault)
	s.pass(t, time.Minute, producing)
	s.expect(t)

	s.pass(t, 30*time.Minute, fault)
	s.expect(t, "Inverter fault")

	s.pass(t, 10*time.Minute, producing)
	s.expect(t, "Inverter fault", "Solved: Inverter fault")
}

func TestLostContactInDaylight(t *testing.T) {
	t.Parallel()
	s := newScene(t, noon)
	s.pass(t, 29*time.Minute, unreachable)
	s.expect(t)
	s.pass(t, 2*time.Minute, unreachable)
	s.expect(t, "Inverter not reachable")

	s.pass(t, 14*time.Hour, unreachable) // The night does not solve the problem.
	s.expect(t, "Inverter not reachable")

	s.pass(t, 5*time.Minute, dusk)
	s.expect(t, "Inverter not reachable", "Solved: Inverter not reachable")
}

func TestNoProductionInDaylight(t *testing.T) {
	t.Parallel()
	s := newScene(t, noon)
	s.pass(t, 55*time.Minute, dusk)
	s.pass(t, time.Minute, producing)
	s.pass(t, 55*time.Minute, dusk)
	s.expect(t)

	s.pass(t, 10*time.Minute, dusk)
	s.expect(t, "No production in daylight")
}

func TestSingleFailedRequestsDoNotDelayAnAlert(t *testing.T) {
	t.Parallel()
	s := newScene(t, noon)
	for range 3 {
		s.pass(t, 25*time.Minute, dusk)
		s.pass(t, time.Minute, unreachable)
	}

	s.expect(t, "No production in daylight")
}

func TestRestartDoesNotRepeatAnAlert(t *testing.T) {
	t.Parallel()
	s := newScene(t, noon)
	s.pass(t, 10*time.Minute, fault)
	s.since = nil // A new process remembers nothing but the database.

	s.pass(t, 10*time.Minute, fault)

	s.expect(t, "Inverter fault")
}

func TestUndeliveredNotificationsAreRetried(t *testing.T) {
	t.Parallel()
	s := newScene(t, noon)
	s.sent.err = errors.New("home assistant is restarting")
	s.pass(t, 10*time.Minute, fault)
	s.pass(t, 10*time.Minute, producing)
	s.expect(t)

	s.sent.err = nil
	s.pass(t, 5*time.Minute, producing)

	s.expect(t, "Inverter fault", "Solved: Inverter fault")
}

func TestWithoutNotifierAlertsAreOnlyListed(t *testing.T) {
	t.Parallel()
	s := newScene(t, noon)
	s.Notifier = nil
	s.pass(t, 10*time.Minute, fault)
	s.Notifier = s.sent
	s.pass(t, time.Minute, fault)
	s.expect(t)

	alerts, err := s.Store.OpenAlerts(t.Context())

	if err != nil || len(alerts) != 1 || !strings.Contains(alerts[0].Message, "482") {
		t.Errorf("got %+v, error %v", alerts, err)
	}
}

func TestHeat(t *testing.T) {
	t.Parallel()
	reading := func(temperatures ...float64) []fronius.Reading {
		var readings []fronius.Reading
		for _, temperature := range temperatures {
			readings = append(readings, fronius.Reading{Time: noon, TemperatureC: &temperature})
		}
		return readings
	}
	for name, c := range map[string]struct {
		readings []fronius.Reading
		isOpen   bool
		solvedAt time.Time
		want     verdict
	}{
		"none":             {want: unknown},
		"asleep":           {readings: reading(0, 0), want: unknown},
		"normal":           {readings: reading(41, 39), want: good},
		"hot":              {readings: reading(60, 81, 0), want: bad},
		"hot for a moment": {readings: reading(85, 60), want: bad},
		"already reported": {readings: reading(85, 60), solvedAt: noon.Add(time.Minute), want: good},
		"cooled down":      {readings: reading(85, 60), isOpen: true, want: good},
		"still hot":        {readings: reading(85), isOpen: true, want: bad},
		"still warm":       {readings: reading(85, 78), isOpen: true, want: unknown},
		"not present":      {readings: []fronius.Reading{{}}, want: unknown},
	} {
		if got := checkHeat(c.readings, c.isOpen, c.solvedAt).verdict; got != c.want {
			t.Errorf("%s: got %d, want %d", name, got, c.want)
		}
	}
}

// saveDays stores days that end yesterday, with the given shares of energy on input 1.
func (s *scene) saveDays(t *testing.T, shares ...float64) {
	t.Helper()
	first := s.midnight(s.now).AddDate(0, 0, -len(shares))
	for i, share := range shares {
		day := first.AddDate(0, 0, i)
		reading := fronius.Reading{Time: day.Add(12 * time.Hour), IntervalSeconds: new(3600.0),
			DC1VoltageV: new(100.0), DC1CurrentA: new(share * 50), DC2VoltageV: new(100.0), DC2CurrentA: new((1 - share) * 50)}
		if err := s.Store.SaveArchive(t.Context(), day, fronius.ArchiveDay{Readings: []fronius.Reading{reading}}, store.DayState{}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBalance(t *testing.T) {
	t.Parallel()
	usual := slices.Repeat([]float64{0.59, 0.61}, 7)
	for name, c := range map[string]struct {
		shares []float64
		want   []string
	}{
		"steady":           {append(slices.Clone(usual), 0.6, 0.62, 0.57), nil},
		"one odd day":      {append(slices.Clone(usual), 0.6, 0.3, 0.6), nil},
		"input 2 fails":    {append(slices.Clone(usual), 1, 1, 1), []string{"Panel inputs out of balance"}},
		"input 1 weakens":  {append(slices.Clone(usual), 0.45, 0.48, 0.5), []string{"Panel inputs out of balance"}},
		"too little known": {[]float64{0.6, 0.6, 0.6, 1, 1, 1}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newScene(t, noon)
			s.saveDays(t, c.shares...)
			s.pass(t, 2*time.Minute, producing)
			s.expect(t, c.want...)
		})
	}
}

func TestLastingImbalanceDoesNotBecomeUsual(t *testing.T) {
	t.Parallel()
	s := newScene(t, noon)
	s.saveDays(t, append(slices.Repeat([]float64{0.6}, 14), 0.4, 0.4, 0.4)...)
	s.pass(t, time.Minute, producing)
	s.now = s.now.AddDate(0, 0, 30)
	s.saveDays(t, slices.Repeat([]float64{0.4}, 30)...)
	s.pass(t, time.Minute, producing)
	s.expect(t, "Panel inputs out of balance")

	s.now = s.now.AddDate(0, 0, 3)
	s.saveDays(t, 0.6, 0.6, 0.6)
	s.pass(t, time.Minute, producing)

	s.expect(t, "Panel inputs out of balance", "Solved: Panel inputs out of balance")

	for range 20 { // The repaired state is normal, not a new problem.
		s.now = s.now.AddDate(0, 0, 1)
		s.saveDays(t, 0.6)
		s.pass(t, time.Minute, producing)
	}
	s.expect(t, "Panel inputs out of balance", "Solved: Panel inputs out of balance")
}

func TestHomeAssistant(t *testing.T) {
	t.Parallel()
	var got struct {
		path, authorization string
		body                map[string]string
	}
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.path, got.authorization = r.URL.Path, r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&got.body); err != nil {
			t.Error(err)
		}
		w.WriteHeader(status)
	}))
	defer server.Close()
	notifier, err := NewHomeAssistant(server.URL, "secret", "mobile_app_phone")
	if err != nil {
		t.Fatal(err)
	}

	err = notifier.Notify(t.Context(), "Title", "Message")

	if err != nil || got.path != "/api/services/notify/mobile_app_phone" || got.authorization != "Bearer secret" ||
		got.body["title"] != "Title" || got.body["message"] != "Message" {
		t.Errorf("sent %+v, error %v", got, err)
	}
	for _, status = range []int{http.StatusUnauthorized, http.StatusFound, http.StatusBadRequest} {
		if err := notifier.Notify(t.Context(), "", ""); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("HTTP %d: got %v, want an error without the token", status, err)
		}
	}
}

func TestHomeAssistantSettingsAreChecked(t *testing.T) {
	t.Parallel()
	for _, c := range [][2]string{{"homeassistant", "phone"}, {"http://ha.test", "notify.phone"}, {"http://ha.test", "../../x"}, {"http://ha.test", ""}} {
		if _, err := NewHomeAssistant(c[0], "secret", c[1]); err == nil {
			t.Errorf("accepted %v", c)
		}
	}
}

// In low sun, the inverter may wake late and stop early. No day of the year may raise an alert because of that.
func TestLowSunIsNeverAProblem(t *testing.T) {
	t.Parallel()
	for _, latitude := range []float64{37, 42.5, 46.5} {
		where := Location{latitude, 12.5}
		var silent, idle time.Duration
		for at := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC); at.Year() == 2027; at = at.Add(time.Minute) {
			elevation := sunElevation(at, where)
			silent, idle = silent+time.Minute, idle+time.Minute
			if checkContact(unreachable, elevation).verdict != bad || elevation > 8 {
				silent = 0
			}
			if checkProduction(dusk, elevation).verdict != bad || elevation > 14 {
				idle = 0
			}
			if silent >= contactRule.badFor || idle >= productionRule.badFor {
				t.Fatalf("latitude %.1f: alert at %v with the sun at %.1f°", latitude, at, elevation)
			}
		}
	}
}

func TestRunChecksEveryMinuteUntilStopped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newScene(t, time.Now())
		s.snapshot = fault
		ctx, stop := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { defer close(done); s.Run(ctx) }()

		time.Sleep(10*time.Minute + time.Second)
		stop()
		<-done

		s.expect(t, "Inverter fault")
	})
}
