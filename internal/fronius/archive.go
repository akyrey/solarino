package fronius

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"time"
)

const (
	archiveEndpoint = "GetArchiveData.cgi"
	inverterNode    = "inverter/" + deviceID

	errorsChannel = "InverterErrors"
	eventsChannel = "InverterEvents"

	// The longest local day, when summer time ends.
	maxDaySeconds = 25 * 60 * 60
)

// Reading is one archive entry, normally covering five minutes. A nil value was not recorded.
type Reading struct {
	Time            time.Time
	IntervalSeconds *float64
	EnergyWh        *float64
	PowerW          *float64
	DC1VoltageV     *float64
	DC1CurrentA     *float64
	DC2VoltageV     *float64
	DC2CurrentA     *float64
	ACVoltageV      *float64
	ACCurrentA      *float64
	TemperatureC    *float64
}

// EventKind tells inverter errors from other events.
type EventKind string

const (
	KindError EventKind = "error"
	KindEvent EventKind = "event"
)

// Event is an error or event recorded by the inverter.
type Event struct {
	Time        time.Time
	Kind        EventKind
	Code        int
	Description string
	Details     json.RawMessage
}

// ArchiveDay holds everything recorded on one local day, in time order.
type ArchiveDay struct {
	Readings []Reading
	Events   []Event
}

var readingFields = map[string]func(*Reading) **float64{
	"TimeSpanInSec":               func(r *Reading) **float64 { return &r.IntervalSeconds },
	"EnergyReal_WAC_Sum_Produced": func(r *Reading) **float64 { return &r.EnergyWh },
	"PowerReal_PAC_Sum":           func(r *Reading) **float64 { return &r.PowerW },
	"Voltage_DC_String_1":         func(r *Reading) **float64 { return &r.DC1VoltageV },
	"Current_DC_String_1":         func(r *Reading) **float64 { return &r.DC1CurrentA },
	"Voltage_DC_String_2":         func(r *Reading) **float64 { return &r.DC2VoltageV },
	"Current_DC_String_2":         func(r *Reading) **float64 { return &r.DC2CurrentA },
	"Voltage_AC_Phase_1":          func(r *Reading) **float64 { return &r.ACVoltageV },
	"Current_AC_Phase_1":          func(r *Reading) **float64 { return &r.ACCurrentA },
	"Temperature_Powerstage":      func(r *Reading) **float64 { return &r.TemperatureC },
}

type archiveNode struct {
	Start time.Time
	Data  map[string]struct {
		Values map[string]json.RawMessage
	}
}

// ArchiveDay reads the readings, errors and events of the calendar day that day falls on, in day's
// location. That location must match the inverter's time zone.
func (c *Client) ArchiveDay(ctx context.Context, day time.Time) (ArchiveDay, error) {
	var nodes map[string]archiveNode
	if _, err := c.get(ctx, archiveEndpoint, archiveQuery(day), &nodes, c.archive); err != nil {
		return ArchiveDay{}, err
	}

	result, err := parseArchive(nodes, day)
	if err != nil {
		return ArchiveDay{}, fmt.Errorf("archive of %s: %w", day.Format(time.DateOnly), err)
	}
	return result, nil
}

func archiveQuery(day time.Time) url.Values {
	channels := []string{errorsChannel, eventsChannel}
	for channel := range readingFields {
		channels = append(channels, channel)
	}
	slices.Sort(channels)
	date := day.Format(time.DateOnly)
	return url.Values{
		"Scope":      {"System"},
		"SeriesType": {"Detail"},
		"StartDate":  {date},
		"EndDate":    {date},
		"Channel":    channels,
	}
}

func parseArchive(nodes map[string]archiveNode, day time.Time) (ArchiveDay, error) {
	var events []Event
	for name, node := range nodes {
		if got, want := node.Start.In(day.Location()).Format(time.DateOnly), day.Format(time.DateOnly); got != want {
			return ArchiveDay{}, fmt.Errorf("%s returned data for %s", name, got)
		}
		for channel, kind := range map[string]EventKind{errorsChannel: KindError, eventsChannel: KindEvent} {
			parsed, err := parseEvents(node, channel, kind)
			if err != nil {
				return ArchiveDay{}, fmt.Errorf("%s: %w", channel, err)
			}
			events = append(events, parsed...)
		}
	}
	slices.SortFunc(events, func(a, b Event) int {
		return cmp.Or(a.Time.Compare(b.Time), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Code, b.Code))
	})

	readings, err := parseReadings(nodes[inverterNode])
	if err != nil {
		return ArchiveDay{}, err
	}
	return ArchiveDay{Readings: readings, Events: events}, nil
}

func parseReadings(node archiveNode) ([]Reading, error) {
	byTime := map[time.Time]Reading{}
	for channel, field := range readingFields {
		for offset, raw := range node.Data[channel].Values {
			timestamp, err := timeAt(node.Start, offset)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", channel, err)
			}
			reading := byTime[timestamp]
			reading.Time = timestamp
			if err := json.Unmarshal(raw, field(&reading)); err != nil {
				return nil, fmt.Errorf("%s: %w", channel, err)
			}
			byTime[timestamp] = reading
		}
	}

	readings := make([]Reading, 0, len(byTime))
	for _, reading := range byTime {
		readings = append(readings, reading)
	}
	slices.SortFunc(readings, func(a, b Reading) int { return a.Time.Compare(b.Time) })
	return readings, nil
}

func parseEvents(node archiveNode, channel string, kind EventKind) ([]Event, error) {
	var events []Event
	for offset, raw := range node.Data[channel].Values {
		timestamp, err := timeAt(node.Start, offset)
		if err != nil {
			return nil, err
		}
		var entry struct {
			Code        int             `json:"#"`
			Description string          `json:"desc"`
			Details     json.RawMessage `json:"attr"`
		}
		if err := json.Unmarshal(raw, &entry); err != nil {
			return nil, err
		}
		events = append(events, Event{
			Time:        timestamp,
			Kind:        kind,
			Code:        entry.Code,
			Description: entry.Description,
			Details:     entry.Details,
		})
	}
	return events, nil
}

// timeAt converts an archive offset, in seconds after the start of the day, to a UTC time.
func timeAt(start time.Time, offset string) (time.Time, error) {
	seconds, err := strconv.Atoi(offset)
	if err != nil || seconds < 0 || seconds > maxDaySeconds {
		return time.Time{}, fmt.Errorf("invalid time offset %q", offset)
	}
	return start.UTC().Add(time.Duration(seconds) * time.Second), nil
}
