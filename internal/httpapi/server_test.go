package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
	_ "time/tzdata"

	"github.com/akyrey/solarino/internal/collector"
	"github.com/akyrey/solarino/internal/fronius"
	"github.com/akyrey/solarino/internal/store"
)

func ptr[T any](value T) *T { return &value }

func newServer(t *testing.T) *Server {
	t.Helper()
	s, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	rome, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		t.Fatal(err)
	}
	return &Server{
		Store:     s,
		Latest:    func() collector.Snapshot { return collector.Snapshot{} },
		StartDate: time.Date(2025, 6, 1, 0, 0, 0, 0, rome),
		App: fstest.MapFS{
			"index.html":       {Data: []byte("<title>Solar</title>")},
			"assets/app-1a.js": {Data: []byte("run()")},
		},
		Log: slog.New(slog.DiscardHandler),
	}
}

func get(t *testing.T, s *Server, path string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
	return recorder
}

func read[T any](t *testing.T, recorder *httptest.ResponseRecorder) T {
	t.Helper()
	var body struct {
		Data  T
		Error *string
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != http.StatusOK || body.Error != nil {
		t.Fatalf("got HTTP %d: %s", recorder.Code, recorder.Body)
	}
	return body.Data
}

func save(t *testing.T, s *Server, day time.Time, archive fronius.ArchiveDay, state store.DayState) {
	t.Helper()
	if err := s.Store.SaveArchive(t.Context(), day, archive, state); err != nil {
		t.Fatal(err)
	}
}

func TestLiveCondition(t *testing.T) {
	now := time.Now()
	producing := &fronius.Live{Time: now, PowerW: ptr(1500.0)}
	for name, c := range map[string]struct {
		snapshot collector.Snapshot
		want     string
	}{
		"starting":    {collector.Snapshot{}, "unknown"},
		"producing":   {collector.Snapshot{CheckedAt: now, State: store.StateOnline, Live: producing}, "producing"},
		"asleep":      {collector.Snapshot{CheckedAt: now, State: store.StateOnline, Live: &fronius.Live{ErrorCode: ptr(306)}}, "idle"},
		"contact":     {collector.Snapshot{CheckedAt: now, State: store.StateUnreachable, Live: producing}, "unreachable"},
		"never there": {collector.Snapshot{CheckedAt: now, State: store.StateDeviceError}, "unreachable"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newServer(t)
			s.Latest = func() collector.Snapshot { return c.snapshot }

			if got := read[liveData](t, get(t, s, "/api/live")); got.Condition != c.want {
				t.Errorf("condition = %s, want %s", got.Condition, c.want)
			}
		})
	}
}

func TestReadingsOfOneDay(t *testing.T) {
	s := newServer(t)
	day := s.StartDate
	save(t, s, day, fronius.ArchiveDay{Readings: []fronius.Reading{
		{Time: day, PowerW: ptr(10.0)}, {Time: store.NextMidnight(day), PowerW: ptr(20.0)},
	}}, store.DayState{})

	got := read[[]readingData](t, get(t, s, "/api/readings?from=2025-06-01&to=2025-06-01"))

	if len(got) != 1 || *got[0].PowerW != 10 || got[0].TemperatureC != nil {
		t.Errorf("got %+v", got)
	}
}

func TestSummaryStaysWithinCollectedDays(t *testing.T) {
	s := newServer(t)
	s.StartDate = s.today().AddDate(0, 0, -1)
	full := fronius.Reading{Time: s.StartDate, IntervalSeconds: ptr(86400.0), EnergyWh: ptr(5000.0)}
	save(t, s, s.StartDate, fronius.ArchiveDay{Readings: []fronius.Reading{full}}, store.DayState{})
	from, to := s.StartDate.AddDate(0, 0, -10).Format(time.DateOnly), s.today().AddDate(0, 0, 10).Format(time.DateOnly)

	got := read[[]dayData](t, get(t, s, "/api/summary?from="+from+"&to="+to))

	if len(got) != 2 || got[0].EnergyWh != 5000 || !got[0].Recorded || !got[1].Recorded {
		t.Errorf("got %+v, want yesterday and today", got)
	}
}

