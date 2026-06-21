// Package query provides the shared read seam for audit event retrieval.
//
// It defines a Filter for parsing and matching query parameters (including
// the required, capped time window) and a streaming Reader over the
// append-only JSON Lines files written by pkg/audit.FileWriter.
//
// Both the export endpoint (GET /v1/events/export) and the query endpoint
// (GET /v1/events, feature #25) reuse this package as the single source of
// truth for filter parsing, validation, and matching.
package query
