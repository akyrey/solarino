package report

import (
	"encoding/csv"
	"io"
	"strconv"
	"time"
)

// WriteCSV writes one line per day, with ISO dates and decimal points.
func WriteCSV(w io.Writer, r Report) error {
	out := csv.NewWriter(w)
	lines := [][]string{{"Date", "Energy (kWh)", "Highest 5-minute power (W)", "Estimated earnings (EUR)", "Readings"}}
	for _, day := range r.Days {
		peak, earnings, readings := "", "", "complete"
		if day.PeakPowerW != nil {
			peak = decimal(*day.PeakPowerW, 0)
		}
		if day.Earnings.UnpricedDays == 0 {
			earnings = decimal(day.Earnings.Euros, 4)
		}
		if day.IncompleteDays > 0 {
			readings = "incomplete"
		}
		lines = append(lines, []string{day.Start.Format(time.DateOnly), decimal(day.EnergyWh/1000, 3), peak, earnings, readings})
	}
	return out.WriteAll(lines)
}

func decimal(value float64, digits int) string { return strconv.FormatFloat(value, 'f', digits, 64) }
