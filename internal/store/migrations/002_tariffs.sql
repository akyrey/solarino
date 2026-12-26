-- What a produced kWh earns, from a local date (YYYY-MM-DD) until the next entry.
CREATE TABLE tariffs (
    valid_from  TEXT    PRIMARY KEY,
    micro_euros INTEGER NOT NULL CHECK (micro_euros > 0)
) STRICT;

-- The price agreed when the dashboard was built. It can be changed in the settings.
INSERT INTO tariffs (valid_from, micro_euros) VALUES ('2026-12-01', 250000);
