# Decisions

Decisions made during implementation without asking, newest phase last. Each can be changed.

## Phase 2: storage and collector (2026-12-26)

1. **Hostname instead of IP.** The collector accepts a name such as `http://inverter.example.lan`. A proxy failure (one 502 seen)
   only delays data, because gaps are refilled. Change `INVERTER_URL` once the inverter has a fixed IP.
2. **No household details in the repository.** Addresses, dates and prices in examples and tests are invented.
3. **Two-minute wait at every start.** The plan was to save the time of the last archive request. Waiting is simpler and also
   safe if the program crashes in the middle of a request. The cost is that history starts updating two minutes later.
4. **Today first, then the missing day that waited longest.** The current day is downloaded every 30 minutes. Missing days fill the time between.
5. **When a day is finished.** A day is final if downloaded at least 15 minutes after midnight. A day without any readings is
   retried for 7 days after the first try, then accepted as empty.
6. **Failed days wait 30 minutes** and then queue behind days not tried yet, so broken days cannot block the others.
7. **Readings outside their day are dropped,** with a warning in the log. The inverter has known time errors when the clock
   changes, and such readings could overwrite the neighbouring day.
8. **Daily peaks are read only while producing, and the latest value wins.** The inverter may still report yesterday's peaks at dawn.
9. **Status history.** Every change in how the inverter answers is stored in `status_changes`. This gives the overnight
   record needed for the "lost contact" alert.
10. **SQLite driver `modernc.org/sqlite`.** It needs no C compiler, which keeps the container small and simple to build.
    Upgrades are plain SQL files, without a migration library.
11. **No tables yet for prices and alerts.** They are added in phases 5 and 6, together with the code that uses them.
12. **Backups** are written once per calendar day. Only files named `fronius-YYYY-MM-DD.db` are ever removed.
13. **Each finished phase is committed** to `main` locally. Nothing is pushed.
14. **Go 1.27.5 or newer is required.** Go 1.27.4 has four known flaws in code this program uses. With 1.27.4 installed, Go
    downloads the newer version by itself.
15. **CI checks for known vulnerabilities** with `govulncheck`.
16. **Status flipping at dusk is stored as it is.** On 2026-12-26 the inverter alternated between status 2 and status 3 with
    error 306 about every 30 seconds. This adds a few small rows per minute, which is acceptable while we learn how nights look.
    Phase 6 must judge status over time, not from a single answer, and may then store less.