func TestSummaryMarksDaysWithGaps(t *testing.T) {
	s := newServer(t)
	half := fronius.Reading{Time: s.StartDate, IntervalSeconds: ptr(43200.0)}
	save(t, s, s.StartDate, fronius.ArchiveDay{Readings: []fronius.Reading{half}}, store.DayState{})

	got := read[[]dayData](t, get(t, s, "/api/summary?from=2025-06-01&to=2025-06-01"))

	if len(got) != 1 || got[0].Recorded {
		t.Errorf("got %+v, want one incomplete day", got)
	}
}

func TestEventsAreNeverNull(t *testing.T) {
	recorder := get(t, newServer(t), "/api/events?from=2025-06-01&to=2025-06-30")

	if got := recorder.Body.String(); !strings.Contains(got, `"alerts":[],"inverter":[],"contact":[]`) {
		t.Errorf("got %s", got)
	}
}

func TestEventsListAlerts(t *testing.T) {
	s := newServer(t)
	if err := s.Store.OpenAlert(t.Context(), "heat", "Too hot.", s.StartDate.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	got := read[struct{ Alerts []alertData }](t, get(t, s, "/api/events?from=2025-06-01&to=2025-06-30"))

	if len(got.Alerts) != 1 || got.Alerts[0].Title != "Inverter very hot" || got.Alerts[0].Message != "Too hot." || got.Alerts[0].ClosedAt != nil {
		t.Errorf("got %+v", got.Alerts)
	}
}

func TestStatusCountsMissingDays(t *testing.T) {
	s := newServer(t)
	s.StartDate = s.today().AddDate(0, 0, -3)
	save(t, s, s.StartDate, fronius.ArchiveDay{Readings: []fronius.Reading{{Time: s.StartDate}}},
		store.DayState{AttemptedAt: time.Now(), Complete: true})

	got := read[struct {
		MissingDays   int
		NewestReading *time.Time
	}](t, get(t, s, "/api/status"))

	if got.MissingDays != 2 || got.NewestReading == nil || !got.NewestReading.Equal(s.StartDate) {
		t.Errorf("got %+v, want 2 missing days", got)
	}
}

func TestBadPeriodsAreExplained(t *testing.T) {
	s := newServer(t)
	for _, query := range []string{"", "from=2025-06-01", "from=x&to=y", "from=2025-06-02&to=2025-06-01", "from=2025-06-01&to=2025-06-08"} {
		recorder := get(t, s, "/api/readings?"+query)
		if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), `"error":"`) {
			t.Errorf("%q: HTTP %d %s", query, recorder.Code, recorder.Body)
		}
	}
}

func TestInternalErrorsAreHidden(t *testing.T) {
	s := newServer(t)
	_ = s.Store.Close()

	for _, path := range []string{"/healthz", "/api/status", "/api/events?from=2025-06-01&to=2025-06-01"} {
		recorder := get(t, s, path)
		if recorder.Code != http.StatusInternalServerError || strings.Contains(recorder.Body.String(), "sql") {
			t.Errorf("%s: HTTP %d %s", path, recorder.Code, recorder.Body)
		}
	}
}

func TestServesTheAppAndHeaders(t *testing.T) {
	s := newServer(t)
	for path, want := range map[string]struct {
		status int
		cache  string
	}{
		"/":                 {200, "no-cache"},
		"/assets/app-1a.js": {200, "public, max-age=31536000, immutable"},
		"/api/nothing":      {404, "no-store"},
		"/healthz":          {200, "no-store"},
	} {
		recorder := get(t, s, path)
		if recorder.Code != want.status || recorder.Header().Get("Cache-Control") != want.cache {
			t.Errorf("%s: HTTP %d, cache %q", path, recorder.Code, recorder.Header().Get("Cache-Control"))
		}
		if !strings.Contains(recorder.Header().Get("Content-Security-Policy"), "default-src 'self'") {
			t.Errorf("%s has no content policy", path)
		}
	}
}
