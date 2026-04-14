-- 001_initial.up.sql: Create client-admin service schema and seed roles.
-- gen_random_uuid() is a core PostgreSQL function since PG13. No pgcrypto extension is required for PG18+.

CREATE TABLE clients (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    display_name TEXT        NOT NULL,
    status       TEXT        NOT NULL DEFAULT 'active'
                 CHECK (status IN ('active', 'suspended', 'deleted')),
    metadata     JSONB,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at   TIMESTAMPTZ
);

CREATE UNIQUE INDEX idx_clients_display_name_active
    ON clients (display_name) WHERE status != 'deleted';

CREATE TABLE roles (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name       TEXT        NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO roles (name) VALUES ('reader'), ('writer'), ('admin');

CREATE TABLE client_roles (
    client_id   UUID        NOT NULL REFERENCES clients(id),
    role_id     UUID        NOT NULL REFERENCES roles(id),
    assigned_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    assigned_by TEXT        NOT NULL,
    PRIMARY KEY (client_id, role_id)
);

CREATE TABLE path_rules (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    client_id    UUID        NOT NULL REFERENCES clients(id),
    pattern      TEXT        NOT NULL,
    pattern_type TEXT        NOT NULL CHECK (pattern_type IN ('exact', 'prefix_wildcard')),
    effect       TEXT        NOT NULL DEFAULT 'allow' CHECK (effect = 'allow'),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by   TEXT        NOT NULL,
    UNIQUE (client_id, pattern)
);

CREATE INDEX idx_path_rules_client_id ON path_rules (client_id);
