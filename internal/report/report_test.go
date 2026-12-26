package report

import (
	"bytes"
	"math"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/akyrey/solarino/internal/store"
)

var rome = func() *time.Location {
	zone, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		panic(err)
	}
	return zone
}()

func at(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, rome)
}

func full(day time.Time, energyWh, peak float64) store.DayTotal {
	return store.DayTotal{Day: day, EnergyWh: energyWh, PeakPowerW: &peak, RecordedSeconds: 25 * 3600}
}

func close(got, want float64) bool { return math.Abs(got-want) < 1e-9 }

func TestEarningsUseThePriceOfEachDay(t *testing.T) {
	days := []store.DayTotal{
		full(at(2027, 1, 14), 10_000, 2000), full(at(2027, 1, 15), 10_000, 3000), full(at(2027, 1, 16), 5_000, 1000),
	}
	tariffs := []store.Tariff{{ValidFrom: at(2026, 12, 1), MicroEuros: 250_000}, {ValidFrom: at(2027, 1, 15), MicroEuros: 390_000}}

	got := Build(days, nil, tariffs, at(2027, 2, 1))

	// By hand: 10 × 0.25 + 10 × 0.39 + 5 × 0.39 = 8.35
	if !close(got.Earnings.Euros, 8.35) || got.Earnings.UnpricedDays != 0 {
		t.Errorf("earnings = %+v, want 8.35", got.Earnings)
	}
	if got.EnergyWh != 25_000 || *got.PeakPowerW != 3000 || got.IsMonthly || len(got.Rows) != 3 {
		t.Errorf("got %+v", got)
	}
	if !got.Best.Day.Equal(at(2027, 1, 14)) || !got.Worst.Day.Equal(at(2027, 1, 16)) {
		t.Errorf("best %v, worst %v", got.Best.Day, got.Worst.Day)
	}
}

func TestDaysBeforeTheFirstPriceAreCounted(t *testing.T) {
	days := []store.DayTotal{full(at(2026, 11, 29), 0, 0), full(at(2026, 11, 30), 1000, 1), full(at(2026, 12, 1), 1000, 1)}

	got := Build(days, nil, []store.Tariff{{ValidFrom: at(2026, 12, 1), MicroEuros: 250_000}}, at(2027, 1, 1))

	if !close(got.Earnings.Euros, 0.25) || got.Earnings.UnpricedDays != 1 {
		t.Errorf("earnings = %+v, want 0.25 and one day without a price", got.Earnings)
	}
}

func TestWeakestDayIgnoresUnfinishedAndIncompleteDays(t *testing.T) {
	incomplete := store.DayTotal{Day: at(2027, 1, 1), EnergyWh: 10, RecordedSeconds: 3600}
	days := []store.DayTotal{incomplete, full(at(2027, 1, 2), 5000, 1), full(at(2027, 1, 3), 20, 1)}

	got := Build(days, nil, nil, at(2027, 1, 3))

	if !got.Worst.Day.Equal(at(2027, 1, 2)) || got.IncompleteDays != 1 {
		t.Errorf("worst %v, %d incomplete days", got.Worst.Day, got.IncompleteDays)
	}
}

func longPeriod() Report {
	var days []store.DayTotal
	for day := at(2026, 12, 1); day.Before(at(2027, 4, 1)); day = store.NextMidnight(day) {
		days = append(days, full(day, 1000, float64(day.Day())))
	}
	days[0].RecordedSeconds = 0
	return Build(days, nil, []store.Tariff{{ValidFrom: at(2027, 1, 1), MicroEuros: 500_000}}, at(2027, 5, 1))
}

func TestLongPeriodsAreListedByMonth(t *testing.T) {
	got := longPeriod()

	if !got.IsMonthly || len(got.Rows) != 4 || len(got.Days) != 121 {
		t.Fatalf("%d rows, %d days", len(got.Rows), len(got.Days))
	}
	december, march := got.Rows[0], got.Rows[3]
	if december.EnergyWh != 31_000 || december.IncompleteDays != 1 || december.Earnings.UnpricedDays != 31 {
		t.Errorf("December = %+v", december)
	}
	if march.EnergyWh != 31_000 || *march.PeakPowerW != 31 || !close(march.Earnings.Euros, 15.5) {
		t.Errorf("March = %+v", march)
	}
}

func TestEmptyPeriod(t *testing.T) {
	got := Build(nil, nil, nil, at(2027, 1, 1))

	var pdf, csv bytes.Buffer
	if err := WritePDF(&pdf, got, at(2027, 1, 1)); err != nil {
		t.Error(err)
	}
	if err := WriteCSV(&csv, got); err != nil || strings.Count(csv.String(), "\n") != 1 {
		t.Errorf("CSV = %q, error %v", csv.String(), err)
	}
}

func TestCSV(t *testing.T) {
	days := []store.DayTotal{
		{Day: at(2026, 11, 30), EnergyWh: 1000, RecordedSeconds: 90000},
		{Day: at(2026, 12, 1), EnergyWh: 784, RecordedSeconds: 100, PeakPowerW: new(263.4)},
	}
	var out strings.Builder

	err := WriteCSV(&out, Build(days, nil, []store.Tariff{{ValidFrom: at(2026, 12, 1), MicroEuros: 250_000}}, at(2027, 1, 1)))

	want := "Date,Energy (kWh),Highest 5-minute power (W),Estimated earnings (EUR),Readings\n" +
		"2026-11-30,1.000,,,complete\n2026-12-01,0.784,263,0.1960,incomplete\n"
	if err != nil || out.String() != want {
		t.Errorf("got %q, error %v", out.String(), err)
	}
}

func TestPDF(t *testing.T) {
	var out bytes.Buffer

	err := WritePDF(&out, longPeriod(), at(2027, 5, 1))

	if err != nil || !bytes.HasPrefix(out.Bytes(), []byte("%PDF-")) {
		t.Errorf("error %v, starts with %q", err, out.Bytes()[:min(8, out.Len())])
	}
}

func TestYearChange(t *testing.T) {
	today := at(2028, 1, 3)
	days := []store.DayTotal{full(at(2028, 1, 1), 3000, 1), full(at(2028, 1, 2), 3000, 1), {Day: today, EnergyWh: 100}}
	complete := []store.DayTotal{full(at(2027, 1, 1), 4000, 1), full(at(2027, 1, 2), 1000, 1)}
	broken := []store.DayTotal{complete[0], {Day: at(2027, 1, 2), EnergyWh: 10}}

	if got := Build(days, complete, nil, today).YearChange; got == nil || !close(*got, 0.2) {
		t.Errorf("got %v, want 20%% more without counting today", got)
	}
	for name, lastYear := range map[string][]store.DayTotal{"missing readings": broken, "not collected": nil} {
		if got := Build(days, lastYear, nil, today).YearChange; got != nil {
			t.Errorf("%s: got %v, want no comparison", name, *got)
		}
	}
}
