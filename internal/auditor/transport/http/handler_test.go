package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	transporthttp "github.com/bivas/agentkeeper/internal/auditor/transport/http"
)

// mockAuditor implements audit.Auditor for handler unit tests.
type mockAuditor struct {
	writeFunc      func(ctx context.Context, event audit.Event) (audit.WriteResult, error)
	writeBatchFunc func(ctx context.Context, events []audit.Event) ([]audit.BatchResult, error)
	healthFunc     func() audit.HealthStatus
}

func (m *mockAuditor) Write(ctx context.Context, event audit.Event) (audit.WriteResult, error) {
	return m.writeFunc(ctx, event)
}

func (m *mockAuditor) WriteBatch(ctx context.Context, events []audit.Event) ([]audit.BatchResult, error) {
	return m.writeBatchFunc(ctx, events)
}

func (m *mockAuditor) Close(_ context.Context) error { return nil }

func (m *mockAuditor) Health() audit.HealthStatus { return m.healthFunc() }

func validEventJSON() map[string]any {
	return map[string]any{
		"schemaVersion": "1.0",
		"action":        "secret.read",
		"actor":         map[string]any{"id": "agent-001", "type": "agent"},
		"target":        map[string]any{"id": "secret-42", "type": "secret"},
		"result":        map[string]any{"status": "success"},
		"source":        map[string]any{"service": "secret-broker"},
	}
}

func healthyMock() *mockAuditor {
	return &mockAuditor{
		healthFunc: func() audit.HealthStatus {
			return audit.HealthStatus{Healthy: true, WriterReady: true, CurrentFile: "audit-20260412-0001.jsonl", FileSizeBytes: 1024}
		},
	}
}

// --- T038: Single event handler tests ---

func TestHandleEvent_ValidEvent_Returns202(t *testing.T) {
	mock := healthyMock()
	mock.writeFunc = func(_ context.Context, _ audit.Event) (audit.WriteResult, error) {
		return audit.WriteResult{ID: "550e8400-e29b-41d4-a716-446655440000", Timestamp: time.Now().UTC()}, nil
	}

	handler := transporthttp.NewHandler(mock, nil, audit.MaxQueryWindow, zap.NewNop())
	body, _ := json.Marshal(validEventJSON())
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/events", bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.HandleEvent(rec, req)

	assert.Equal(t, http.StatusAccepted, rec.Code)

	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	assert.Equal(t, "550e8400-e29b-41d4-a716-446655440000", resp["id"])
	assert.NotEmpty(t, resp["timestamp"])
}

func TestHandleEvent_InvalidEvent_Returns400(t *testing.T) {
	mock := healthyMock()
	mock.writeFunc = func(_ context.Context, _ audit.Event) (audit.WriteResult, error) {
		return audit.WriteResult{}, &audit.ValidationError{Fields: []audit.FieldError{
			{Field: "actor.id", Message: "required"},
		}}
	}

	handler := transporthttp.NewHandler(mock, nil, audit.MaxQueryWindow, zap.NewNop())
	invalid := map[string]any{
		"schemaVersion": "1.0",
		"action":        "secret.read",
		"actor":         map[string]any{"type": "agent"},
		"target":        map[string]any{"id": "secret-42", "type": "secret"},
		"result":        map[string]any{"status": "success"},
		"source":        map[string]any{"service": "secret-broker"},
	}
	body, _ := json.Marshal(invalid)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/events", bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.HandleEvent(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)

	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	assert.Equal(t, "validation_failed", resp["error"])
	assert.NotNil(t, resp["details"])
}

func TestHandleEvent_WriterUnavailable_Returns503(t *testing.T) {
	mock := &mockAuditor{
		writeFunc: func(_ context.Context, _ audit.Event) (audit.WriteResult, error) {
			return audit.WriteResult{}, audit.ErrWriterUnavailable
		},
		healthFunc: func() audit.HealthStatus {
			return audit.HealthStatus{Healthy: false, WriterReady: false}
		},
	}

	handler := transporthttp.NewHandler(mock, nil, audit.MaxQueryWindow, zap.NewNop())
	body, _ := json.Marshal(validEventJSON())
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/events", bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.HandleEvent(rec, req)

	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)

	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	assert.Equal(t, "service_unavailable", resp["error"])
}

