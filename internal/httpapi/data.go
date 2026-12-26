package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"fronius-dashboard/internal/alert"
	"fronius-dashboard/internal/store"
)

const (
	maxReadingDays = 7
	maxSummaryDays = 366 * 5
)

type liveData struct {
	// Condition is producing, idle, fault, unreachable, or unknown before the first request.
	Condition     string     `json:"condition"`
	CheckedAt     *time.Time `json:"checkedAt"`
	ReadingAt     *time.Time `json:"readingAt"`
	StatusCode    *int       `json:"statusCode"`
	ErrorCode     *int       `json:"errorCode"`
	PowerW        *float64   `json:"powerW"`
	ACVoltageV    *float64   `json:"acVoltageV"`
	ACCurrentA    *float64   `json:"acCurrentA"`
	FrequencyHz   *float64   `json:"frequencyHz"`
	DCVoltageV    *float64   `json:"dcVoltageV"`
	DCCurrentA    *float64   `json:"dcCurrentA"`
	DayEnergyWh   *float64   `json:"dayEnergyWh"`
	TotalEnergyWh *float64   `json:"totalEnergyWh"`
}

func (s *Server) live(w http.ResponseWriter, _ *http.Request) {
	snapshot := s.Latest()
	data := liveData{Condition: "unknown"}
	if !snapshot.CheckedAt.IsZero() {
		data.CheckedAt = &snapshot.CheckedAt
		data.Condition = "unreachable"
	}
	if live := snapshot.Live; live != nil {
		if snapshot.State == store.StateOnline {
			data.Condition = string(live.Condition())
		}
		data.ReadingAt = &live.Time
		data.StatusCode, data.ErrorCode = live.StatusCode, live.ErrorCode
		data.PowerW, data.FrequencyHz = live.PowerW, live.FrequencyHz
		data.ACVoltageV, data.ACCurrentA = live.ACVoltageV, live.ACCurrentA
		data.DCVoltageV, data.DCCurrentA = live.DCVoltageV, live.DCCurrentA
		data.DayEnergyWh, data.TotalEnergyWh = live.DayEnergyWh, live.TotalEnergyWh
	}
	s.write(w, http.StatusOK, response{Data: data})
}

type readingData struct {
	Time         time.Time `json:"time"`
	EnergyWh     *float64  `json:"energyWh"`
	PowerW       *float64  `json:"powerW"`
	DC1VoltageV  *float64  `json:"dc1VoltageV"`
	DC1CurrentA  *float64  `json:"dc1CurrentA"`
	DC2VoltageV  *float64  `json:"dc2VoltageV"`
	DC2CurrentA  *float64  `json:"dc2CurrentA"`
	ACVoltageV   *float64  `json:"acVoltageV"`
	ACCurrentA   *float64  `json:"acCurrentA"`
	TemperatureC *float64  `json:"temperatureC"`
}

func (s *Server) readings(r *http.Request) (any, error) {
	first, last, err := s.period(r, maxReadingDays)
	if err != nil {
		return nil, err
	}
	readings, err := s.Store.Readings(r.Context(), first, store.NextMidnight(last))
	if err != nil {
		return nil, err
	}
	data := make([]readingData, 0, len(readings))
	for _, reading := range readings {
		data = append(data, readingData{
			Time: reading.Time, EnergyWh: reading.EnergyWh, PowerW: reading.PowerW,
			DC1VoltageV: reading.DC1VoltageV, DC1CurrentA: reading.DC1CurrentA,
			DC2VoltageV: reading.DC2VoltageV, DC2CurrentA: reading.DC2CurrentA,
			ACVoltageV: reading.ACVoltageV, ACCurrentA: reading.ACCurrentA, TemperatureC: reading.TemperatureC,
		})
	}
	return data, nil
}

type dayData struct {
	Day             string   `json:"day"`
	EnergyWh        float64  `json:"energyWh"`
	PeakPowerW      *float64 `json:"peakPowerW"`
	MomentaryPeakW  *float64 `json:"momentaryPeakW"`
	MaxTemperatureC *float64 `json:"maxTemperatureC"`
	// Recorded tells whether readings cover the whole day, or for today, the day so far.
	Recorded bool `json:"recorded"`
}

