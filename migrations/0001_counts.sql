-- One row per day, kind and country. Nothing else is stored.
CREATE TABLE IF NOT EXISTS counts (
  day     TEXT    NOT NULL,
  kind    TEXT    NOT NULL,
  country TEXT    NOT NULL,
  n       INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (day, kind, country)
);
