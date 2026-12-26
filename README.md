# Solarino

Self-hosted dashboard for Fronius solar inverters: live power, history, PDF and CSV reports, and alerts through Home Assistant.
Works on phones and computers.

- **Live and history:** current power, and energy by day, month and year
- **Technical data:** voltage, current and temperature, for each of the two panel inputs
- **Reports:** any period, with estimated earnings from your own price per kWh
- **Alerts:** faults, lost contact, missing production, heat, and panel inputs drifting apart

It reads the local Fronius Solar API V1 and never changes anything on the inverter. So far it has only been tested with a
Primo 6.0-1 with a Datamanager card. It shows production only (no Smart Meter or battery data), and days follow Italian time.

The [plan](docs/plan.md) describes the design, and [decisions](docs/decisions.md) lists the choices made along the way.

## Check the inverter connection

```sh
INVERTER_URL=http://<inverter-ip> go run ./cmd/probe -day 2026-12-25
```

Prints the live values and one archived day. Wait two minutes between runs: the inverter allows
one archive request every 120 seconds, and the program can only enforce that within a single run.

## Run

```sh
(cd web && pnpm install && pnpm build)
INVERTER_URL=http://<inverter-ip> START_DATE=2026-12-01 go run ./cmd/dashboard
```

Then open <http://127.0.0.1:8080> and set your price per kWh under *Settings*. Let it start on your first day of production. The program downloads every day since the start date and keeps the database up to date. The first archive data
arrives after two minutes, and each missing day takes two more. All settings are listed in
[.env.example](.env.example). They are read from the environment: the program does not load `.env` itself.

Run only one collector or probe at a time, because the inverter's rate limits apply to all of them together.

## Alerts

The program reports these problems once when they start and once when they end. They are listed on the Events page and,
if Home Assistant is configured, sent to your phone.

| Problem | Reported when |
|---|---|
| Inverter fault | it lasts 5 minutes |
| Inverter not reachable | 30 minutes in daylight |
| No production in daylight | 1 hour with the sun at least 10° high |
| Inverter very hot | 80 °C or more |
| Panel inputs out of balance | one input's part of the energy changes by 8 points or more for 3 days, once 10 usual days are known |

To check the connection to your phone, send a test: `docker compose exec dashboard /dashboard test-alert`, or
`go run ./cmd/dashboard test-alert` with the settings from [.env.example](.env.example) in the environment.

## Deploy

Runs in Docker on the home server, behind Traefik and Authentik.

1. Copy `.env.example` to `.env` and fill it in. Use the names from your Traefik and Authentik setup.
2. Create the backup folder and let the program write there: `mkdir -p backups && sudo chown 65532:65532 backups`.
3. Add the dashboard's address to an application and provider (forward auth) in Authentik.
4. Start it with `docker compose up --detach --build`.
5. If you use notifications, send a test as described under *Alerts*.
6. Open the address in a private browser window. **You must see the Authentik login.** If you see the dashboard,
   stop it with `docker compose down` and check `AUTHENTIK_MIDDLEWARE`.

The dashboard has no login of its own, and any container in the Traefik network can reach it directly. Use a network that
only holds services you trust. To restore a backup, stop the container and copy the file to `/data/solarino.db` in the `data`
volume, removing `solarino.db-wal` and `solarino.db-shm` there.

### Published image

CI tests every push to `main` and then publishes the image to Docker Hub for amd64 and arm64, as `main` and `sha-<commit>`.
A Git tag such as `v1.2.0` also publishes `1.2.0`, `1.2` and `latest`. In the GitHub repository, set the variable
`DOCKERHUB_USERNAME` and the secret `DOCKERHUB_TOKEN` (an access token with read and write permission). Without the variable,
CI only builds and tests the image.

## Development

`go run ./cmd/demo` serves the dashboard with invented data at <http://127.0.0.1:8090>, without an inverter.
Run `pnpm dev` in `web` next to it to see interface changes at once.

| | Go | Web (`cd web`) |
|---|---|---|
| Install | | `pnpm install` |
| Test | `go test -race ./...` | `pnpm test` |
| Lint | `golangci-lint run` | `pnpm lint` |
| Build | `go build ./...` | `pnpm build` |
| Browser tests | | `pnpm e2e`, after `pnpm build` |

## License

[MIT](LICENSE). Solarino is an independent project, not affiliated with or endorsed by Fronius International GmbH.
Fronius is a trademark of its owner.
