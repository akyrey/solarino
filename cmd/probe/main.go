// Command probe prints the inverter's live values and one archived day, to check the connection.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"time"
	_ "time/tzdata"

	"github.com/akyrey/solarino/internal/config"
	"github.com/akyrey/solarino/internal/fronius"
)

const (
	addressVariable = "INVERTER_URL"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Getenv(addressVariable), os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "probe:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, address string, out io.Writer) error {
	zone, err := time.LoadLocation(config.TimeZone)
	if err != nil {
		return err
	}
	flags := flag.NewFlagSet("probe", flag.ContinueOnError)
	yesterday := time.Now().In(zone).AddDate(0, 0, -1).Format(time.DateOnly)
	date := flags.String("day", yesterday, "archived day to print, as YYYY-MM-DD")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	day, err := time.ParseInLocation(time.DateOnly, *date, zone)
	if err != nil {
		return fmt.Errorf("-day must look like 2026-12-25: %w", err)
	}
	if address == "" {
		return fmt.Errorf("set %s to the inverter's address", addressVariable)
	}
	client, err := fronius.NewClient(address, nil)
	if err != nil {
		return err
	}

	live, err := client.Live(ctx)
	if err != nil {
		return err
	}
	printLive(out, live, zone)
	archive, err := client.ArchiveDay(ctx, day)
	if err != nil {
		return err
	}
	printArchive(out, archive, *date)
	return nil
}

func printLive(out io.Writer, live fronius.Live, zone *time.Location) {
	_, _ = fmt.Fprintf(out, "Live at %s (status %s, error %s)\n",
		live.Time.In(zone).Format(time.DateTime), formatCode(live.StatusCode), formatCode(live.ErrorCode))
	for _, line := range []struct {
		name, unit string
		value      *float64
	}{
		{"Power", "W", live.PowerW},
		{"AC voltage", "V", live.ACVoltageV},
		{"AC current", "A", live.ACCurrentA},
		{"Frequency", "Hz", live.FrequencyHz},
		{"DC voltage", "V", live.DCVoltageV},
		{"DC current", "A", live.DCCurrentA},
		{"Energy today", "Wh", live.DayEnergyWh},
		{"Energy this year", "Wh", live.YearEnergyWh},
		{"Lifetime energy", "Wh", live.TotalEnergyWh},
	} {
		if line.value == nil {
			_, _ = fmt.Fprintf(out, "  %-17s not reported\n", line.name)
			continue
		}
		_, _ = fmt.Fprintf(out, "  %-17s %.2f %s\n", line.name, *line.value, line.unit)
	}
}

func formatCode(code *int) string {
	if code == nil {
		return "not reported"
	}
	return strconv.Itoa(*code)
}

func printArchive(out io.Writer, archive fronius.ArchiveDay, date string) {
	var energy, peak float64
	for _, reading := range archive.Readings {
		if reading.EnergyWh != nil {
			energy += *reading.EnergyWh
		}
		if reading.PowerW != nil {
			peak = max(peak, *reading.PowerW)
		}
	}
	_, _ = fmt.Fprintf(out, "Archive of %s: %d readings, %.0f Wh, highest average power %.0f W\n",
		date, len(archive.Readings), energy, peak)
	for _, event := range archive.Events {
		_, _ = fmt.Fprintf(out, "  %s %s %d %q\n", event.Time.Format(time.RFC3339), event.Kind, event.Code, event.Description)
	}
}
