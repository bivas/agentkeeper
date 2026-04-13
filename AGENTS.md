# Spec Kit Context

This project is bootstrapped with Spec Kit v0.6.1. Use the installed `speckit-*` skills from the repository root.

## Active Technologies
- Go 1.26+ (per go.mod; latest stable per constitution) + chi (HTTP router), viper (config), zap (logging), OpenTelemetry SDK (metrics/traces), testify (assertions), Testcontainers-go (system tests), google/uuid (IDs), pgx/v5 + pgxpool (PostgreSQL), golang-migrate/v4 (migrations), pkg/audit (audit emission) (002-client-admin)
- PostgreSQL 16+ with 4 tables (clients, roles, client_roles, path_rules) (002-client-admin)

## Recent Changes
- 002-client-admin: Added Go 1.26+ (per go.mod; latest stable per constitution) + chi (HTTP router), viper (config), zap (logging), OpenTelemetry SDK (metrics/traces), testify (assertions), Testcontainers-go (system tests), google/uuid (IDs), pgx/v5 + pgxpool (PostgreSQL), golang-migrate/v4 (migrations), pkg/audit (audit emission)
