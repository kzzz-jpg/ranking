CREATE TABLE IF NOT EXISTS admins (
  id            BIGSERIAL PRIMARY KEY,
  username      TEXT UNIQUE NOT NULL,
  password_hash TEXT NOT NULL,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS scoreboards (
  id            BIGSERIAL PRIMARY KEY,
  slug          TEXT UNIQUE NOT NULL,
  title         TEXT NOT NULL,
  category      TEXT,
  year          INT,
  type          TEXT NOT NULL DEFAULT 'cms',
  source_url    TEXT,
  storage_path  TEXT NOT NULL,
  external_url  TEXT,
  status        TEXT NOT NULL DEFAULT 'published',
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS scoreboards_category_idx ON scoreboards (category);
CREATE INDEX IF NOT EXISTS scoreboards_year_idx     ON scoreboards (year DESC);
CREATE INDEX IF NOT EXISTS scoreboards_status_idx   ON scoreboards (status);

CREATE TABLE IF NOT EXISTS sources (
  id               BIGSERIAL PRIMARY KEY,
  type             TEXT NOT NULL,
  url              TEXT,
  dj_api_base      TEXT,
  dj_contest_id    TEXT,
  dj_api_user      TEXT,
  dj_api_secret    TEXT,
  default_title    TEXT,
  default_category TEXT,
  last_fetched_at  TIMESTAMPTZ,
  created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS fetch_jobs (
  id            BIGSERIAL PRIMARY KEY,
  source_id     BIGINT REFERENCES sources(id) ON DELETE SET NULL,
  type          TEXT NOT NULL,
  source_url    TEXT NOT NULL,
  scoreboard_id BIGINT REFERENCES scoreboards(id) ON DELETE SET NULL,
  status        TEXT NOT NULL,
  log           TEXT,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  finished_at   TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS fetch_jobs_status_idx ON fetch_jobs (status);