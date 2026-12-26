# Implementation plan: Fronius dashboard

Custom dashboard and reports for a Fronius Primo 6.0-1 (Datamanager card, no Smart Meter).
Production data only. Agreed on 2026-12-26.

## Known facts

Measured on the inverter on 2026-12-26 unless marked *manual* (Fronius Solar API V1, 42,0410,2012, May 2025).

- No meter, battery, Ohmpilot or sensor card. Grid and load fields are `null`.
- Datamanager 3.34.1-5, time zone Europe/Rome. No authentication (*manual*: not available either).
- `CommonInverterData` returns power, energy counters, AC values, status, and **one** DC voltage/current pair.
  Values for each of the two DC inputs come only from the archive.
- `MinMaxInverterData` works.
- The archive has 5-minute data for both DC inputs and goes back to at least June 2024.
  Set a start date to ignore data from before the inverter was installed at its present place.
- One request through the `.lan` hostname failed with a 502, so failed requests must be retried.
- Limits (*manual*): at most 2 parallel live requests with 4 s between calls. Archive requests are never parallel,
  with 120 s between calls.
- DST change days have known time errors in the archive (*manual*).
- At dusk the live status becomes 3 (startup) with error code **306**, and power and AC values disappear. The archive
  logged no error for it, so 306 is routine and must never trigger an alert.

## Architecture

```
Inverter <--HTTP-- collector --> SQLite --> reports / API --> React UI
 (direct IP)          |                         ^
                      +--> alerts --> Home Assistant
                                                |
                             browser --> Traefik + Authentik
```

One Go binary with the built React app embedded, in one container.

| Package | Responsibility |
|---|---|
| `internal/fronius` | API client: typed responses, validation, retries, and a single queue that enforces both rate limits |
| `internal/collector` | Schedules live reads, archive downloads and gap filling |
| `internal/store` | SQLite access, migrations, backups |
| `internal/report` | Totals, earnings, CSV and PDF |
| `internal/alert` | Alert rules, deduplication, Home Assistant notifications |
| `internal/httpapi` | JSON API, static files |
| `web/` | React and TypeScript interface |

### Collection schedule

| What | Interval | Stored |
|---|---|---|
| `CommonInverterData` | 15 s | Latest value in memory only |
| `MinMaxInverterData` | 5 min | Daily peaks |
| Archive, current day | 30 min | 5-minute readings, errors, events |
| Archive, missing days | One day per request, 120 s apart | Same |

The archive is the only source for stored readings, so nothing is counted twice. Writes are upserts, so
downloading the same day again is harmless.

### Data model

- `readings`: UTC timestamp (primary key), interval seconds, energy Wh, power W, DC voltage and current for inputs 1 and 2,
  AC voltage and current, temperature
- `daily_peaks`: local date, maximum power, AC voltage and DC voltage
- `inverter_events`: timestamp, kind (error or event), code, description, details
- `status_changes`: one row each time the inverter answers differently
- `tariffs` (phase 5): valid-from date, price per kWh in integer micro-euros
- `collection_days`: local date, last attempt, complete or not. Drives gap filling
- `alerts` (phase 6): rule, message, opened, closed, and which notifications were delivered

Timestamps are stored in UTC and grouped by Europe/Rome days. Totals come from `readings`, never from the inverter's counters.

### API

`GET /api/live`, `/api/readings`, `/api/summary`, `/api/events`, `/api/reports` (also as `.csv` and `.pdf`),
`/api/tariffs` (GET, PUT, DELETE), `/api/status`, and `/healthz`. JSON responses use one envelope: data, error, metadata.

### Configuration

Environment variables, documented in `.env.example`: inverter URL, start date, latitude and longitude (for daylight),
Home Assistant URL, token and notify service, database path, backup folder.
The app checks them at startup and stops with a clear message if one is missing.

## Phases

Progress: phases 1 to 3 and 5 completed on 2026-12-26. Phase 4 is ready but not yet deployed (see decision 24). Phase 6 is built and tested against a simulated Home Assistant, but no alert has reached a real phone yet, and the limits are estimates (see decision 34). The overnight record needs the collector to run for a few nights.

Each phase is written test-first, with at least 80% coverage, and ends with something usable.

### 1. Foundation and inverter client
- Git repository, Go module, Vite app, linting, CI, `.env.example`
- Client tested against saved responses from this inverter, with device identifiers removed
- Error and event parsing uses the manual's examples, because no real ones have been seen yet
- **Done when:** a command prints live values and one archived day, and tests prove both rate limits are respected

### 2. Storage and collector
- Migrations, repositories, scheduling, backfill from 2026-12-01, gap filling, daily backup (last 30 kept)
- Wait 120 s after every start, so a restart also respects the archive pause
- Record how the inverter answers overnight, before the "lost contact" rule is written
- Tests: restart mid-backfill, 502 responses, both DST days, partial days
- **Done when:** stored daily totals match the inverter's `DailySum`, and a deliberate outage is filled automatically

### 3. API and dashboard
- Screens: Live, History, Technical, Events, Settings
- Designed for phones first, dark and light themes, installable to the home screen
- Live screen clearly shows stale data and the difference between "asleep" and "unreachable"
- **Done when:** all screens work at phone and desktop widths in Playwright tests

### 4. Deployment
- Multi-stage image for the host's CPU, non-root user, health check, Compose file
- Traefik labels with the Authentik forward-auth middleware, and **no published port**
- Cross-origin protection on every request that changes data
- **Done when:** a logged-out visitor is sent to Authentik, and the app can't be reached around the proxy

Deployment comes before reports so real data is collected and checked as early as possible.

### 5. Reports
- Day, month, year and custom ranges: production, peak power, best and worst day, estimated earnings, missing-data notice
- CSV and PDF downloads, using a PDF library whose maintenance and licence are checked first
- Earnings use the price valid on each day and are labelled as estimates
- **Done when:** totals match hand-checked examples, including a mid-month price change

### 6. Alerts
- Inverter error, no production in daylight, lost contact, high temperature, DC inputs drifting apart
- Each problem sends one notification when it starts and one when it ends
- Thresholds are set after reviewing a few weeks of real data. The drift rule must allow for inputs of different sizes
- **Done when:** simulated faults reach the phone through Home Assistant, and a normal night sends nothing

### Later
Year-on-year comparison (from December 2027), weather-adjusted output, Smart Meter data and savings, monthly emails.

## Risks and open checks

| Risk | Handling |
|---|---|
| The Datamanager may go offline at night | Let the phase 2 collector record several nights before writing the "lost contact" rule |
| The price may cover exports only | Check the contract. Until then, label earnings as an estimate |
| Inverter and certified meter differ slightly | State it on every report |
| The inverter API has no password | Never publish it. Check that `inverter.example.lan` is not reachable from the internet |
| Other containers on the proxy network can bypass Authentik | Use a dedicated Docker network shared only with Traefik |

## Needed from the owner

- Before phase 2: the inverter's direct IP, reserved in the router
- Before phase 4: host CPU type (x86 or ARM), dashboard address, Traefik network and Authentik middleware names, backup folder
- Before phase 6: approximate location, Home Assistant notify service name, and an access token placed directly in `.env`
