package fronius

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestLiveWhileProducing(t *testing.T) {
	client, fake := newTestClient(t, fixture(t, "live_producing.json"))

	live, err := client.Live(t.Context())

	if err != nil {
		t.Fatal(err)
	}
	wantValue(t, "power", live.PowerW, 45)
	wantValue(t, "AC voltage", live.ACVoltageV, 226.9)
	wantValue(t, "AC current", live.ACCurrentA, 0.2)
	wantValue(t, "frequency", live.FrequencyHz, 49.98)
	wantValue(t, "DC voltage", live.DCVoltageV, 71.6)
	wantValue(t, "DC current", live.DCCurrentA, 1.09)
	wantValue(t, "day energy", live.DayEnergyWh, 3552)
	wantValue(t, "year energy", live.YearEnergyWh, 12773.4)
	wantValue(t, "lifetime energy", live.TotalEnergyWh, 12345678)
	wantCode(t, "status", live.StatusCode, 7)
	wantCode(t, "error", live.ErrorCode, 0)
	if want := time.Date(2026, 12, 26, 15, 15, 10, 0, time.UTC); !live.Time.Equal(want) {
		t.Errorf("time = %v, want %v", live.Time, want)
	}
	if got := fake.calls[0].path; got != "/solar_api/v1/GetInverterRealtimeData.cgi" {
		t.Errorf("path = %s", got)
	}
	if got := fake.calls[0].query["DataCollection"]; !slices.Equal(got, []string{"CommonInverterData"}) {
		t.Errorf("collection = %v", got)
	}
}

func TestLiveAtDuskReportsMissingValuesAsMissing(t *testing.T) {
	client, _ := newTestClient(t, fixture(t, "live_dusk.json"))

	live, err := client.Live(t.Context())

	if err != nil {
		t.Fatal(err)
	}
	if live.PowerW != nil || live.ACVoltageV != nil {
		t.Error("power and AC voltage must be missing, not zero")
	}
	wantCode(t, "status", live.StatusCode, 3)
	wantCode(t, "error", live.ErrorCode, 306)
}

func TestLiveWithoutStatusReportsItAsMissing(t *testing.T) {
	client, _ := newTestClient(t, statusReply("0"))

	live, err := client.Live(t.Context())

	if err != nil {
		t.Fatal(err)
	}
	if live.StatusCode != nil || live.ErrorCode != nil {
		t.Error("status and error must be missing, not zero")
	}
}

func TestPeaks(t *testing.T) {
	client, fake := newTestClient(t, fixture(t, "peaks.json"))

	peaks, err := client.Peaks(t.Context())

	if err != nil {
		t.Fatal(err)
	}
	wantValue(t, "maximum power", peaks.DayMaxPowerW, 2364)
	wantValue(t, "maximum AC voltage", peaks.DayMaxACVoltageV, 242.3)
	wantValue(t, "maximum DC voltage", peaks.DayMaxDCVoltageV, 136)
	if got := fake.calls[0].query["DataCollection"]; !slices.Equal(got, []string{"MinMaxInverterData"}) {
		t.Errorf("collection = %v", got)
	}
}

func TestArchiveDayReadings(t *testing.T) {
	client, fake := newTestClient(t, fixture(t, "archive_day.json"))

	day, err := client.ArchiveDay(t.Context(), date(t, "2026-12-25"))

	if err != nil {
		t.Fatal(err)
	}
	if len(day.Readings) != 288 {
		t.Fatalf("got %d readings, want 288", len(day.Readings))
	}
	if want := time.Date(2026, 12, 24, 23, 0, 0, 0, time.UTC); !day.Readings[0].Time.Equal(want) {
		t.Errorf("first reading at %v, want %v", day.Readings[0].Time, want)
	}
	var energy, maxDC1, maxDC2 float64
	for i, reading := range day.Readings {
		if i > 0 && !reading.Time.After(day.Readings[i-1].Time) {
			t.Fatalf("readings are not in time order at %d", i)
		}
		energy += *reading.EnergyWh
		maxDC1 = max(maxDC1, *reading.DC1CurrentA)
		maxDC2 = max(maxDC2, *reading.DC2CurrentA)
	}
	wantValue(t, "energy", &energy, 6804.405)
	wantValue(t, "highest input 1 current", &maxDC1, 17.67)
	wantValue(t, "highest input 2 current", &maxDC2, 12.01)
	wantValue(t, "interval", day.Readings[0].IntervalSeconds, 297)

	query := fake.calls[0].query
	if query["StartDate"][0] != "2026-12-25" || query["EndDate"][0] != "2026-12-25" {
		t.Errorf("requested %v to %v", query["StartDate"], query["EndDate"])
	}
	wantChannels := []string{
		"Current_AC_Phase_1", "Current_DC_String_1", "Current_DC_String_2", "EnergyReal_WAC_Sum_Produced",
		"InverterErrors", "InverterEvents", "PowerReal_PAC_Sum", "Temperature_Powerstage", "TimeSpanInSec",
		"Voltage_AC_Phase_1", "Voltage_DC_String_1", "Voltage_DC_String_2",
	}
	if !slices.Equal(query["Channel"], wantChannels) {
		t.Errorf("channels = %v, want %v", query["Channel"], wantChannels)
	}
}

