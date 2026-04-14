package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAccessRequest_Validate_EmptyToken(t *testing.T) {
	req := AccessRequest{SessionToken: "", SecretPath: "payments/db-password"}
	err := req.Validate()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "session token")
}

func TestAccessRequest_Validate_EmptyPath(t *testing.T) {
	req := AccessRequest{SessionToken: "tok-123", SecretPath: ""}
	err := req.Validate()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "secret path")
}

func TestAccessRequest_Validate_Valid(t *testing.T) {
	req := AccessRequest{
		SessionToken:  "tok-123",
		SecretPath:    "payments/db-password",
		CorrelationID: "corr-1",
	}
	assert.NoError(t, req.Validate())
}
