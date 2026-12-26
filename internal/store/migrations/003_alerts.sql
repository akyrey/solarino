-- Problems the program noticed. A problem is open until closed_at is set.
CREATE TABLE alerts (
    id         INTEGER PRIMARY KEY,
    rule       TEXT    NOT NULL,
    message    TEXT    NOT NULL,
    opened_at  INTEGER NOT NULL,
    closed_at  INTEGER,
    open_sent  INTEGER NOT NULL DEFAULT 0 CHECK (open_sent IN (0, 1)),
    close_sent INTEGER NOT NULL DEFAULT 0 CHECK (close_sent IN (0, 1))
) STRICT;

CREATE UNIQUE INDEX one_open_alert_per_rule ON alerts (rule) WHERE closed_at IS NULL;