func TestArchiveDayEventsAndErrors(t *testing.T) {
	client, _ := newTestClient(t, fixture(t, "archive_events.json"))

	day, err := client.ArchiveDay(t.Context(), date(t, "2018-03-02"))

	if err != nil {
		t.Fatal(err)
	}
	if len(day.Readings) != 0 || len(day.Events) != 2 {
		t.Fatalf("got %d readings and %d events, want 0 and 2", len(day.Readings), len(day.Events))
	}
	first, second := day.Events[0], day.Events[1]
	if first.Kind != KindError || first.Code != 482 {
		t.Errorf("first = %+v, want error 482", first)
	}
	if second.Kind != KindEvent || second.Code != 3 || second.Description != "Power limitation 20%" {
		t.Errorf("second = %+v, want event 3", second)
	}
	if want := time.Date(2018, 3, 2, 10, 41, 0, 0, time.UTC); !second.Time.Equal(want) {
		t.Errorf("event time = %v, want %v", second.Time, want)
	}
}

func TestArchiveDayKeepsMissingValuesMissing(t *testing.T) {
	client, _ := newTestClient(t, archiveReply("2026-12-25T00:00:00+01:00",
		`"PowerReal_PAC_Sum":{"Unit":"W","Values":{"300":null,"0":12}},"Voltage_DC_String_1":{"Unit":"V","Values":{"300":5}}`))

	day, err := client.ArchiveDay(t.Context(), date(t, "2026-12-25"))

	if err != nil {
		t.Fatal(err)
	}
	if len(day.Readings) != 2 {
		t.Fatalf("got %d readings, want 2", len(day.Readings))
	}
	wantValue(t, "power", day.Readings[0].PowerW, 12)
	wantValue(t, "DC voltage", day.Readings[1].DC1VoltageV, 5)
	if day.Readings[0].DC1VoltageV != nil || day.Readings[1].PowerW != nil {
		t.Error("missing values must stay missing")
	}
}

func TestArchiveDayAcceptsDaysWhenTheClockChanges(t *testing.T) {
	cases := map[string]struct {
		day, start, lastOffset string
		wantLast               time.Time
	}{
		"23-hour day": {"2027-03-28", "2027-03-28T00:00:00+01:00", "82500", time.Date(2027, 3, 28, 21, 55, 0, 0, time.UTC)},
		"25-hour day": {"2027-10-31", "2027-10-31T00:00:00+02:00", "89700", time.Date(2027, 10, 31, 22, 55, 0, 0, time.UTC)},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			client, _ := newTestClient(t, archiveReply(c.start,
				`"PowerReal_PAC_Sum":{"Unit":"W","Values":{"0":0,"`+c.lastOffset+`":0}}`))

			day, err := client.ArchiveDay(t.Context(), date(t, c.day))

			if err != nil {
				t.Fatal(err)
			}
			if last := day.Readings[1].Time; !last.Equal(c.wantLast) {
				t.Errorf("last reading at %v, want %v", last, c.wantLast)
			}
		})
	}
}

func TestArchiveDayWithoutData(t *testing.T) {
	client, _ := newTestClient(t, statusReply("0"))

	day, err := client.ArchiveDay(t.Context(), date(t, "2026-12-25"))

	if err != nil {
		t.Fatal(err)
	}
	if len(day.Readings) != 0 || len(day.Events) != 0 {
		t.Errorf("got %+v, want an empty day", day)
	}
}

func TestArchiveDayRejectsBadData(t *testing.T) {
	const start = "2026-12-25T00:00:00+01:00"
	replies := map[string]reply{
		"different day":   archiveReply("2026-12-24T00:00:00+01:00", ``),
		"unreadable date": archiveReply("yesterday", ``),
		"offset is text":  archiveReply(start, `"PowerReal_PAC_Sum":{"Values":{"noon":1}}`),
		"offset negative": archiveReply(start, `"PowerReal_PAC_Sum":{"Values":{"-5":1}}`),
		"offset too late": archiveReply(start, `"PowerReal_PAC_Sum":{"Values":{"90001":1}}`),
		"value is text":   archiveReply(start, `"PowerReal_PAC_Sum":{"Values":{"0":"high"}}`),
		"event is text":   archiveReply(start, `"InverterErrors":{"Values":{"0":"broken"}}`),
	}
	for name, bad := range replies {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client, _ := newTestClient(t, bad)

				if _, err := client.ArchiveDay(t.Context(), date(t, "2026-12-25")); err == nil {
					t.Error("got no error")
				}
			})
		})
	}
}

func archiveReply(start, channels string) reply {
	body := strings.NewReplacer("START", start, "CHANNELS", channels).Replace(
		`{"Body":{"Data":{"inverter/1":{"Start":"START","End":"START","Data":{CHANNELS}}}},` +
			`"Head":{"Status":{"Code":0},"Timestamp":"2026-12-26T10:00:00+01:00"}}`)
	return reply{status: 200, body: body}
}
