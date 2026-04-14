# Spec Kit Context

This project is bootstrapped with Spec Kit v0.6.1. Use the installed `speckit-*` skills from the repository root.

## Active Technologies
- Go 1.26+ (per go.mod; latest stable per constitution) + existing repo deps (viper, zap, OTel SDK, testify, Testcontainers-go, google/uuid) + Go stdlib `crypto/aes`, `crypto/cipher`, `crypto/rand`, `encoding/base64`, `os`, `path/filepath`, `sync` — no new external dependencies (004-secret-provider)
- Local filesystem — secret files under a configurable base directory on PVC-backed volumes (004-secret-provider)

## Recent Changes
- 004-secret-provider: Added Go 1.26+ (per go.mod; latest stable per constitution) + existing repo deps (viper, zap, OTel SDK, testify, Testcontainers-go, google/uuid) + Go stdlib `crypto/aes`, `crypto/cipher`, `crypto/rand`, `encoding/base64`, `os`, `path/filepath`, `sync` — no new external dependencies
