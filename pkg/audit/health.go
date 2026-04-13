package audit

import "time"

// HealthStatus reports the current state of the audit writer.
type HealthStatus struct {
	Healthy       bool   `json:"healthy"`
	CurrentFile   string `json:"currentFile"`
	FileSizeBytes int64  `json:"fileSizeBytes"`
	WriterReady   bool   `json:"writerReady"`
}

// BatchResult reports the outcome for a single event within a WriteBatch call.
type BatchResult struct {
	Index     int       `json:"index"`
	ID        string    `json:"id,omitempty"`
	Timestamp time.Time `json:"timestamp,omitempty"`
	Accepted  bool      `json:"accepted"`
	Error     error     `json:"-"`
}
