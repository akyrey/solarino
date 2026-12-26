// Package report summarises production and earnings over a period.
package report

import (
	"math"
	"time"

	"github.com/akyrey/solarino/internal/store"
)

// Longer periods are listed by month instead of by day.
const maxDailyRows = 62

// Report describes production from the first to the last day, both included.
type Report struct {
	First, Last time.Time
	EnergyWh    float64
	// PeakPowerW is the highest five-minute average.
	PeakPowerW *float64
	// Best and Worst are the finished, fully recorded days with the most and the least energy.
	Best, Worst *store.DayTotal
	Days        []Row
	// Rows lists the period by day or, if it is long, by month.
	Rows           []Row
	IsMonthly      bool
	IncompleteDays int
	Earnings       Money
	// YearChange compares the finished days with the same days one year earlier, for example 0.1 for 10% more.
	// It is nil if any of those earlier days was not fully recorded.
	YearChange *float64
}

// Row is one day or one month.
type Row struct {
	Start          time.Time
	EnergyWh       float64
	PeakPowerW     *float64
	Earnings       Money
	IncompleteDays int
}

// Money is an estimated amount.
type Money struct {
	Euros float64
	// UnpricedDays counts days that produced energy before the first tariff. They are not in Euros.
	UnpricedDays int
}

func (m Money) plus(other Money) Money {
	return Money{m.Euros + other.Euros, m.UnpricedDays + other.UnpricedDays}
}

// Build creates the report for days, which must be in order. The tariffs must be oldest first.
// lastYear holds the days one year before the finished ones, or nothing if they were not collected.
func Build(days, lastYear []store.DayTotal, tariffs []store.Tariff, today time.Time) Report {
	result := Report{YearChange: yearChange(days, lastYear, today)}
	if len(days) == 0 {
		return result
	}
	result.First, result.Last = days[0].Day, days[len(days)-1].Day
	for i, day := range days {
		row := Row{Start: day.Day, EnergyWh: day.EnergyWh, PeakPowerW: day.PeakPowerW, Earnings: earned(day, tariffs)}
		if !day.IsRecorded(today) {
			row.IncompleteDays = 1
		} else if day.Day.Before(today) {
			if result.Best == nil || day.EnergyWh > result.Best.EnergyWh {
				result.Best = &days[i]
			}
			if result.Worst == nil || day.EnergyWh < result.Worst.EnergyWh {
				result.Worst = &days[i]
			}
		}
		result.Days = append(result.Days, row)
	}

	total := merge(result.Days)
	result.EnergyWh, result.PeakPowerW = total.EnergyWh, total.PeakPowerW
	result.Earnings, result.IncompleteDays = total.Earnings, total.IncompleteDays
	result.Rows, result.IsMonthly = result.Days, len(days) > maxDailyRows
	if result.IsMonthly {
		result.Rows = byMonth(result.Days)
	}
	return result
}

func yearChange(days, lastYear []store.DayTotal, today time.Time) *float64 {
	var now, before float64
	for _, day := range days {
		if day.Day.Before(today) {
			now += day.EnergyWh
		}
	}
	for _, day := range lastYear {
		if !day.IsRecorded(today) {
			return nil
		}
		before += day.EnergyWh
	}
	if before == 0 {
		return nil
	}
	return new(now/before - 1)
}

func earned(day store.DayTotal, tariffs []store.Tariff) Money {
	if day.EnergyWh == 0 {
		return Money{}
	}
	for i := len(tariffs) - 1; i >= 0; i-- {
		if !tariffs[i].ValidFrom.After(day.Day) {
			return Money{Euros: day.EnergyWh / 1000 * float64(tariffs[i].MicroEuros) / 1e6}
		}
	}
	return Money{UnpricedDays: 1}
}

func byMonth(days []Row) []Row {
	var months []Row
	start := 0
	for i := range days {
		isLastOfMonth := i == len(days)-1 || days[i+1].Start.Month() != days[i].Start.Month()
		if isLastOfMonth {
			months = append(months, merge(days[start:i+1]))
			start = i + 1
		}
	}
	return months
}

func merge(rows []Row) Row {
	total := Row{Start: rows[0].Start}
	for _, row := range rows {
		total.EnergyWh += row.EnergyWh
		total.Earnings = total.Earnings.plus(row.Earnings)
		total.IncompleteDays += row.IncompleteDays
		if row.PeakPowerW != nil {
			peak := *row.PeakPowerW
			if total.PeakPowerW != nil {
				peak = math.Max(peak, *total.PeakPowerW)
			}
			total.PeakPowerW = &peak
		}
	}
	return total
}
