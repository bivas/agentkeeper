package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSanitizeDSN_URLFormat_RedactsCredentials(t *testing.T) {
	tests := []struct {
		name string
		dsn  string
		want string
	}{
		{
			name: "user and password",
			dsn:  "postgres://admin:s3cret@db.example.com:5432/agentkeeper?sslmode=disable",
			want: "postgres://admin:xxxxx@db.example.com:5432/agentkeeper?sslmode=disable",
		},
		{
			name: "user only no password",
			dsn:  "postgres://admin@db.example.com:5432/agentkeeper",
			want: "postgres://admin@db.example.com:5432/agentkeeper",
		},
		{
			name: "special chars in password",
			dsn:  "postgres://user:p%40ss%23word@host:5432/db",
			want: "postgres://user:xxxxx@host:5432/db",
		},
		{
			name: "localhost short URL",
			dsn:  "postgres://user:pw@localhost/db",
			want: "postgres://user:xxxxx@localhost/db",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sanitizeDSN(tt.dsn)
			assert.Equal(t, tt.want, got)
			assert.NotContains(t, got, "s3cret")
			assert.NotContains(t, got, "p%40ss%23word")
			assert.NotContains(t, got, "pw")
		})
	}
}

func TestSanitizeDSN_NonURLFormat_FullyRedacted(t *testing.T) {
	tests := []struct {
		name string
		dsn  string
	}{
		{
			name: "key-value DSN",
			dsn:  "host=db.example.com port=5432 user=admin password=s3cret dbname=agentkeeper",
		},
		{
			name: "arbitrary string",
			dsn:  "some-opaque-connection-string-with-secrets",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sanitizeDSN(tt.dsn)
			assert.Equal(t, "[redacted]", got)
		})
	}
}

func TestSanitizeDSN_EmptyString(t *testing.T) {
	assert.Equal(t, "", sanitizeDSN(""))
}

// T159: Best-effort test verifying the shutdown error tracking pattern.
// runServer returns a non-nil error when startup fails. A full integration
// test would require a running PostgreSQL and OTel setup; instead we verify
// that runServer returns an error when the config is invalid.
func TestRunServer_InvalidConfig_ReturnsError(t *testing.T) {
	t.Setenv("AGENTKEEPER_DATABASE_URL", "")
	t.Setenv("AGENTKEEPER_SERVER_ADDRESS", "")
	err := runServer("")
	assert.Error(t, err, "runServer should return error on startup failure")
}