func TestHandleEvent_MalformedJSON_Returns400(t *testing.T) {
	mock := healthyMock()
	mock.writeFunc = func(_ context.Context, _ audit.Event) (audit.WriteResult, error) {
		return audit.WriteResult{}, nil
	}

	handler := transporthttp.NewHandler(mock, nil, audit.MaxQueryWindow, zap.NewNop())
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/events", bytes.NewReader([]byte(`{bad json`)))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.HandleEvent(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

// --- T039: Batch handler tests ---

func TestHandleBatch_AllValid_Returns202(t *testing.T) {
	mock := healthyMock()
	mock.writeBatchFunc = func(_ context.Context, events []audit.Event) ([]audit.BatchResult, error) {
		results := make([]audit.BatchResult, len(events))
		for i := range events {
			results[i] = audit.BatchResult{Index: i, ID: "uuid-" + string(rune('1'+i)), Accepted: true}
		}
		return results, nil
	}

	handler := transporthttp.NewHandler(mock, nil, audit.MaxQueryWindow, zap.NewNop())
	body, _ := json.Marshal(map[string]any{
		"events": []any{validEventJSON(), validEventJSON()},
	})
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/events/batch", bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.HandleBatch(rec, req)

	assert.Equal(t, http.StatusAccepted, rec.Code)

	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	assert.Equal(t, float64(2), resp["accepted"])
	assert.Equal(t, float64(0), resp["rejected"])
	results, ok := resp["results"].([]any)
	require.True(t, ok)
	assert.Len(t, results, 2)
}

func TestHandleBatch_PartialSuccess_Returns207(t *testing.T) {
	mock := healthyMock()
	mock.writeBatchFunc = func(_ context.Context, _ []audit.Event) ([]audit.BatchResult, error) {
		return []audit.BatchResult{
			{Index: 0, ID: "uuid-1", Accepted: true},
			{Index: 1, Accepted: false, Error: &audit.ValidationError{Fields: []audit.FieldError{
				{Field: "actor.type", Message: "invalid actor type \"unknown\""},
			}}},
		}, nil
	}

	handler := transporthttp.NewHandler(mock, nil, audit.MaxQueryWindow, zap.NewNop())
	ev1 := validEventJSON()
	ev2 := validEventJSON()
	ev2["actor"] = map[string]any{"id": "a1", "type": "unknown"}
	body, _ := json.Marshal(map[string]any{"events": []any{ev1, ev2}})
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/events/batch", bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.HandleBatch(rec, req)

	assert.Equal(t, 207, rec.Code)

	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	assert.Equal(t, float64(1), resp["accepted"])
	assert.Equal(t, float64(1), resp["rejected"])
}

func TestHandleBatch_AllRejected_Returns400(t *testing.T) {
	mock := healthyMock()
	mock.writeBatchFunc = func(_ context.Context, _ []audit.Event) ([]audit.BatchResult, error) {
		return []audit.BatchResult{
			{Index: 0, Accepted: false, Error: &audit.ValidationError{Fields: []audit.FieldError{
				{Field: "actor.type", Message: "invalid actor type \"unknown\""},
			}}},
			{Index: 1, Accepted: false, Error: &audit.ValidationError{Fields: []audit.FieldError{
				{Field: "action", Message: "action is required"},
			}}},
		}, nil
	}

	handler := transporthttp.NewHandler(mock, nil, audit.MaxQueryWindow, zap.NewNop())
	ev1 := validEventJSON()
	ev2 := validEventJSON()
	body, _ := json.Marshal(map[string]any{"events": []any{ev1, ev2}})
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/events/batch", bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.HandleBatch(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)

	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	assert.Equal(t, float64(0), resp["accepted"])
	assert.Equal(t, float64(2), resp["rejected"])
}

func TestHandleBatch_TooLarge_Returns400(t *testing.T) {
	mock := healthyMock()
	mock.writeBatchFunc = func(_ context.Context, _ []audit.Event) ([]audit.BatchResult, error) {
		return nil, audit.ErrBatchTooLarge
	}

	handler := transporthttp.NewHandler(mock, nil, audit.MaxQueryWindow, zap.NewNop())
	events := make([]any, 1001)
	for i := range events {
		events[i] = validEventJSON()
	}
	body, _ := json.Marshal(map[string]any{"events": events})
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/events/batch", bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.HandleBatch(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)

	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	assert.Equal(t, "batch_too_large", resp["error"])
}

func TestHandleBatch_WriterUnavailable_Returns503(t *testing.T) {
	mock := &mockAuditor{
		writeBatchFunc: func(_ context.Context, _ []audit.Event) ([]audit.BatchResult, error) {
			return nil, audit.ErrWriterUnavailable
		},
		healthFunc: func() audit.HealthStatus {
			return audit.HealthStatus{Healthy: false, WriterReady: false}
		},
	}

	handler := transporthttp.NewHandler(mock, nil, audit.MaxQueryWindow, zap.NewNop())
	body, _ := json.Marshal(map[string]any{"events": []any{validEventJSON()}})
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/events/batch", bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.HandleBatch(rec, req)

	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
}

func TestHandleBatch_MalformedJSON_Returns400(t *testing.T) {
	mock := healthyMock()
	mock.writeBatchFunc = func(_ context.Context, _ []audit.Event) ([]audit.BatchResult, error) {
		return nil, nil
	}

	handler := transporthttp.NewHandler(mock, nil, audit.MaxQueryWindow, zap.NewNop())
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/events/batch", bytes.NewReader([]byte(`{bad`)))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.HandleBatch(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
}
