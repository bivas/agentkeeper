package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric/noop"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
)

func TestNewDBInstrument(t *testing.T) {
	inst, err := newDBInstrument(noop.Meter{}, traceNoop.Tracer{})
	require.NoError(t, err)
	assert.NotNil(t, inst)
	assert.NotNil(t, inst.duration)
	assert.NotNil(t, inst.tracer)
}

func TestDBInstrument_Observe_Success(t *testing.T) {
	inst, err := newDBInstrument(noop.Meter{}, traceNoop.Tracer{})
	require.NoError(t, err)

	called := false
	err = inst.observe(context.Background(), "INSERT", "clients", func(ctx context.Context) error {
		called = true
		return nil
	})

	assert.NoError(t, err)
	assert.True(t, called)
}

func TestDBInstrument_Observe_PropagatesError(t *testing.T) {
	inst, err := newDBInstrument(noop.Meter{}, traceNoop.Tracer{})
	require.NoError(t, err)

	sentinel := errors.New("db failure")
	err = inst.observe(context.Background(), "SELECT", "roles", func(ctx context.Context) error {
		return sentinel
	})

	assert.ErrorIs(t, err, sentinel)
}

func TestDBInstrument_Observe_PropagatesContext(t *testing.T) {
	inst, err := newDBInstrument(noop.Meter{}, traceNoop.Tracer{})
	require.NoError(t, err)

	type key struct{}
	ctx := context.WithValue(context.Background(), key{}, "val")

	err = inst.observe(ctx, "UPDATE", "clients", func(innerCtx context.Context) error {
		assert.NotNil(t, innerCtx.Value(key{}), "context should propagate through observe")
		return nil
	})
	assert.NoError(t, err)
}
