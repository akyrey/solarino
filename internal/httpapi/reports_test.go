package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/akyrey/solarino/internal/fronius"
	"github.com/akyrey/solarino/internal/store"
)

func send(t *testing.T, s *Server, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	for i := 0; i+1 < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	recorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(recorder, request)
	return recorder
}

func produce(t *testing.T, s *Server, day time.Time, energyWh float64) {
	t.Helper()
	reading := fronius.Reading{Time: day.Add(12 * time.Hour), EnergyWh: &energyWh, IntervalSeconds: ptr(90000.0)}
	save(t, s, day, fronius.ArchiveDay{Readings: []fronius.Reading{reading}}, store.DayState{})
}

func TestReportComparesWithLastYear(t *testing.T) {
	s := newServer(t)
	if response := send(t, s, http.MethodPut, "/api/tariffs/2025-06-01", `{"pricePerKwh":0.5}`); response.Code != 200 {
		t.Fatal(response.Body)
	}
	produce(t, s, s.StartDate, 8000)
	produce(t, s, s.StartDate.AddDate(1, 0, 0), 10_000)

	now := read[reportData](t, get(t, s, "/api/reports?from=2026-06-01&to=2026-06-01"))
	before := read[reportData](t, get(t, s, "/api/reports?from=2025-06-01&to=2025-06-01"))

	if now.EnergyWh != 10_000 || now.Euros != 5 || now.YearChange == nil || *now.YearChange != 0.25 {
		t.Errorf("this year = %+v", now)
	}
	if before.YearChange != nil {
		t.Errorf("the first year is compared with %v, but nothing was collected before", *before.YearChange)
	}
}

func TestReportDownloads(t *testing.T) {
	s := newServer(t)
	produce(t, s, s.StartDate, 8000)
	for extension, want := range map[string]struct{ contentType, start string }{
		"csv": {"text/csv; charset=utf-8", "Date,"},
		"pdf": {"application/pdf", "%PDF-"},
	} {
		response := get(t, s, "/api/reports."+extension+"?from=2025-06-01&to=2025-06-02")
		header := response.Header()
		if response.Code != 200 || header.Get("Content-Type") != want.contentType || !strings.HasPrefix(response.Body.String(), want.start) {
			t.Errorf("%s: HTTP %d, %s", extension, response.Code, header.Get("Content-Type"))
		}
		if got := header.Get("Content-Disposition"); got != `attachment; filename="solar-report-2025-06-01-to-2025-06-02.`+extension+`"` {
			t.Errorf("%s: %s", extension, got)
		}
	}
	if response := get(t, s, "/api/reports.pdf?from=x"); response.Code != http.StatusBadRequest {
		t.Errorf("bad period: HTTP %d", response.Code)
	}
}

func TestTariffsCanBeChanged(t *testing.T) {
	s := newServer(t)

	send(t, s, http.MethodPut, "/api/tariffs/2026-12-01", `{"pricePerKwh":0.25}`)
	saved := read[[]tariffData](t, send(t, s, http.MethodPut, "/api/tariffs/2027-05-01", `{"pricePerKwh":0.387}`))
	deleted := read[[]tariffData](t, send(t, s, http.MethodDelete, "/api/tariffs/2026-12-01", ""))

	if len(saved) != 2 || saved[0].PricePerKWh != 0.25 || saved[1] != (tariffData{"2027-05-01", 0.387}) {
		t.Errorf("after saving: %+v", saved)
	}
	if len(deleted) != 1 || deleted[0].ValidFrom != "2027-05-01" {
		t.Errorf("after deleting: %+v", deleted)
	}
}

func TestBadTariffsAreRefused(t *testing.T) {
	s := newServer(t)
	for _, c := range []struct {
		method, path, body string
		want               int
	}{
		{http.MethodPut, "/api/tariffs/soon", `{"pricePerKwh":0.4}`, 400},
		{http.MethodPut, "/api/tariffs/2027-01-01", `{"pricePerKwh":0}`, 400},
		{http.MethodPut, "/api/tariffs/2027-01-01", `{"pricePerKwh":-1}`, 400},
		{http.MethodPut, "/api/tariffs/2027-01-01", `{"pricePerKwh":42}`, 400},
		{http.MethodPut, "/api/tariffs/2027-01-01", `{"pricePerKwh":"free"}`, 400},
		{http.MethodPut, "/api/tariffs/2027-01-01", ``, 400},
		{http.MethodDelete, "/api/tariffs/2027-01-01", ``, 404},
	} {
		if got := send(t, s, c.method, c.path, c.body); got.Code != c.want {
			t.Errorf("%s %s %s: HTTP %d, want %d", c.method, c.path, c.body, got.Code, c.want)
		}
	}
}

func TestOtherSitesCannotChangeTariffs(t *testing.T) {
	s := newServer(t)

	response := send(t, s, http.MethodDelete, "/api/tariffs/2026-12-01", "", "Sec-Fetch-Site", "cross-site")

	if response.Code != http.StatusForbidden {
		t.Errorf("HTTP %d, want 403", response.Code)
	}
}
