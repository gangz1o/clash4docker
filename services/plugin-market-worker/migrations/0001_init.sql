CREATE TABLE IF NOT EXISTS plugin_stats (
  plugin_key TEXT PRIMARY KEY,
  repo TEXT NOT NULL,
  plugin_id TEXT NOT NULL,
  downloads INTEGER NOT NULL DEFAULT 0,
  last_version TEXT NOT NULL DEFAULT '',
  updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_plugin_stats_downloads
  ON plugin_stats (downloads DESC);
