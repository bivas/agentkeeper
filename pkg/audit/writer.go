package audit

import (
	"context"
	"os"
	"sync"

	"go.uber.org/zap"
)

// FileWriter implements the Auditor interface using append-only JSON Lines files.
type FileWriter struct {
	mu       sync.Mutex
	cfg      Config
	logger   *zap.Logger
	file     *os.File
	fileSize int64
	fileDate string
	fileSeq  int
	healthy  bool
	closed   bool
}

var _ Auditor = (*FileWriter)(nil)

func (fw *FileWriter) Write(_ context.Context, _ Event) (string, error) {
	return "", nil
}

func (fw *FileWriter) WriteBatch(_ context.Context, _ []Event) ([]BatchResult, error) {
	return nil, nil
}

func (fw *FileWriter) Close(_ context.Context) error {
	return nil
}

func (fw *FileWriter) Health() HealthStatus {
	return HealthStatus{}
}
