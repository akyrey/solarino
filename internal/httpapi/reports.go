package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"time"

	"fronius-dashboard/internal/report"
	"fronius-dashboard/internal/store"
)

const (
	microPerEuro    = 1e6
	maxPricePerKWh  = 10
	maxRequestBytes = 1024
)

type dayEnergy struct {
	Day      string  `json:"day"`
	EnergyWh float64 `json:"energyWh"`
}

type reportRow struct {
	Start          string   `json:"start"`
	EnergyWh       float64  `json:"energyWh"`
	PeakPowerW     *float64 `json:"peakPowerW"`
	Euros          float64  `json:"euros"`
	UnpricedDays   int      `json:"unpricedDays"`
	IncompleteDays int      `json:"incompleteDays"`
}

type reportData struct {
	Days           int         `json:"days"`
	EnergyWh       float64     `json:"energyWh"`
	PeakPowerW     *float64    `json:"peakPowerW"`
	Euros          float64     `json:"euros"`
	UnpricedDays   int         `json:"unpricedDays"`
	IncompleteDays int         `json:"incompleteDays"`
	Best           *dayEnergy  `json:"best"`
	Worst          *dayEnergy  `json:"worst"`
	PreviousYearWh *float64    `json:"previousYearWh"`
	IsMonthly      bool        `json:"isMonthly"`
	Rows           []reportRow `json:"rows"`
}

func (s *Server) report(r *http.Request) (any, error) {
	built, err := s.buildReport(r)
	if err != nil {
		return nil, err
	}
	data := reportData{
		Days: len(built.Days), EnergyWh: built.EnergyWh, PeakPowerW: built.PeakPowerW,
		Euros: built.Earnings.Euros, UnpricedDays: built.Earnings.UnpricedDays, IncompleteDays: built.IncompleteDays,
		Best: energyOf(built.Best), Worst: energyOf(built.Worst), PreviousYearWh: built.PreviousYearWh,
		IsMonthly: built.IsMonthly, Rows: make([]reportRow, 0, len(built.Rows)),
	}
	for _, row := range built.Rows {
		data.Rows = append(data.Rows, reportRow{
			Start: row.Start.Format(time.DateOnly), EnergyWh: row.EnergyWh, PeakPowerW: row.PeakPowerW,
			Euros: row.Earnings.Euros, UnpricedDays: row.Earnings.UnpricedDays, IncompleteDays: row.IncompleteDays,
		})
	}
	return data, nil
}

func energyOf(day *store.DayTotal) *dayEnergy {
	if day == nil {
		return nil
	}
	return &dayEnergy{day.Day.Format(time.DateOnly), day.EnergyWh}
}

func (s *Server) buildReport(r *http.Request) (report.Report, error) {
	first, last, err := s.period(r, maxSummaryDays)
	if err != nil {
		return report.Report{}, err
	}
	first, last = s.collected(first, last)
	days, err := s.Store.DayTotals(r.Context(), first, last)
	if err != nil {
		return report.Report{}, err
	}
	tariffs, err := s.Store.Tariffs(r.Context(), s.StartDate.Location())
	if err != nil {
		return report.Report{}, err
	}

	var previousYearWh *float64
	if firstBefore := first.AddDate(-1, 0, 0); len(days) > 0 && !firstBefore.Before(s.StartDate) {
		previous, err := s.Store.DayTotals(r.Context(), firstBefore, last.AddDate(-1, 0, 0))
		if err != nil {
			return report.Report{}, err
		}
		previousYearWh = new(0.0)
		for _, day := range previous {
			*previousYearWh += day.EnergyWh
		}
	}
	return report.Build(days, tariffs, previousYearWh, s.today()), nil
}

func (s *Server) reportCSV(w http.ResponseWriter, r *http.Request) {
	s.download(w, r, "csv", "text/csv; charset=utf-8", report.WriteCSV)
}

func (s *Server) reportPDF(w http.ResponseWriter, r *http.Request) {
	s.download(w, r, "pdf", "application/pdf", func(out io.Writer, built report.Report) error {
		return report.WritePDF(out, built, time.Now().In(s.StartDate.Location()))
	})
}

func (s *Server) download(w http.ResponseWriter, r *http.Request, extension, contentType string, write func(io.Writer, report.Report) error) {
	built, err := s.buildReport(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	var file bytes.Buffer
	if err := write(&file, built); err != nil {
		s.fail(w, err)
		return
	}
	name := "solar-report"
	if len(built.Days) > 0 {
		name += "-" + built.First.Format(time.DateOnly) + "-to-" + built.Last.Format(time.DateOnly)
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.%s"`, name, extension))
	if _, err := file.WriteTo(w); err != nil {
		s.Log.Debug("report not sent", "error", err)
	}
}

type tariffData struct {
	ValidFrom   string  `json:"validFrom"`
	PricePerKWh float64 `json:"pricePerKwh"`
}

func (s *Server) tariffs(r *http.Request) (any, error) {
	tariffs, err := s.Store.Tariffs(r.Context(), s.StartDate.Location())
	if err != nil {
		return nil, err
	}
	data := make([]tariffData, 0, len(tariffs))
	for _, t := range tariffs {
		data = append(data, tariffData{t.ValidFrom.Format(time.DateOnly), float64(t.MicroEuros) / microPerEuro})
	}
	return data, nil
}

func (s *Server) saveTariff(r *http.Request) (any, error) {
	day, err := s.tariffDay(r)
	if err != nil {
		return nil, err
	}
	var body struct{ PricePerKWh float64 }
	if err := json.NewDecoder(io.LimitReader(r.Body, maxRequestBytes)).Decode(&body); err != nil {
		return nil, invalid("Enter a price in euros per kWh.")
	}
	microEuros := math.Round(body.PricePerKWh * microPerEuro)
	if microEuros < 1 || body.PricePerKWh > maxPricePerKWh {
		return nil, invalid(fmt.Sprintf("Enter a price above 0 and up to %d euros per kWh.", maxPricePerKWh))
	}
	if err := s.Store.SaveTariff(r.Context(), store.Tariff{ValidFrom: day, MicroEuros: int64(microEuros)}); err != nil {
		return nil, err
	}
	return s.tariffs(r)
}

func (s *Server) deleteTariff(r *http.Request) (any, error) {
	day, err := s.tariffDay(r)
	if err != nil {
		return nil, err
	}
	deleted, err := s.Store.DeleteTariff(r.Context(), day)
	if err != nil {
		return nil, err
	}
	if !deleted {
		return nil, &requestError{http.StatusNotFound, "There is no price with this start date."}
	}
	return s.tariffs(r)
}

func (s *Server) tariffDay(r *http.Request) (time.Time, error) {
	day, err := time.ParseInLocation(time.DateOnly, r.PathValue("day"), s.StartDate.Location())
	if err != nil {
		return time.Time{}, invalid("Choose the day from which the price applies.")
	}
	return day, nil
}