func (s *Server) summary(r *http.Request) (any, error) {
	first, last, err := s.period(r, maxSummaryDays)
	if err != nil {
		return nil, err
	}
	today := s.today()
	first, last = s.collected(first, last)
	totals, err := s.Store.DayTotals(r.Context(), first, last)
	if err != nil {
		return nil, err
	}
	data := make([]dayData, 0, len(totals))
	for _, total := range totals {
		data = append(data, dayData{
			Day: total.Day.Format(time.DateOnly), EnergyWh: total.EnergyWh, PeakPowerW: total.PeakPowerW,
			MomentaryPeakW: total.MomentaryPeakW, MaxTemperatureC: total.MaxTemperatureC,
			Recorded: total.IsRecorded(today),
		})
	}
	return data, nil
}

type eventData struct {
	Time        time.Time       `json:"time"`
	Kind        string          `json:"kind"`
	Code        int             `json:"code"`
	Description string          `json:"description"`
	Details     json.RawMessage `json:"details"`
}

type contactData struct {
	Time  time.Time   `json:"time"`
	State store.State `json:"state"`
}

type alertData struct {
	Title    string     `json:"title"`
	Message  string     `json:"message"`
	OpenedAt time.Time  `json:"openedAt"`
	ClosedAt *time.Time `json:"closedAt"`
}

func (s *Server) events(r *http.Request) (any, error) {
	first, last, err := s.period(r, maxSummaryDays)
	if err != nil {
		return nil, err
	}
	end := store.NextMidnight(last)
	events, err := s.Store.Events(r.Context(), first, end)
	if err != nil {
		return nil, err
	}
	changes, err := s.Store.ContactChanges(r.Context(), first, end)
	if err != nil {
		return nil, err
	}
	alerts, err := s.Store.Alerts(r.Context(), first, end)
	if err != nil {
		return nil, err
	}
	data := struct {
		Alerts   []alertData   `json:"alerts"`
		Inverter []eventData   `json:"inverter"`
		Contact  []contactData `json:"contact"`
	}{Alerts: []alertData{}, Inverter: []eventData{}, Contact: []contactData{}}
	for _, a := range alerts {
		data.Alerts = append(data.Alerts, alertData{alert.Title(a.Rule), a.Message, a.OpenedAt, a.ClosedAt})
	}
	for _, e := range events {
		data.Inverter = append(data.Inverter, eventData{e.Time, string(e.Kind), e.Code, e.Description, e.Details})
	}
	for _, c := range changes {
		data.Contact = append(data.Contact, contactData(c))
	}
	return data, nil
}

func (s *Server) status(r *http.Request) (any, error) {
	days, err := s.Store.Days(r.Context())
	if err != nil {
		return nil, err
	}
	data := struct {
		StartDate    string     `json:"startDate"`
		LastDownload *time.Time `json:"lastDownload"`
		MissingDays  int        `json:"missingDays"`
		SendsAlerts  bool       `json:"sendsAlerts"`
	}{StartDate: s.StartDate.Format(time.DateOnly), SendsAlerts: s.SendsAlerts}
	for _, state := range days {
		if data.LastDownload == nil || state.AttemptedAt.After(*data.LastDownload) {
			data.LastDownload = &state.AttemptedAt
		}
	}
	for day := s.StartDate; day.Before(s.today()); day = store.NextMidnight(day) {
		if !days[day.Format(time.DateOnly)].Complete {
			data.MissingDays++
		}
	}
	return data, nil
}

// period reads the from and to dates of a request, both included.
func (s *Server) period(r *http.Request, maxDays int) (first, last time.Time, err error) {
	query := r.URL.Query()
	first, firstErr := time.ParseInLocation(time.DateOnly, query.Get("from"), s.StartDate.Location())
	last, lastErr := time.ParseInLocation(time.DateOnly, query.Get("to"), s.StartDate.Location())
	switch {
	case firstErr != nil || lastErr != nil:
		return first, last, invalid("Choose a start and an end date.")
	case last.Before(first):
		return first, last, invalid("The end date must not be before the start date.")
	case !last.Before(first.AddDate(0, 0, maxDays)):
		return first, last, invalid("This period is too long.")
	}
	return first, last, nil
}

// collected limits a period to the days since collection started. Nothing is left if last is before first.
func (s *Server) collected(first, last time.Time) (time.Time, time.Time) {
	if first.Before(s.StartDate) {
		first = s.StartDate
	}
	if today := s.today(); last.After(today) {
		last = today
	}
	return first, last
}

func (s *Server) today() time.Time {
	now := time.Now().In(s.StartDate.Location())
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
}
