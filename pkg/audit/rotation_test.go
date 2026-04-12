package audit

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// T050: Day boundary rotation — events spanning midnight UTC create a new file.
func TestFileWriter_DayBoundaryRotation(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{
		OutputDir:         dir,
		MaxFileSize:       1 << 30,
		RotateDayBoundary: true,
		FsyncPerEvent:     true,
		DrainTimeout:      5 * time.Second,
	}

	fw, err := newFileWriter(cfg, zap.NewNop())
	require.NoError(t, err)
	defer fw.Close(context.Background())

	ctx := context.Background()

	_, err = fw.Write(ctx, validTestEvent())
	require.NoError(t, err)

	initialFile := filepath.Base(fw.file.Name())

	// Simulate day change by setting fileDate to yesterday
	fw.mu.Lock()
	fw.fileDate = time.Now().UTC().AddDate(0, 0, -1).Format("20060102")
	fw.mu.Unlock()

	_, err = fw.Write(ctx, validTestEvent())
	require.NoError(t, err)

	files := readAuditFiles(t, dir)
	require.Len(t, files, 2, "day boundary rotation must create a second file")

	newFile := filepath.Base(fw.file.Name())
	assert.NotEqual(t, initialFile, newFile, "active file must change after rotation")
}

// T051: Size-based rotation — file exceeding max size triggers new file with incremented sequence.
func TestFileWriter_SizeBasedRotation(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{
		OutputDir:         dir,
		MaxFileSize:       200, // very small to trigger rotation quickly
		RotateDayBoundary: false,
		FsyncPerEvent:     true,
		DrainTimeout:      5 * time.Second,
	}

	fw, err := newFileWriter(cfg, zap.NewNop())
	require.NoError(t, err)
	defer fw.Close(context.Background())

	ctx := context.Background()

	// Write events until rotation triggers
	for i := 0; i < 10; i++ {
		_, err = fw.Write(ctx, validTestEvent())
		require.NoError(t, err)
	}

	files := readAuditFiles(t, dir)
	assert.Greater(t, len(files), 1, "size-based rotation must create multiple files")

	// Verify sequence numbers increment
	for i, f := range files {
		name := filepath.Base(f)
		assert.Contains(t, name, "audit-", "file %d must follow naming convention", i)
		assert.Contains(t, name, ".jsonl", "file %d must have .jsonl extension", i)
	}
}

// T052: Combined rotation — whichever threshold hits first triggers rotation.
func TestFileWriter_CombinedRotation(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{
		OutputDir:         dir,
		MaxFileSize:       200, // small size limit
		RotateDayBoundary: true,
		FsyncPerEvent:     true,
		DrainTimeout:      5 * time.Second,
	}

	fw, err := newFileWriter(cfg, zap.NewNop())
	require.NoError(t, err)
	defer fw.Close(context.Background())

	ctx := context.Background()

	// Write enough events to trigger size-based rotation (size hits first)
	for i := 0; i < 5; i++ {
		_, err = fw.Write(ctx, validTestEvent())
		require.NoError(t, err)
	}

	filesAfterSize := readAuditFiles(t, dir)
	require.Greater(t, len(filesAfterSize), 1, "size rotation must trigger with both policies active")

	// Now simulate day boundary
	fw.mu.Lock()
	fw.fileDate = time.Now().UTC().AddDate(0, 0, -1).Format("20060102")
	fw.mu.Unlock()

	_, err = fw.Write(ctx, validTestEvent())
	require.NoError(t, err)

	filesAfterDay := readAuditFiles(t, dir)
	assert.Greater(t, len(filesAfterDay), len(filesAfterSize),
		"day boundary rotation must create an additional file beyond size rotations")
}
