CREATE INDEX idx_sessions_client_created ON sessions (client_id, created_at DESC, id);
