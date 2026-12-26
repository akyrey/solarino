-- What a produced kWh earns, from a local date (YYYY-MM-DD) until the next entry.
CREATE TABLE tariffs (
    valid_from  TEXT    PRIMARY KEY,
    micro_euros INTEGER NOT NULL CHECK (micro_euros > 0)
) STRICT;
