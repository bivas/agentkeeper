// Package export provides format selection and streaming encoders for audit
// event export.
//
// Supported formats are CSV (flattened tabular, FR-126 columns) and JSONL
// (lossless line-delimited, byte-for-byte with on-disk records). Encoders
// write incrementally to an io.Writer and are driven by the export HTTP
// handler; the full result set is never buffered in memory.
package export
