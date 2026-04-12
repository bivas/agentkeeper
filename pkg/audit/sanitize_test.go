package audit

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestSanitize_NoMetadata(t *testing.T) {
	e := validEvent()
	e.Metadata = nil
	logger := zap.NewNop()

	got := Sanitize(e, logger)
	assert.Nil(t, got.Metadata)
}

func TestSanitize_NoSensitiveKeys(t *testing.T) {
	e := validEvent()
	e.Metadata = map[string]string{"environment": "production", "region": "us-east-1"}
	logger := zap.NewNop()

	got := Sanitize(e, logger)
	assert.Equal(t, "production", got.Metadata["environment"])
	assert.Equal(t, "us-east-1", got.Metadata["region"])
}

func TestSanitize_RedactsSecretKey(t *testing.T) {
	e := validEvent()
	e.Metadata = map[string]string{"db_secret": "hunter2"}
	core, obs := observer.New(zap.WarnLevel)
	logger := zap.New(core)

	got := Sanitize(e, logger)
	assert.Equal(t, "[REDACTED]", got.Metadata["db_secret"])
	assert.Equal(t, 1, obs.Len(), "should emit a warning log")
}

func TestSanitize_RedactsTokenKey(t *testing.T) {
	e := validEvent()
	e.Metadata = map[string]string{"auth_token": "eyJhbGci..."}
	core, obs := observer.New(zap.WarnLevel)
	logger := zap.New(core)

	got := Sanitize(e, logger)
	assert.Equal(t, "[REDACTED]", got.Metadata["auth_token"])
	assert.Equal(t, 1, obs.Len())
}

func TestSanitize_RedactsPasswordKey(t *testing.T) {
	e := validEvent()
	e.Metadata = map[string]string{"user_password": "p@ssw0rd"}
	core, obs := observer.New(zap.WarnLevel)
	logger := zap.New(core)

	got := Sanitize(e, logger)
	assert.Equal(t, "[REDACTED]", got.Metadata["user_password"])
	assert.Equal(t, 1, obs.Len())
}

func TestSanitize_RedactsKeyKey(t *testing.T) {
	e := validEvent()
	e.Metadata = map[string]string{"api_key": "sk-abc123"}
	core, obs := observer.New(zap.WarnLevel)
	logger := zap.New(core)

	got := Sanitize(e, logger)
	assert.Equal(t, "[REDACTED]", got.Metadata["api_key"])
	assert.Equal(t, 1, obs.Len())
}

func TestSanitize_CaseInsensitive(t *testing.T) {
	e := validEvent()
	e.Metadata = map[string]string{"API_TOKEN": "abc", "Password": "xyz"}
	core, obs := observer.New(zap.WarnLevel)
	logger := zap.New(core)

	got := Sanitize(e, logger)
	assert.Equal(t, "[REDACTED]", got.Metadata["API_TOKEN"])
	assert.Equal(t, "[REDACTED]", got.Metadata["Password"])
	assert.Equal(t, 2, obs.Len())
}

func TestSanitize_MixedSensitiveAndSafe(t *testing.T) {
	e := validEvent()
	e.Metadata = map[string]string{
		"environment": "prod",
		"db_password": "hunter2",
		"region":      "eu-west-1",
		"api_key":     "sk-secret",
	}
	core, obs := observer.New(zap.WarnLevel)
	logger := zap.New(core)

	got := Sanitize(e, logger)
	assert.Equal(t, "prod", got.Metadata["environment"])
	assert.Equal(t, "[REDACTED]", got.Metadata["db_password"])
	assert.Equal(t, "eu-west-1", got.Metadata["region"])
	assert.Equal(t, "[REDACTED]", got.Metadata["api_key"])
	assert.Equal(t, 2, obs.Len())
}

func TestSanitize_DoesNotMutateOriginal(t *testing.T) {
	e := validEvent()
	e.Metadata = map[string]string{"api_key": "original-value"}
	logger := zap.NewNop()

	got := Sanitize(e, logger)
	require.Equal(t, "[REDACTED]", got.Metadata["api_key"])
	assert.Equal(t, "original-value", e.Metadata["api_key"], "original event must not be mutated")
}
