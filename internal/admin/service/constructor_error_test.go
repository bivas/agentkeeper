package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/admin/cache"
	"github.com/bivas/agentkeeper/pkg/audit"
)

var errMeterCreate = errors.New("meter creation failed")

type failingMeter struct {
	noop.Meter
	failOnCall int
	callCount  int
}

func (m *failingMeter) Int64Counter(name string, opts ...metric.Int64CounterOption) (metric.Int64Counter, error) {
	m.callCount++
	if m.callCount == m.failOnCall {
		return nil, errMeterCreate
	}
	return m.Meter.Int64Counter(name, opts...)
}

func (m *failingMeter) Float64Histogram(name string, opts ...metric.Float64HistogramOption) (metric.Float64Histogram, error) {
	m.callCount++
	if m.callCount == m.failOnCall {
		return nil, errMeterCreate
	}
	return m.Meter.Float64Histogram(name, opts...)
}

func TestNewClientService_MeterFailure_CreatedCounter(t *testing.T) {
	_, err := NewClientService(
		&mockClientRepository{}, &mockClientRoleRepository{}, &mockPathRuleRepository{},
		&mockAuditEmitter{}, cache.New(30*time.Second, 0), zap.NewNop(),
		&failingMeter{failOnCall: 1},
	)
	assert.ErrorIs(t, err, errMeterCreate)
}

func TestNewClientService_MeterFailure_DeletedCounter(t *testing.T) {
	_, err := NewClientService(
		&mockClientRepository{}, &mockClientRoleRepository{}, &mockPathRuleRepository{},
		&mockAuditEmitter{}, cache.New(30*time.Second, 0), zap.NewNop(),
		&failingMeter{failOnCall: 2},
	)
	assert.ErrorIs(t, err, errMeterCreate)
}

func TestNewAuthorizationService_MeterFailure_Decisions(t *testing.T) {
	_, err := NewAuthorizationService(
		&mockClientRepository{}, &mockPathRuleRepository{},
		cache.New(30*time.Second, 0), zap.NewNop(),
		&failingMeter{failOnCall: 1}, traceNoop.Tracer{},
	)
	assert.ErrorIs(t, err, errMeterCreate)
}

func TestNewAuthorizationService_MeterFailure_Duration(t *testing.T) {
	_, err := NewAuthorizationService(
		&mockClientRepository{}, &mockPathRuleRepository{},
		cache.New(30*time.Second, 0), zap.NewNop(),
		&failingMeter{failOnCall: 2}, traceNoop.Tracer{},
	)
	assert.ErrorIs(t, err, errMeterCreate)
}

func TestNewAuthorizationService_MeterFailure_CacheHits(t *testing.T) {
	_, err := NewAuthorizationService(
		&mockClientRepository{}, &mockPathRuleRepository{},
		cache.New(30*time.Second, 0), zap.NewNop(),
		&failingMeter{failOnCall: 3}, traceNoop.Tracer{},
	)
	assert.ErrorIs(t, err, errMeterCreate)
}

func TestNewAuthorizationService_MeterFailure_CacheMisses(t *testing.T) {
	_, err := NewAuthorizationService(
		&mockClientRepository{}, &mockPathRuleRepository{},
		cache.New(30*time.Second, 0), zap.NewNop(),
		&failingMeter{failOnCall: 4}, traceNoop.Tracer{},
	)
	assert.ErrorIs(t, err, errMeterCreate)
}

func TestNewAuditEmitter_MeterFailure(t *testing.T) {
	auditor := &mockAuditor{
		writeFn: func(_ context.Context, _ audit.Event) (audit.WriteResult, error) {
			return audit.WriteResult{}, nil
		},
	}
	_, err := NewAuditEmitter(auditor, "client-admin", zap.NewNop(),
		&failingMeter{failOnCall: 1}, traceNoop.Tracer{},
	)
	assert.ErrorIs(t, err, errMeterCreate)
}
