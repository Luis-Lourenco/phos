// db.go: PostgreSQL schema (schemaSQL), migration and LIBRARIES seeding.
// Every statement is idempotent; see README.md → "Database schema".

package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"time"

	"github.com/lib/pq"
)

const schemaVersion = "2"

const schemaSQL = `
CREATE TABLE IF NOT EXISTS libraries (
  id                SERIAL PRIMARY KEY,
  slug              TEXT NOT NULL UNIQUE,
  name              TEXT NOT NULL,
  kind              TEXT NOT NULL,
  enabled           BOOLEAN NOT NULL DEFAULT TRUE,
  schedule          TEXT NOT NULL DEFAULT 'off',
  interval_hours    INT NOT NULL DEFAULT 24,
  daily_hour        INT NOT NULL DEFAULT 3,
  users             TEXT[] NOT NULL DEFAULT '{}',
  last_scan_id      BIGINT NOT NULL DEFAULT 0,
  last_scan_at      TIMESTAMPTZ,
  last_scan_started TIMESTAMPTZ,
  created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS library_paths (
  id         BIGSERIAL PRIMARY KEY,
  library_id INT NOT NULL REFERENCES libraries(id) ON DELETE CASCADE,
  path       TEXT NOT NULL,
  position   INT NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS folders (
  id             BIGSERIAL PRIMARY KEY,
  library_id     INT NOT NULL REFERENCES libraries(id) ON DELETE CASCADE,
  path_id        BIGINT NOT NULL DEFAULT 0,
  parent_id      BIGINT REFERENCES folders(id) ON DELETE CASCADE,
  rel_path       TEXT NOT NULL,
  name           TEXT NOT NULL,
  sort_name      TEXT COLLATE "C" NOT NULL,
  title          TEXT NOT NULL DEFAULT '',
  year           INT,
  location       TEXT NOT NULL DEFAULT '',
  tags           TEXT[] NOT NULL DEFAULT '{}',
  description    TEXT NOT NULL DEFAULT '',
  cover_override TEXT NOT NULL DEFAULT '',
  cover_media_id BIGINT,
  direct_count   INT NOT NULL DEFAULT 0,
  total_count    INT NOT NULL DEFAULT 0,
  seen_scan      BIGINT NOT NULL DEFAULT 0,
  UNIQUE (library_id, path_id, rel_path)
);
CREATE INDEX IF NOT EXISTS folders_parent ON folders(parent_id, sort_name);
ALTER TABLE folders ADD COLUMN IF NOT EXISTS total_photos INT NOT NULL DEFAULT 0;
ALTER TABLE folders ADD COLUMN IF NOT EXISTS total_videos INT NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS media (
  id          BIGSERIAL PRIMARY KEY,
  library_id  INT NOT NULL REFERENCES libraries(id) ON DELETE CASCADE,
  path_id     BIGINT NOT NULL,
  folder_id   BIGINT NOT NULL REFERENCES folders(id) ON DELETE CASCADE,
  rel_path    TEXT NOT NULL,
  name        TEXT NOT NULL,
  sort_name   TEXT COLLATE "C" NOT NULL,
  kind        TEXT NOT NULL,
  quality     TEXT NOT NULL DEFAULT '',
  width       INT NOT NULL DEFAULT 0,
  height      INT NOT NULL DEFAULT 0,
  duration    DOUBLE PRECISION NOT NULL DEFAULT 0,
  vcodec      TEXT NOT NULL DEFAULT '',
  acodec      TEXT NOT NULL DEFAULT '',
  bitrate     BIGINT NOT NULL DEFAULT 0,
  size        BIGINT NOT NULL DEFAULT 0,
  mtime       BIGINT NOT NULL DEFAULT 0,
  probed      BOOLEAN NOT NULL DEFAULT FALSE,
  thumb_state SMALLINT NOT NULL DEFAULT 0,
  seen_scan   BIGINT NOT NULL DEFAULT 0,
  UNIQUE (library_id, path_id, rel_path)
);
CREATE INDEX IF NOT EXISTS media_folder_sort ON media(folder_id, sort_name);
CREATE INDEX IF NOT EXISTS media_folder_kind ON media(folder_id, kind, quality, sort_name);
CREATE INDEX IF NOT EXISTS media_lib_kind ON media(library_id, kind, quality, sort_name);
CREATE INDEX IF NOT EXISTS media_pending_probe ON media(library_id, id) WHERE probed = FALSE AND kind = 'video';
CREATE INDEX IF NOT EXISTS media_pending_thumb ON media(library_id, id) WHERE thumb_state = 0;

CREATE TABLE IF NOT EXISTS favorites (
  user_name  TEXT NOT NULL,
  media_id   BIGINT NOT NULL REFERENCES media(id) ON DELETE CASCADE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (user_name, media_id)
);

CREATE TABLE IF NOT EXISTS playlists (
  id         BIGSERIAL PRIMARY KEY,
  name       TEXT NOT NULL,
  created_by TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS playlist_items (
  playlist_id BIGINT NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,
  media_id    BIGINT NOT NULL REFERENCES media(id) ON DELETE CASCADE,
  position    INT NOT NULL,
  PRIMARY KEY (playlist_id, media_id)
);
CREATE INDEX IF NOT EXISTS playlist_items_pos ON playlist_items(playlist_id, position);

CREATE TABLE IF NOT EXISTS users (
  id         BIGSERIAL PRIMARY KEY,
  name       TEXT NOT NULL,
  pass_hash  TEXT NOT NULL,
  role       TEXT NOT NULL DEFAULT 'user',
  all_libs   BOOLEAN NOT NULL DEFAULT TRUE,
  libs       TEXT[] NOT NULL DEFAULT '{}',
  disabled   BOOLEAN NOT NULL DEFAULT FALSE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  last_seen  TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS users_name_lower ON users (lower(name));

-- Per-user preferences (also for .env admins), keyed by lower-case user name.
CREATE TABLE IF NOT EXISTS user_prefs (
  user_key   TEXT PRIMARY KEY,
  lang       TEXT NOT NULL DEFAULT '',
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS pin_hash TEXT NOT NULL DEFAULT '';
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS pin_len INT NOT NULL DEFAULT 0;
ALTER TABLE user_prefs ADD COLUMN IF NOT EXISTS lock_minutes INT NOT NULL DEFAULT 5;

CREATE TABLE IF NOT EXISTS collections (
  id         BIGSERIAL PRIMARY KEY,
  name       TEXT NOT NULL,
  created_by TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS collection_items (
  collection_id BIGINT NOT NULL REFERENCES collections(id) ON DELETE CASCADE,
  folder_id     BIGINT NOT NULL REFERENCES folders(id) ON DELETE CASCADE,
  position      INT NOT NULL,
  PRIMARY KEY (collection_id, folder_id)
);
CREATE INDEX IF NOT EXISTS collection_items_pos ON collection_items(collection_id, position);

-- Tools: a task is one plugin run on a library or album; task_actions are its proposed changes.
CREATE TABLE IF NOT EXISTS tasks (
  id           BIGSERIAL PRIMARY KEY,
  plugin       TEXT NOT NULL,
  library_id   INT NOT NULL REFERENCES libraries(id) ON DELETE CASCADE,
  folder_id    BIGINT REFERENCES folders(id) ON DELETE SET NULL,
  params       JSONB NOT NULL DEFAULT '{}',
  state        TEXT NOT NULL,
  message      TEXT NOT NULL DEFAULT '',
  total        INT NOT NULL DEFAULT 0,
  done         INT NOT NULL DEFAULT 0,
  failed       INT NOT NULL DEFAULT 0,
  bytes_before BIGINT NOT NULL DEFAULT 0,
  bytes_after  BIGINT NOT NULL DEFAULT 0,
  created_by   TEXT NOT NULL,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  started_at   TIMESTAMPTZ,
  finished_at  TIMESTAMPTZ
);
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS auto_run BOOLEAN NOT NULL DEFAULT FALSE;
CREATE TABLE IF NOT EXISTS task_actions (
  id          BIGSERIAL PRIMARY KEY,
  task_id     BIGINT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
  seq         INT NOT NULL,
  kind        TEXT NOT NULL,
  media_id    BIGINT,
  folder_id   BIGINT,
  before      TEXT NOT NULL DEFAULT '',
  after       TEXT NOT NULL DEFAULT '',
  params      JSONB NOT NULL DEFAULT '{}',
  state       TEXT NOT NULL DEFAULT 'pending',
  error       TEXT NOT NULL DEFAULT '',
  size_before BIGINT NOT NULL DEFAULT 0,
  size_after  BIGINT NOT NULL DEFAULT 0,
  undo        JSONB,
  done_at     TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS task_actions_task ON task_actions(task_id, seq);
CREATE INDEX IF NOT EXISTS task_actions_state ON task_actions(task_id, state);

CREATE TABLE IF NOT EXISTS trash (
  id            BIGSERIAL PRIMARY KEY,
  library_id    INT REFERENCES libraries(id) ON DELETE SET NULL,
  library_name  TEXT NOT NULL DEFAULT '',
  root          TEXT NOT NULL,
  orig_rel_path TEXT NOT NULL,
  trash_token   TEXT NOT NULL,
  name          TEXT NOT NULL,
  kind          TEXT NOT NULL,
  size          BIGINT NOT NULL DEFAULT 0,
  deleted_by    TEXT NOT NULL,
  deleted_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE trash ADD COLUMN IF NOT EXISTS items INT NOT NULL DEFAULT 0;

-- Picture measures of videos (Low-quality video finder), kept while the file is unchanged.
CREATE TABLE IF NOT EXISTS video_checks (
  media_id   BIGINT PRIMARY KEY REFERENCES media(id) ON DELETE CASCADE,
  size       BIGINT NOT NULL,
  mtime      BIGINT NOT NULL,
  version    INT NOT NULL,
  result     JSONB NOT NULL,
  checked_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
`

