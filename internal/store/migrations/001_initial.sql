-- Times are Unix seconds in UTC. Days are local calendar dates, as YYYY-MM-DD.

CREATE TABLE readings (
    time             INTEGER PRIMARY KEY,
    interval_seconds REAL,
    energy_wh        REAL,
    power_w          REAL,
    dc1_voltage_v    REAL,
    dc1_current_a    REAL,
    dc2_voltage_v    REAL,
    dc2_current_a    REAL,
    ac_voltage_v     REAL,
    ac_current_a     REAL,
    temperature_c    REAL
) STRICT;

CREATE TABLE inverter_events (
    time        INTEGER NOT NULL,
    kind        TEXT    NOT NULL CHECK (kind IN ('error', 'event')),
    code        INTEGER NOT NULL,
    description TEXT    NOT NULL,
    details     TEXT,
    PRIMARY KEY (time, kind, code)
) STRICT, WITHOUT ROWID;

CREATE TABLE daily_peaks (
    day              TEXT PRIMARY KEY,
    max_power_w      REAL,
    max_ac_voltage_v REAL,
    max_dc_voltage_v REAL
) STRICT;

-- Which days have been downloaded from the inverter's archive.
CREATE TABLE collection_days (
    day                TEXT    PRIMARY KEY,
    first_attempted_at INTEGER NOT NULL,
    attempted_at       INTEGER NOT NULL,
    complete           INTEGER NOT NULL CHECK (complete IN (0, 1))
) STRICT;

-- One row each time the inverter's answer to live requests changes.
CREATE TABLE status_changes (
    id          INTEGER PRIMARY KEY,
    time        INTEGER NOT NULL,
    state       TEXT    NOT NULL CHECK (state IN ('online', 'device_error', 'unreachable')),
    status_code INTEGER,
    error_code  INTEGER,
    api_code    INTEGER
) STRICT;
