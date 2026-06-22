package httpmw_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/pkg/httpmw"
	"github.com/bivas/agentkeeper/pkg/operator"
)

func TestOperatorIdentity_StoresIdentityWhenPresent(t *testing.T) {
	nameHeader := "X-Agentkeeper-Operator-Name"
	emailHeader := "X-Agentkeeper-Operator-Email"

	var got operator.Identity
	var ok bool
	handler := httpmw.OperatorIdentity(nameHeader, emailHeader)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok = operator.FromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	require.NoError(t, err)
	req.Header.Set(nameHeader, "alice")
	req.Header.Set(emailHeader, "alice@example.com")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	require.True(t, ok)
	assert.Equal(t, "alice", got.Name)
	assert.Equal(t, "alice@example.com", got.Email)
}

func TestOperatorIdentity_EmailOnlyStoresIdentity(t *testing.T) {
	nameHeader := "X-Agentkeeper-Operator-Name"
	emailHeader := "X-Agentkeeper-Operator-Email"

	var got operator.Identity
	var ok bool
	handler := httpmw.OperatorIdentity(nameHeader, emailHeader)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok = operator.FromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	require.NoError(t, err)
	req.Header.Set(emailHeader, "ops@example.com")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	require.True(t, ok, "email-only operator must store identity")
	assert.Empty(t, got.Name)
	assert.Equal(t, "ops@example.com", got.Email)

	actorType, actorID, actorName := got.Attribution()
	assert.Equal(t, "operator", actorType)
	assert.Equal(t, "ops@example.com", actorID, "email used as actor ID when name absent")
	assert.Empty(t, actorName, "name field is empty when only email provided")
}

func TestOperatorIdentity_TreatsBlankAsAbsent(t *testing.T) {
	nameHeader := "X-Agentkeeper-Operator-Name"
	emailHeader := "X-Agentkeeper-Operator-Email"

	handler := httpmw.OperatorIdentity(nameHeader, emailHeader)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, ok := operator.FromContext(r.Context())
		assert.False(t, ok)
		w.WriteHeader(http.StatusOK)
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	require.NoError(t, err)
	req.Header.Set(nameHeader, "")
	req.Header.Set(emailHeader, "")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
}

func TestOperatorIdentity_TreatsWhitespaceAsAbsent(t *testing.T) {
	nameHeader := "X-Agentkeeper-Operator-Name"
	emailHeader := "X-Agentkeeper-Operator-Email"

	handler := httpmw.OperatorIdentity(nameHeader, emailHeader)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, ok := operator.FromContext(r.Context())
		assert.False(t, ok)
		w.WriteHeader(http.StatusOK)
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	require.NoError(t, err)
	req.Header.Set(nameHeader, "  ")
	req.Header.Set(emailHeader, "\t")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
}

func TestOperatorIdentity_BlankHeaders_YieldsSystemAttribution(t *testing.T) {
	nameHeader := "X-Agentkeeper-Operator-Name"
	emailHeader := "X-Agentkeeper-Operator-Email"

	handler := httpmw.OperatorIdentity(nameHeader, emailHeader)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		identity, ok := operator.FromContext(r.Context())
		assert.False(t, ok, "blank headers must not store identity")
		actorType, actorID, actorName := identity.Attribution()
		assert.Equal(t, "system", actorType)
		assert.Equal(t, "system", actorID)
		assert.Empty(t, actorName)
		w.WriteHeader(http.StatusOK)
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	require.NoError(t, err)
	req.Header.Set(nameHeader, "")
	req.Header.Set(emailHeader, "")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
}

func TestOperatorIdentity_WhitespaceHeaders_YieldsSystemAttribution(t *testing.T) {
	nameHeader := "X-Agentkeeper-Operator-Name"
	emailHeader := "X-Agentkeeper-Operator-Email"

	handler := httpmw.OperatorIdentity(nameHeader, emailHeader)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		identity, ok := operator.FromContext(r.Context())
		assert.False(t, ok, "whitespace headers must not store identity")
		actorType, actorID, actorName := identity.Attribution()
		assert.Equal(t, "system", actorType)
		assert.Equal(t, "system", actorID)
		assert.Empty(t, actorName)
		w.WriteHeader(http.StatusOK)
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	require.NoError(t, err)
	req.Header.Set(nameHeader, "   ")
	req.Header.Set(emailHeader, "\t\n")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
}

func TestOperatorIdentity_TreatsNonPrintableAsAbsent(t *testing.T) {
	nameHeader := "X-Agentkeeper-Operator-Name"
	emailHeader := "X-Agentkeeper-Operator-Email"

	handler := httpmw.OperatorIdentity(nameHeader, emailHeader)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, ok := operator.FromContext(r.Context())
		assert.False(t, ok)
		w.WriteHeader(http.StatusOK)
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	require.NoError(t, err)
	req.Header.Set(nameHeader, "alice\x01bob")
	req.Header.Set(emailHeader, "bad\x00value")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
}

func TestOperatorIdentity_TreatsOverlongAsAbsent(t *testing.T) {
	nameHeader := "X-Agentkeeper-Operator-Name"
	emailHeader := "X-Agentkeeper-Operator-Email"

	handler := httpmw.OperatorIdentity(nameHeader, emailHeader)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, ok := operator.FromContext(r.Context())
		assert.False(t, ok)
		w.WriteHeader(http.StatusOK)
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	require.NoError(t, err)
	req.Header.Set(nameHeader, strings.Repeat("a", 129))
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
}

func TestOperatorIdentity_CaseInsensitiveHeaderName(t *testing.T) {
	nameHeader := "X-Agentkeeper-Operator-Name"
	emailHeader := "X-Agentkeeper-Operator-Email"

	var got operator.Identity
	var ok bool
	handler := httpmw.OperatorIdentity(nameHeader, emailHeader)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok = operator.FromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	require.NoError(t, err)
	req.Header.Set("x-agentkeeper-operator-name", "alice")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	require.True(t, ok)
	assert.Equal(t, "alice", got.Name)
}

func TestOperatorIdentity_DefaultHeaders(t *testing.T) {
	var got operator.Identity
	var ok bool
	handler := httpmw.OperatorIdentity("", "")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok = operator.FromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	require.NoError(t, err)
	req.Header.Set(httpmw.DefaultOperatorNameHeader, "bob")
	req.Header.Set(httpmw.DefaultOperatorEmailHeader, "bob@example.com")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	require.True(t, ok)
	assert.Equal(t, "bob", got.Name)
	assert.Equal(t, "bob@example.com", got.Email)
}
