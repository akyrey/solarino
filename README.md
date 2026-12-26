# Fronius dashboard

Dashboard and reports for a Fronius Primo 6.0-1. See [docs/plan.md](docs/plan.md) for the design and progress.

## Check the inverter connection

```sh
INVERTER_URL=http://<inverter-ip> go run ./cmd/probe -day 2026-12-25
```

Prints the live values and one archived day. Wait two minutes between runs: the inverter allows
one archive request every 120 seconds, and the program can only enforce that within a single run.

## Development

| | Go | Web (`cd web`) |
|---|---|---|
| Install | | `pnpm install` |
| Test | `go test -race ./...` | `pnpm test` |
| Lint | `golangci-lint run` | `pnpm lint` |
| Build | `go build ./...` | `pnpm build` |
