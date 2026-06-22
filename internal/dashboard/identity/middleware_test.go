package identity_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/dashboard/identity"
	"github.com/bivas/agentkeeper/pkg/httpmw"
	"github.com/bivas/agentkeeper/pkg/operator"
)

func testConfig() identity.Config {
	return identity.Config{
		NameHeader:  httpmw.DefaultOperatorNameHeader,
		EmailHeader: httpmw.DefaultOperatorEmailHeader,
	}
}

func TestMw_PresentIdentity_NameAndEmail(t *testing.T) {
	var got operator.Identity
	var ok bool
	nextCalled := false

	handler := identity.Mw(testConfig(), zap.NewNop(), &identity.Metrics{})(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			nextCalled = true
			got, ok = operator.FromContext(r.Context())
			w.WriteHeader(http.StatusOK)
		}),
	)

	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.Header.Set(httpmw.DefaultOperatorNameHeader, "Alice Operator")
	req.Header.Set(httpmw.DefaultOperatorEmailHeader, "alice@example.com")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	require.True(t, nextCalled)
	require.True(t, ok)
	assert.Equal(t, "Alice Operator", got.Name)
	assert.Equal(t, "alice@example.com", got.Email)
}

func TestMw_PresentIdentity_NameOnly(t *testing.T) {
	var got operator.Identity
	var ok bool
	nextCalled := false

	handler := identity.Mw(testConfig(), zap.NewNop(), &identity.Metrics{})(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			nextCalled = true
			got, ok = operator.FromContext(r.Context())
			w.WriteHeader(http.StatusOK)
		}),
	)

	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.Header.Set(httpmw.DefaultOperatorNameHeader, "Bob")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	require.True(t, nextCalled)
	require.True(t, ok)
	assert.Equal(t, "Bob", got.Name)
	assert.Empty(t, got.Email)
}

func TestMw_Sanitization_TrimsWhitespace(t *testing.T) {
	var got operator.Identity
	var ok bool

	handler := identity.Mw(testConfig(), zap.NewNop(), &identity.Metrics{})(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got, ok = operator.FromContext(r.Context())
			w.WriteHeader(http.StatusOK)
		}),
	)

	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.Header.Set(httpmw.DefaultOperatorNameHeader, "  Alice  ")
	req.Header.Set(httpmw.DefaultOperatorEmailHeader, "\talice@example.com\t")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	require.True(t, ok)
	assert.Equal(t, "Alice", got.Name)
	assert.Equal(t, "alice@example.com", got.Email)
}

func TestMw_Sanitization_InvalidFieldAbsent(t *testing.T) {
	t.Run("non_printable_name_valid_email", func(t *testing.T) {
		var got operator.Identity
		var ok bool

		handler := identity.Mw(testConfig(), zap.NewNop(), &identity.Metrics{})(
			http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got, ok = operator.FromContext(r.Context())
				w.WriteHeader(http.StatusOK)
			}),
		)

		req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
		req.Header.Set(httpmw.DefaultOperatorNameHeader, "alice\x01bob")
		req.Header.Set(httpmw.DefaultOperatorEmailHeader, "ops@example.com")
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		require.True(t, ok)
		assert.Empty(t, got.Name)
		assert.Equal(t, "ops@example.com", got.Email)
	})

	t.Run("valid_name_overlong_email", func(t *testing.T) {
		var got operator.Identity
		var ok bool

		handler := identity.Mw(testConfig(), zap.NewNop(), &identity.Metrics{})(
			http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got, ok = operator.FromContext(r.Context())
				w.WriteHeader(http.StatusOK)
			}),
		)

		req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
		req.Header.Set(httpmw.DefaultOperatorNameHeader, "Carol")
		req.Header.Set(httpmw.DefaultOperatorEmailHeader, strings.Repeat("a", 129)+"@example.com")
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		require.True(t, ok)
		assert.Equal(t, "Carol", got.Name)
		assert.Empty(t, got.Email)
	})

	t.Run("non_ascii_name_valid_email", func(t *testing.T) {
		var got operator.Identity
		var ok bool

		handler := identity.Mw(testConfig(), zap.NewNop(), &identity.Metrics{})(
			http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got, ok = operator.FromContext(r.Context())
				w.WriteHeader(http.StatusOK)
			}),
		)

		req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
		req.Header.Set(httpmw.DefaultOperatorNameHeader, "Al\u00ece")
		req.Header.Set(httpmw.DefaultOperatorEmailHeader, "alice@example.com")
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		require.True(t, ok)
		assert.Empty(t, got.Name)
		assert.Equal(t, "alice@example.com", got.Email)
	})
}

func TestMw_Sanitization_NameOnlyStillUsable(t *testing.T) {
	var got operator.Identity
	var ok bool
	nextCalled := false

	handler := identity.Mw(testConfig(), zap.NewNop(), &identity.Metrics{})(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			nextCalled = true
			got, ok = operator.FromContext(r.Context())
			w.WriteHeader(http.StatusOK)
		}),
	)

	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.Header.Set(httpmw.DefaultOperatorNameHeader, "Dave")
	req.Header.Set(httpmw.DefaultOperatorEmailHeader, "bad\x00value")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	require.True(t, nextCalled)
	require.True(t, ok)
	assert.Equal(t, "Dave", got.Name)
	assert.Empty(t, got.Email)
}
