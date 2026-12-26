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

## Phase 3: API and screens (2026-12-26)

17. **The page asks for live data every 15 seconds** instead of using a permanent connection. The inverter is read only that
    often anyway, and this keeps working when a phone wakes up or changes network.
18. **Charts are drawn without a library.** Two small components cover everything needed and keep the page light.
19. **"Today" uses the inverter's own counter while it is producing,** because the stored data can be 30 minutes old. All other
    totals come from stored readings.
20. **Days with less than 98% of their readings are marked incomplete.**
21. **Errors 306 and 307 count as normal.** They mean too little light and occur every morning and evening.
22. **`cmd/demo` serves invented data** for development and browser tests. It never contacts the inverter.
23. **Date fields follow the language of the device,** as browsers decide this. All other dates use the Italian order.

## Phase 4: deployment (2026-12-26)

24. **Not deployed, and the image is not built yet.** Docker was not running on the development computer, and the names of the
    Traefik network and Authentik middleware are unknown. Verified without Docker: the base images exist, the Compose file is
    valid, the Linux programs for x86 and ARM build, and the program and its health check work with the container's settings.
    CI builds and starts the image.
25. **Compose refuses to start without an Authentik middleware name,** so the dashboard cannot be opened to everybody by accident.
26. **The container is locked down:** no root user, read-only file system, no extra privileges, no published port.

## Phase 5: reports (2026-12-26)

27. **A price applies to all production.** Change it in the settings.
28. **Up to 62 days are listed by day, longer periods by month.** The CSV file always has one line per day.
29. **The CSV file uses commas, decimal points and ISO dates.** Excel with Italian settings needs *Data > From Text/CSV* to open it.
30. **Last year is compared only if every one of those days was fully recorded.** Today is left out on both sides. So the first comparison appears in December 2027.
31. **Best and weakest day** leave out today and days with missing readings.
32. **PDF library `codeberg.org/go-pdf/fpdf`** (MIT). Its GitHub copy is archived, but releases continue on Codeberg.

## Phase 6: alerts (2026-12-26)

33. **Five simple rules,** listed in the README. Each problem is reported once when it starts and once when it ends, also after a
    restart. Undelivered notifications are retried every minute.
34. **The limits are first estimates,** because the collector has not run for weeks yet. Review them in about a month, together
    with how the inverter behaves at night. They are constants in `internal/alert/rules.go`.
35. **Daylight is calculated from the date and location,** without a weather service. Without a location, the middle of Italy is
    used, which is accurate enough for these rules. Snow or very dark weather may still cause a "no production" alert.
36. **The two DC inputs are compared with their own past,** not with each other, because they may have different numbers of
    panels. Days covered by an earlier alert of this kind are not used, so a lasting problem does not become normal.
37. **Notifications are optional.** Without Home Assistant, alerts are only listed. Turning it on later does not send old ones.
38. **`test-alert` command added,** so the connection to the phone can be checked without waiting for a fault.
