package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

func TestSessionService_List_PassesFilterThrough(t *testing.T) {
	clientID := uuid.New()
	start := time.Date(2026, 6, 14, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 6, 21, 0, 0, 0, 0, time.UTC)
	filter := domain.SessionFilter{
		Start: start,
		End:   end,
		Limit: 10,
		Cursor: &domain.SessionCursor{
			ClientID:  clientID,
			CreatedAt: start.Add(time.Hour),
			ID:        uuid.New(),
		},
	}

	var captured domain.SessionFilter
	repo := &mockSessionRepo{
		listFn: func(_ context.Context, f domain.SessionFilter) (*domain.SessionPage, error) {
			captured = f
			return &domain.SessionPage{Sessions: nil, NextCursor: nil}, nil
		},
	}

	svc := mustNewSessionService(t, repo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, &mockEmitter{}, time.Hour)

	_, err := svc.List(context.Background(), filter)
	require.NoError(t, err)
	assert.Equal(t, filter.Start, captured.Start)
	assert.Equal(t, filter.End, captured.End)
	assert.Equal(t, filter.Limit, captured.Limit)
	require.NotNil(t, captured.Cursor)
	assert.Equal(t, filter.Cursor.ClientID, captured.Cursor.ClientID)
	assert.True(t, filter.Cursor.CreatedAt.Equal(captured.Cursor.CreatedAt))
	assert.Equal(t, filter.Cursor.ID, captured.Cursor.ID)
}

func TestSessionService_List_RepoErrorSurfaced(t *testing.T) {
	repoErr := errors.New("db unavailable")
	repo := &mockSessionRepo{
		listFn: func(_ context.Context, _ domain.SessionFilter) (*domain.SessionPage, error) {
			return nil, repoErr
		},
	}

	svc := mustNewSessionService(t, repo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, &mockEmitter{}, time.Hour)

	_, err := svc.List(context.Background(), domain.SessionFilter{
		Start: time.Date(2026, 6, 14, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 6, 21, 0, 0, 0, 0, time.UTC),
		Limit: 50,
	})
	require.ErrorIs(t, err, repoErr)
}

func TestSessionService_List_RecordsMetrics(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))

	repo := &mockSessionRepo{
		listFn: func(_ context.Context, _ domain.SessionFilter) (*domain.SessionPage, error) {
			return &domain.SessionPage{
				Sessions: []*domain.Session{{ID: uuid.New()}},
			}, nil
		},
	}

	svc, err := NewSessionService(
		repo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{},
		&mockCache{}, &mockEmitter{}, zap.NewNop(), mp.Meter("test"), traceNoop.Tracer{}, time.Hour,
	)
	require.NoError(t, err)

	_, err = svc.List(context.Background(), domain.SessionFilter{
		Start: time.Date(2026, 6, 14, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 6, 21, 0, 0, 0, 0, time.UTC),
		Limit: 50,
	})
	require.NoError(t, err)

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))

	successCount := findListCounterDataPoint(t, rm, "session_list_total", "result", "success")
	assert.Equal(t, int64(1), successCount)

	foundDuration := false
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name == "session_list_duration_seconds" {
				foundDuration = true
			}
		}
	}
	assert.True(t, foundDuration, "session_list_duration_seconds histogram should be recorded")
}

func TestSessionService_List_ErrorRecordsMetric(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))

	repo := &mockSessionRepo{
		listFn: func(_ context.Context, _ domain.SessionFilter) (*domain.SessionPage, error) {
			return nil, errors.New("list failed")
		},
	}

	svc, err := NewSessionService(
		repo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{},
		&mockCache{}, &mockEmitter{}, zap.NewNop(), mp.Meter("test"), traceNoop.Tracer{}, time.Hour,
	)
	require.NoError(t, err)

	_, err = svc.List(context.Background(), domain.SessionFilter{
		Start: time.Date(2026, 6, 14, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 6, 21, 0, 0, 0, 0, time.UTC),
		Limit: 50,
	})
	require.Error(t, err)

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))

	errorCount := findListCounterDataPoint(t, rm, "session_list_total", "result", "error")
	assert.Equal(t, int64(1), errorCount)
}

func TestSessionService_List_ReturnsRepoPage(t *testing.T) {
	sessionID := uuid.New()
	expected := &domain.SessionPage{
		Sessions: []*domain.Session{{ID: sessionID}},
		NextCursor: &domain.SessionCursor{
			ClientID:  uuid.New(),
			CreatedAt: time.Now().UTC(),
			ID:        sessionID,
		},
	}

	repo := &mockSessionRepo{
		listFn: func(_ context.Context, _ domain.SessionFilter) (*domain.SessionPage, error) {
			return expected, nil
		},
	}

	svc := mustNewSessionService(t, repo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, &mockEmitter{}, time.Hour)

	page, err := svc.List(context.Background(), domain.SessionFilter{
		Start: time.Date(2026, 6, 14, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 6, 21, 0, 0, 0, 0, time.UTC),
		Limit: 50,
	})
	require.NoError(t, err)
	assert.Equal(t, expected, page)
}

func findListCounterDataPoint(t *testing.T, rm metricdata.ResourceMetrics, metricName, attrKey, attrVal string) int64 {
	t.Helper()
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != metricName {
				continue
			}
			sum, ok := m.Data.(metricdata.Sum[int64])
			if !ok {
				continue
			}
			for _, dp := range sum.DataPoints {
				for _, kv := range dp.Attributes.ToSlice() {
					if string(kv.Key) == attrKey && kv.Value == attribute.StringValue(attrVal) {
						return dp.Value
					}
				}
			}
		}
	}
	t.Errorf("metric %q with %s=%s not found", metricName, attrKey, attrVal)
	return -1
}
