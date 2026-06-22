package main

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSetupOTel_Enabled(t *testing.T) {
	cfg := OTelConfig{
		Enabled:        true,
		ServiceName:    "test-service",
		MetricExporter: "stdout",
		TraceExporter:  "stdout",
	}

	res, err := setupOTel(context.Background(), cfg)
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.NotNil(t, res.Meter)
	assert.NotNil(t, res.Tracer)
	assert.NotNil(t, res.Shutdown)

	require.NoError(t, res.Shutdown(context.Background()))
}

func TestSetupOTel_Disabled(t *testing.T) {
	cfg := OTelConfig{
		Enabled: false,
	}

	res, err := setupOTel(context.Background(), cfg)
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.NotNil(t, res.Meter)
	assert.NotNil(t, res.Tracer)
	assert.NotNil(t, res.Shutdown)

	require.NoError(t, res.Shutdown(context.Background()))
}

func TestSetupOTel_DefaultExporters(t *testing.T) {
	cfg := OTelConfig{
		Enabled:     true,
		ServiceName: "test-svc",
	}

	res, err := setupOTel(context.Background(), cfg)
	require.NoError(t, err)
	require.NotNil(t, res)
	require.NoError(t, res.Shutdown(context.Background()))
}
