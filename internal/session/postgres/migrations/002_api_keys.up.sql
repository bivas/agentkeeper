CREATE TABLE api_keys (
    id                UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    client_id         UUID        NOT NULL,
    key_hash          TEXT        NOT NULL UNIQUE,
    key_prefix        TEXT        NOT NULL,
    status            TEXT        NOT NULL DEFAULT 'active'
                      CHECK (status IN ('active', 'revoked')),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at        TIMESTAMPTZ,
    revoked_at        TIMESTAMPTZ,
    last_validated_at TIMESTAMPTZ
);

CREATE INDEX idx_api_keys_client_id ON api_keys (client_id)
    WHERE status = 'active';
CREATE INDEX idx_api_keys_key_hash ON api_keys (key_hash);
