package audit_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	httpaudit "github.com/bivas/agentkeeper/internal/dashboard/transport/http/audit"
)

func newTestObservability(t *testing.T) (*httpaudit.Observability, *sdkmetric.ManualReader) {
	t.Helper()
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	obs, err := httpaudit.NewObservability(mp.Meter("test"), zap.NewNop())
	require.NoError(t, err)
	return obs, reader
}

func counterValue(t *testing.T, reader *sdkmetric.ManualReader, metricName, outcome string) int64 {
	t.Helper()
	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != metricName {
				continue
			}
			sum, ok := m.Data.(metricdata.Sum[int64])
			require.True(t, ok)
			for _, dp := range sum.DataPoints {
				for _, kv := range dp.Attributes.ToSlice() {
					if string(kv.Key) == "outcome" && kv.Value == attribute.StringValue(outcome) {
						return dp.Value
					}
				}
			}
		}
	}
	return 0
}

func TestObservability_QueryCounterRegisteredWithOutcomeLabels(t *testing.T) {
	obs, reader := newTestObservability(t)
	ctx := context.Background()

	outcomes := []string{
		httpaudit.OutcomeOK,
		httpaudit.OutcomeClientError,
		httpaudit.OutcomeUpstreamError,
	}
	for _, outcome := range outcomes {
		obs.RecordQuery(ctx, outcome)
	}

	for _, outcome := range outcomes {
		assert.Equal(t, int64(1), counterValue(t, reader, "bff_audit_query_total", outcome),
			"bff_audit_query_total should accept outcome=%q", outcome)
	}
}

func TestObservability_ExportCounterRegisteredWithOutcomeLabels(t *testing.T) {
	obs, reader := newTestObservability(t)
	ctx := context.Background()

	outcomes := []string{
		httpaudit.OutcomeOK,
		httpaudit.OutcomeClientError,
		httpaudit.OutcomeUpstreamError,
		httpaudit.OutcomeError,
	}
	for _, outcome := range outcomes {
		obs.RecordExport(ctx, outcome)
	}

	for _, outcome := range outcomes {
		assert.Equal(t, int64(1), counterValue(t, reader, "bff_audit_export_total", outcome),
			"bff_audit_export_total should accept outcome=%q", outcome)
	}
}

func TestObservability_LogQueryRelayWriteError_EmitsWarnLog(t *testing.T) {
	core, logs := observer.New(zap.WarnLevel)
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	obs, err := httpaudit.NewObservability(mp.Meter("test"), zap.New(core))
	require.NoError(t, err)

	obs.LogQueryRelayWriteError(zap.String("error", "write: broken pipe"))

	entries := logs.FilterMessage("audit.query.relay_write_error").All()
	require.Len(t, entries, 1)
	assert.Equal(t, zap.WarnLevel, entries[0].Level)
}

func TestObservability_LogExportRelayWriteError_EmitsWarnLog(t *testing.T) {
	core, logs := observer.New(zap.WarnLevel)
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	obs, err := httpaudit.NewObservability(mp.Meter("test"), zap.New(core))
	require.NoError(t, err)

	obs.LogExportRelayWriteError(zap.String("error", "write: broken pipe"))

	entries := logs.FilterMessage("audit.export.relay_write_error").All()
	require.Len(t, entries, 1)
	assert.Equal(t, zap.WarnLevel, entries[0].Level)
}

func TestObservability_NewObservability_RegistersCounters(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))

	obs, err := httpaudit.NewObservability(mp.Meter("test"), zap.NewNop())
	require.NoError(t, err)
	require.NotNil(t, obs)

	obs.RecordQuery(context.Background(), httpaudit.OutcomeOK)
	obs.RecordExport(context.Background(), httpaudit.OutcomeOK)

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))

	names := make(map[string]metricdata.Aggregation)
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			names[m.Name] = m.Data
		}
	}

	_, queryOK := names["bff_audit_query_total"]
	_, exportOK := names["bff_audit_export_total"]
	assert.True(t, queryOK, "bff_audit_query_total counter should be registered")
	assert.True(t, exportOK, "bff_audit_export_total counter should be registered")
}
