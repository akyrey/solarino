package alert

import (
	"fmt"
	"slices"
	"time"

	"github.com/akyrey/solarino/internal/collector"
	"github.com/akyrey/solarino/internal/fronius"
	"github.com/akyrey/solarino/internal/store"
)

// verdict is what a rule concludes from one look at the data.
type verdict int

const (
	// unknown changes nothing. For example, missing production says nothing at night.
	unknown verdict = iota
	good
	bad
)

type finding struct {
	verdict verdict
	message string
}

// rule describes one kind of problem.
type rule struct {
	name  string
	title string
	// badFor and goodFor are how long a verdict must last before the alert opens or closes.
	badFor, goodFor time.Duration
}

var (
	faultRule      = rule{"fault", "Inverter fault", 5 * time.Minute, 5 * time.Minute}
	contactRule    = rule{"contact", "Inverter not reachable", 30 * time.Minute, 2 * time.Minute}
	productionRule = rule{"production", "No production in daylight", time.Hour, 5 * time.Minute}
	heatRule       = rule{"heat", "Inverter very hot", 0, 0}
	balanceRule    = rule{"balance", "Panel inputs out of balance", 0, 0}
	rules          = []rule{faultRule, contactRule, productionRule, heatRule, balanceRule}
)

const (
	// The sun must be this high, in degrees, before silence or missing production is a problem.
	contactElevation    = 5
	productionElevation = 10

	hotFrom     = 80.0
	cooledBelow = 75.0

	recentDays     = 3
	usualDays      = 14
	minUsualDays   = 10
	minDayEnergyWh = 1000
	shareTolerance = 0.08
)

func checkFault(s collector.Snapshot) finding {
	if s.State != store.StateOnline || s.Live == nil {
		return finding{}
	}
	if s.Live.Condition() != fronius.ConditionFault {
		return finding{verdict: good}
	}
	code := "without a code"
	if s.Live.ErrorCode != nil {
		code = fmt.Sprintf("with code %d", *s.Live.ErrorCode)
	}
	return finding{bad, "The inverter reports a fault " + code + "."}
}

func checkContact(s collector.Snapshot, elevation float64) finding {
	switch {
	case s.State == store.StateOnline:
		return finding{verdict: good}
	case s.State == "" || elevation < contactElevation:
		return finding{}
	default:
		return finding{bad, "The inverter has not answered for 30 minutes, although it is day."}
	}
}

func checkProduction(s collector.Snapshot, elevation float64) finding {
	if s.State != store.StateOnline || s.Live == nil {
		return finding{}
	}
	switch s.Live.Condition() {
	case fronius.ConditionProducing:
		return finding{verdict: good}
	case fronius.ConditionIdle:
		if elevation >= productionElevation {
			return finding{bad, "The inverter answers, but has produced nothing for an hour, although it is day."}
		}
	}
	return finding{}
}

// checkHeat opens an alert for any hot reading since the last one, because readings arrive in groups.
// While an alert is open, only the newest reading matters.
func checkHeat(readings []fronius.Reading, isOpen bool, solvedAt time.Time) finding {
	highest := 0.0
	for _, reading := range readings {
		if reading.TemperatureC != nil && reading.Time.After(solvedAt) {
			highest = max(highest, *reading.TemperatureC)
		}
	}
	if !isOpen && highest >= hotFrom {
		return finding{bad, fmt.Sprintf("The inverter reached %.0f °C. Check that air can flow around it.", highest)}
	}
	for _, reading := range slices.Backward(readings) {
		// The inverter records zero while it is asleep.
		if reading.TemperatureC == nil || *reading.TemperatureC == 0 {
			continue
		}
		switch temperature := *reading.TemperatureC; {
		case temperature >= hotFrom:
			return finding{verdict: bad}
		case temperature < cooledBelow:
			return finding{verdict: good}
		}
		return finding{}
	}
	return finding{}
}

// checkBalance compares how the two DC inputs shared the energy lately with how they usually do.
// Inputs may differ in size, so only a lasting change matters.
func checkBalance(usual, recent []store.DayTotal) finding {
	usualShares, recentShares := inputShares(usual), inputShares(recent)
	if len(usualShares) < minUsualDays || len(recentShares) < recentDays {
		return finding{}
	}
	slices.Sort(usualShares)
	median := usualShares[len(usualShares)/2]
	lowest, highest := slices.Min(recentShares), slices.Max(recentShares)
	weaker := 0
	switch {
	case highest < median-shareTolerance:
		weaker = 1
	case lowest > median+shareTolerance:
		weaker = 2
	case lowest >= median-shareTolerance && highest <= median+shareTolerance:
		return finding{verdict: good}
	default:
		return finding{}
	}
	return finding{bad, fmt.Sprintf("For %d days, input %d has delivered less than usual compared to the other input. "+
		"Check its panels for shade, dirt or damage.", recentDays, weaker)}
}

// inputShares returns input 1's part of the DC energy for each day with enough energy to judge.
func inputShares(days []store.DayTotal) []float64 {
	var shares []float64
	for _, day := range days {
		if day.DC1EnergyWh == nil || day.DC2EnergyWh == nil {
			continue
		}
		if total := *day.DC1EnergyWh + *day.DC2EnergyWh; total >= minDayEnergyWh {
			shares = append(shares, *day.DC1EnergyWh/total)
		}
	}
	return shares
}
