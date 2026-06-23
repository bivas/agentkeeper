// Package audit is the downstream seam for client-auditor fan-out from the
// dashboard-api BFF. It holds the AuditBackend interface and its HTTP adapter.
//
// Exact package paths under internal/dashboard must be reconciled with
// foundation #30 (022-bff-meta-identity) when branches converge.
package audit
