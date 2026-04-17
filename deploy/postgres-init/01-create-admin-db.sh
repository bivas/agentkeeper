#!/usr/bin/env bash
# Postgres initdb hook (T207, F5-extension-2): seed the
# agentkeeper_admin database alongside the agentkeeper_session
# database that POSTGRES_DB already created on first boot.
#
# The postgres:16 image runs any *.sh / *.sql file under
# /docker-entrypoint-initdb.d/ exactly once, before accepting
# client connections (see
# https://hub.docker.com/_/postgres — "Initialization scripts").
# Using this hook keeps the quickstart's docker-compose topology
# a single atomic `docker compose up` without requiring a
# follow-up `docker exec` step, while still giving session-manager
# and client-admin their own logical databases so their
# independent schema_migrations tables never collide.
#
# Cross-reference: specs/008-openbao-provider/quickstart.md §7
# (docker-compose, postgres service) and §0(a) (native-flow
# equivalent via `docker exec ... createdb`).
set -euo pipefail

psql -v ON_ERROR_STOP=1 \
    --username "${POSTGRES_USER}" \
    --dbname "${POSTGRES_DB}" <<-EOSQL
    CREATE DATABASE agentkeeper_admin OWNER ${POSTGRES_USER};
EOSQL
