package audit

import (
	"context"
	"path/filepath"
	"sync/atomic"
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
	defer func() { _ = fw.Close(context.Background()) }()

	ctx := context.Background()
	today := time.Now().UTC()
	tomorrow := today.AddDate(0, 0, 1)

	var clock atomic.Value
	clock.Store(today)
	fw.nowFunc = func() time.Time { return clock.Load().(time.Time) }

	_, err = fw.Write(ctx, validTestEvent())
	require.NoError(t, err)

	initialFile := filepath.Base(fw.file.Name())
	assert.Contains(t, initialFile, today.Format("20060102"))

	// Advance clock to next day
	clock.Store(tomorrow)

	_, err = fw.Write(ctx, validTestEvent())
	require.NoError(t, err)

	files := readAuditFiles(t, dir)
	require.Len(t, files, 2, "day boundary rotation must create a second file")

	newFile := filepath.Base(fw.file.Name())
	assert.NotEqual(t, initialFile, newFile, "active file must change after rotation")
	assert.Contains(t, newFile, tomorrow.Format("20060102"), "new file must have tomorrow's date")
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
	defer func() { _ = fw.Close(context.Background()) }()

	ctx := context.Background()

	for i := 0; i < 10; i++ {
		_, err = fw.Write(ctx, validTestEvent())
		require.NoError(t, err)
	}

	files := readAuditFiles(t, dir)
	assert.Greater(t, len(files), 1, "size-based rotation must create multiple files")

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

	today := time.Now().UTC()
	tomorrow := today.AddDate(0, 0, 1)

	var clock atomic.Value
	clock.Store(today)

	fw, err := newFileWriter(cfg, zap.NewNop())
	require.NoError(t, err)
	defer func() { _ = fw.Close(context.Background()) }()
	fw.nowFunc = func() time.Time { return clock.Load().(time.Time) }

	ctx := context.Background()

	// Write enough events to trigger size-based rotation (size hits first)
	for i := 0; i < 5; i++ {
		_, err = fw.Write(ctx, validTestEvent())
		require.NoError(t, err)
	}

	filesAfterSize := readAuditFiles(t, dir)
	require.Greater(t, len(filesAfterSize), 1, "size rotation must trigger with both policies active")

	// Now trigger day boundary rotation
	clock.Store(tomorrow)

	_, err = fw.Write(ctx, validTestEvent())
	require.NoError(t, err)

	filesAfterDay := readAuditFiles(t, dir)
	assert.Greater(t, len(filesAfterDay), len(filesAfterSize),
		"day boundary rotation must create an additional file beyond size rotations")

	// Verify the last file has tomorrow's date
	lastFile := filepath.Base(fw.file.Name())
	assert.Contains(t, lastFile, tomorrow.Format("20060102"))
}
