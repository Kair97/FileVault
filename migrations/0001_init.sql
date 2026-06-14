-- ─── FileVault initial schema ────────────────────────────────────────────
-- Applied automatically on first Postgres startup (mounted into
-- /docker-entrypoint-initdb.d) and re-runnable via `make migrate`.

BEGIN;

CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- ── users ────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS users (
    id            UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    email         TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    name          TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_users_email ON users (email);

-- ── teams ────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS teams (
    id         UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name       TEXT NOT NULL,
    owner_id   UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_teams_owner ON teams (owner_id);

-- ── team_members ─────────────────────────────────────────────────────────
DO $$ BEGIN
    CREATE TYPE team_role AS ENUM ('viewer', 'editor', 'admin');
EXCEPTION WHEN duplicate_object THEN NULL; END $$;

CREATE TABLE IF NOT EXISTS team_members (
    team_id  UUID NOT NULL REFERENCES teams (id) ON DELETE CASCADE,
    user_id  UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role     team_role NOT NULL DEFAULT 'viewer',
    added_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (team_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_team_members_user ON team_members (user_id);

-- ── files ────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS files (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name        TEXT NOT NULL,
    owner_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    team_id     UUID REFERENCES teams (id) ON DELETE SET NULL,
    sha256_hash TEXT NOT NULL,
    size        BIGINT NOT NULL DEFAULT 0,
    mime_type   TEXT NOT NULL DEFAULT 'application/octet-stream',
    -- optimistic-lock holder; NULL when the file is unlocked
    locked_by   UUID REFERENCES users (id) ON DELETE SET NULL,
    locked_at   TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_files_owner ON files (owner_id);
CREATE INDEX IF NOT EXISTS idx_files_team ON files (team_id);
CREATE INDEX IF NOT EXISTS idx_files_hash ON files (sha256_hash);

-- ── file_versions ────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS file_versions (
    id             UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    file_id        UUID NOT NULL REFERENCES files (id) ON DELETE CASCADE,
    version_number INT NOT NULL,
    sha256_hash    TEXT NOT NULL,
    size           BIGINT NOT NULL DEFAULT 0,
    storage_path   TEXT NOT NULL,
    uploader_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    message        TEXT NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (file_id, version_number)
);
CREATE INDEX IF NOT EXISTS idx_versions_file ON file_versions (file_id);

-- ── permissions ──────────────────────────────────────────────────────────
DO $$ BEGIN
    CREATE TYPE perm_level AS ENUM ('read', 'write', 'admin');
EXCEPTION WHEN duplicate_object THEN NULL; END $$;

CREATE TABLE IF NOT EXISTS permissions (
    id      UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    file_id UUID NOT NULL REFERENCES files (id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    level   perm_level NOT NULL DEFAULT 'read',
    UNIQUE (file_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_permissions_user ON permissions (user_id);

-- ── audit_logs ───────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS audit_logs (
    id            UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id       UUID REFERENCES users (id) ON DELETE SET NULL,
    action        TEXT NOT NULL,
    resource_type TEXT NOT NULL,
    resource_id   TEXT NOT NULL DEFAULT '',
    metadata      JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_audit_user ON audit_logs (user_id);
CREATE INDEX IF NOT EXISTS idx_audit_resource ON audit_logs (resource_type, resource_id);
CREATE INDEX IF NOT EXISTS idx_audit_created ON audit_logs (created_at DESC);

COMMIT;
