# Fronius dashboard

Dashboard and reports for a Fronius Primo 6.0-1. See [docs/plan.md](docs/plan.md) for the design and progress,
and [docs/decisions.md](docs/decisions.md) for decisions made along the way.

## Check the inverter connection

```sh
INVERTER_URL=http://<inverter-ip> go run ./cmd/probe -day 2026-12-25
```

Prints the live values and one archived day. Wait two minutes between runs: the inverter allows
one archive request every 120 seconds, and the program can only enforce that within a single run.

## Collect data

```sh
INVERTER_URL=http://<inverter-ip> START_DATE=2026-12-01 go run ./cmd/dashboard
```

Downloads every day since the start date, then keeps the database up to date. The first archive data
arrives after two minutes, and each missing day takes two more. All settings are listed in
[.env.example](.env.example). They are read from the environment: the program does not load `.env` itself.

Run only one collector or probe at a time, because the inverter's rate limits apply to all of them together.

## Development

| | Go | Web (`cd web`) |
|---|---|---|
| Install | | `pnpm install` |
| Test | `go test -race ./...` | `pnpm test` |
| Lint | `golangci-lint run` | `pnpm lint` |
| Build | `go build ./...` | `pnpm build` |
