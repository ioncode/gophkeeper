CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    login VARCHAR(255) NOT NULL UNIQUE,
    auth_hash TEXT NOT NULL,
    kdf_salt BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE vault_items (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    item_type SMALLINT NOT NULL,
    title_encrypted BYTEA NOT NULL,
    payload_encrypted BYTEA,
    meta_encrypted BYTEA,
    version BIGINT NOT NULL DEFAULT 1,
    is_deleted BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_vault_items_user_version ON vault_items (user_id, version);

CREATE TABLE vault_blobs (
    item_id UUID PRIMARY KEY REFERENCES vault_items(id) ON DELETE CASCADE,
    checksum_sha256 BYTEA NOT NULL,
    size_bytes BIGINT NOT NULL,
    data BYTEA NOT NULL
);
