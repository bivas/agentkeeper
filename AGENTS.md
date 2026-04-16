# Spec Kit Context

This project is bootstrapped with Spec Kit v0.6.1. Use the installed `speckit-*` skills from the repository root.

## Active Technologies
- Go 1.26+ (per go.mod; latest stable per constitution) + existing repo deps (viper, zap, OTel SDK, testify, Testcontainers-go, google/uuid) + Go stdlib `crypto/aes`, `crypto/cipher`, `crypto/rand`, `encoding/base64`, `os`, `path/filepath`, `sync` — no new external dependencies (004-secret-provider)
- Local filesystem — secret files under a configurable base directory on PVC-backed volumes (004-secret-provider)
- Go 1.26+ (per go.mod; latest stable per constitution) + chi (HTTP router), cobra (CLI), viper (config), zap (logging), OpenTelemetry SDK (metrics/traces), testify (assertions), Testcontainers-go (system tests), google/uuid (IDs), pgx/v5 + pgxpool (PostgreSQL), golang-migrate/v4 (migrations), pkg/audit (audit emission), golang.org/x/crypto (bcrypt — existing, not used for API keys), mcp-go (MCP server) (007-caller-identity)
- PostgreSQL 16+ — new `api_keys` table in session-manager's database (007-caller-identity)
- Go 1.26+ (per go.mod) + existing (chi, viper, zap, OTel SDK, testify, Testcontainers-go, google/uuid) + new: `github.com/openbao/openbao/api/v2`, `github.com/golang-jwt/jwt/v5` (008-openbao-provider)
- OpenBao KV v2/v1 (external, network-accessed) (008-openbao-provider)

## Recent Changes
- 004-secret-provider: Added Go 1.26+ (per go.mod; latest stable per constitution) + existing repo deps (viper, zap, OTel SDK, testify, Testcontainers-go, google/uuid) + Go stdlib `crypto/aes`, `crypto/cipher`, `crypto/rand`, `encoding/base64`, `os`, `path/filepath`, `sync` — no new external dependencies
