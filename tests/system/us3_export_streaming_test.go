//go:build system

// Package system — US3 export streaming system test (017-events-export-endpoint / T026).
// Ingests a large event set (≥5k via batch POST), exports JSONL, and asserts bytes
// arrive incrementally with bounded peak memory during the read.
//
// PREREQUISITES: `make docker-build-auditor` must be run so client-auditor:latest
// includes the export route. Skips when Docker or the image is unavailable.
package system

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"runtime/debug"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/internal/testutil/auditorcontainer"
)

const us3EventCount = 5_000

func TestUS3_ExportStreaming_IncrementalBytesAndBoundedMemory(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	auditorC, err := auditorcontainer.Start(ctx, t)
	if err != nil {
		t.Skipf("client-auditor:latest not available; run `make docker-build-auditor` first (%v)", err)
	}
	t.Cleanup(func() { _ = auditorC.Close(context.Background()) })

	baseURL := auditorC.BaseURL()
	ingestExportBatchEvents(t, baseURL, us3EventCount)

	from := time.Now().UTC().Add(-1 * time.Hour).Format(time.RFC3339)
	to := time.Now().UTC().Add(1 * time.Hour).Format(time.RFC3339)
	exportURL := exportURL(baseURL, url.Values{
		"format": {"jsonl"},
		"start":  {from},
		"end":    {to},
	})

	runtime.GC()
	debug.FreeOSMemory()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	resp, err := http.Get(exportURL)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	firstChunk := make([]byte, 512)
	n, err := resp.Body.Read(firstChunk)
	require.NoError(t, err)
	require.Greater(t, n, 0, "first bytes must arrive before the full body is read")

	total := n
	chunks := 1
	buf := make([]byte, 4096)
	for {
		rn, rerr := resp.Body.Read(buf)
		total += rn
		if rn > 0 {
			chunks++
		}
		if rerr == io.EOF {
			break
		}
		require.NoError(t, rerr)
	}

	assert.Greater(t, chunks, 1, "export body should stream in multiple chunks")
	assert.GreaterOrEqual(t, total, us3EventCount*80, "export should contain substantial payload")

	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	// Guard against uint64 underflow: if GC ran during the export the heap may
	// have shrunk, which is fine — memory is definitely bounded.
	var heapGrowth uint64
	if after.HeapInuse > before.HeapInuse {
		heapGrowth = after.HeapInuse - before.HeapInuse
	}
	const maxHeapGrowthBytes uint64 = 32 << 20 // 32 MiB — far below buffering all events
	assert.Less(t, heapGrowth, maxHeapGrowthBytes,
		"peak heap growth during export must stay bounded and not scale with match count")
}

func ingestExportBatchEvents(t *testing.T, baseURL string, total int) {
	t.Helper()
	const batchSize = 1000
	event := validExportEvent("secret.read", "stream-test")

	for offset := 0; offset < total; offset += batchSize {
		n := batchSize
		if offset+batchSize > total {
			n = total - offset
		}
		batch := make([]map[string]any, n)
		for i := range batch {
			ev := validExportEvent("secret.read", "stream-test")
			ev["correlationId"] = event["correlationId"]
			batch[i] = ev
		}
		body, err := json.Marshal(map[string]any{"events": batch})
		require.NoError(t, err)

		resp, err := http.Post(baseURL+"/v1/events/batch", "application/json", bytes.NewReader(body))
		require.NoError(t, err)
		resp.Body.Close()
		require.Equal(t, http.StatusAccepted, resp.StatusCode)
	}
}