func openDB(ctx context.Context, url string) (*sql.DB, error) {
	db, err := sql.Open("postgres", url)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(10)
	db.SetConnMaxIdleTime(5 * time.Minute)

	var lastErr error
	for i := 0; i < 60; i++ {
		c, cancel := context.WithTimeout(ctx, 3*time.Second)
		lastErr = db.PingContext(c)
		cancel()
		if lastErr == nil {
			break
		}
		log.Printf("waiting for database: %v", lastErr)
		time.Sleep(2 * time.Second)
	}
	if lastErr != nil {
		return nil, fmt.Errorf("database not reachable: %w", lastErr)
	}
	if err := migrate(ctx, db); err != nil {
		return nil, err
	}
	return db, nil
}

func migrate(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`); err != nil {
		return err
	}
	var v string
	db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key='schema_version'`).Scan(&v)
	if v != schemaVersion {
		var hasOld bool
		db.QueryRowContext(ctx, `SELECT to_regclass('public.media') IS NOT NULL`).Scan(&hasOld)
		if hasOld {
			// Beta schema change: the index is only a cache of the disk, so rebuild it.
			log.Printf("upgrading database schema to v%s: index will be rebuilt by the next scan", schemaVersion)
			if _, err := db.ExecContext(ctx, `DROP TABLE IF EXISTS playlist_items, playlists, favorites, trash, media, folders, library_paths, libraries CASCADE`); err != nil {
				return err
			}
		}
	}
	if _, err := db.ExecContext(ctx, schemaSQL); err != nil {
		return fmt.Errorf("schema: %w", err)
	}
	_, err := db.ExecContext(ctx, `INSERT INTO meta (key, value) VALUES ('schema_version', $1) ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, schemaVersion)
	return err
}

// seedLibraries adds LIBRARIES from .env when the database has no libraries yet.
func seedLibraries(ctx context.Context, db *sql.DB, seeds []SeedLibrary) error {
	var n int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM libraries`).Scan(&n); err != nil {
		return err
	}
	if n > 0 || len(seeds) == 0 {
		return nil
	}
	for _, s := range seeds {
		var id int
		if err := db.QueryRowContext(ctx, `INSERT INTO libraries (slug, name, kind) VALUES ($1,$2,$3) ON CONFLICT (slug) DO NOTHING RETURNING id`,
			s.Slug, s.Name, s.Kind).Scan(&id); err != nil {
			continue
		}
		for i, p := range s.Paths {
			db.ExecContext(ctx, `INSERT INTO library_paths (library_id, path, position) VALUES ($1,$2,$3)`, id, p, i)
		}
		log.Printf("library %q added from LIBRARIES in .env", s.Name)
	}
	return nil
}

var _ = pq.Array
