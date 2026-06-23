package identity_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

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

func productionConfig() identity.Config {
	cfg := testConfig()
	cfg.Dev.Enabled = false
	return cfg
}

func newTestMetrics(t *testing.T) (*identity.Metrics, *sdkmetric.ManualReader) {
	t.Helper()
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	metrics, err := identity.NewMetrics(mp.Meter("test"))
	require.NoError(t, err)
	return metrics, reader
}

func rejectionCount(t *testing.T, reader *sdkmetric.ManualReader) int64 {
	t.Helper()
	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name == "operator_identity_rejections_total" {
				sum, ok := m.Data.(metricdata.Sum[int64])
				require.True(t, ok)
				var total int64
				for _, dp := range sum.DataPoints {
					total += dp.Value
				}
				return total
			}
		}
	}
	return 0
}

func TestMw_ProductionReject_NoUsableIdentity(t *testing.T) {
	cases := []struct {
		name    string
		setHdrs func(*http.Request)
	}{
		{
			name:    "absent",
			setHdrs: func(*http.Request) {},
		},
		{
			name: "blank_name",
			setHdrs: func(req *http.Request) {
				req.Header.Set(httpmw.DefaultOperatorNameHeader, "")
			},
		},
		{
			name: "whitespace_only_name",
			setHdrs: func(req *http.Request) {
				req.Header.Set(httpmw.DefaultOperatorNameHeader, "   \t  ")
			},
		},
		{
			name: "blank_email_only",
			setHdrs: func(req *http.Request) {
				req.Header.Set(httpmw.DefaultOperatorEmailHeader, "")
			},
		},
		{
			name: "whitespace_only_both",
			setHdrs: func(req *http.Request) {
				req.Header.Set(httpmw.DefaultOperatorNameHeader, " ")
				req.Header.Set(httpmw.DefaultOperatorEmailHeader, "\t")
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			nextCalled := false
			metrics, reader := newTestMetrics(t)

			handler := identity.Mw(productionConfig(), zap.NewNop(), metrics)(
				http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					nextCalled = true
					w.WriteHeader(http.StatusOK)
				}),
			)

			req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
			tc.setHdrs(req)
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			require.False(t, nextCalled, "next must not be called on production reject")
			assert.Equal(t, http.StatusUnauthorized, rr.Code)
			assert.Equal(t, "application/json; charset=utf-8", rr.Header().Get("Content-Type"))

			var body map[string]string
			require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
			assert.Equal(t, "unauthorized", body["error"])
			assert.Equal(t, "operator identity required", body["message"])

			assert.Equal(t, int64(1), rejectionCount(t, reader))
		})
	}
}

func devConfig(name, email string) identity.Config {
	cfg := testConfig()
	cfg.Dev = identity.DevConfig{
		Enabled: true,
		Name:    name,
		Email:   email,
	}
	return cfg
}

func TestMw_DevEnabled_SyntheticIdentityWhenAbsent(t *testing.T) {
	const devName = "Local Dev Operator"
	const devEmail = "dev@localhost"

	var got operator.Identity
	var ok bool
	nextCalled := false

	handler := identity.Mw(devConfig(devName, devEmail), zap.NewNop(), &identity.Metrics{})(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			nextCalled = true
			got, ok = operator.FromContext(r.Context())
			w.WriteHeader(http.StatusOK)
		}),
	)

	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	require.True(t, nextCalled)
	require.True(t, ok)
	assert.Equal(t, devName, got.Name)
	assert.Equal(t, devEmail, got.Email)
}

func TestMw_DevEnabled_ProxyIdentityWins(t *testing.T) {
	const devName = "Local Dev Operator"
	const devEmail = "dev@localhost"
	const proxyName = "Proxy Alice"
	const proxyEmail = "alice@example.com"

	var got operator.Identity
	var ok bool
	nextCalled := false

	handler := identity.Mw(devConfig(devName, devEmail), zap.NewNop(), &identity.Metrics{})(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			nextCalled = true
			got, ok = operator.FromContext(r.Context())
			w.WriteHeader(http.StatusOK)
		}),
	)

	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.Header.Set(httpmw.DefaultOperatorNameHeader, proxyName)
	req.Header.Set(httpmw.DefaultOperatorEmailHeader, proxyEmail)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	require.True(t, nextCalled)
	require.True(t, ok)
	assert.Equal(t, proxyName, got.Name)
	assert.Equal(t, proxyEmail, got.Email)
}

// TestMw_CustomInboundHeaders guards FR-002: configurable inbound header names.
// Middleware must read from the configured header, not the defaults.
func TestMw_CustomInboundHeaders_ReadsFromConfigured(t *testing.T) {
	const customNameHeader = "X-Custom-Operator-Name"
	const customEmailHeader = "X-Custom-Operator-Email"

	var got operator.Identity
	var ok bool

	cfg := identity.Config{
		NameHeader:  customNameHeader,
		EmailHeader: customEmailHeader,
	}

	handler := identity.Mw(cfg, zap.NewNop(), &identity.Metrics{})(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got, ok = operator.FromContext(r.Context())
			w.WriteHeader(http.StatusOK)
		}),
	)

	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.Header.Set(customNameHeader, "Custom Alice")
	req.Header.Set(customEmailHeader, "custom.alice@example.com")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	require.True(t, ok)
	assert.Equal(t, "Custom Alice", got.Name)
	assert.Equal(t, "custom.alice@example.com", got.Email)
}

func TestMw_CustomInboundHeaders_DefaultHeaderIgnored(t *testing.T) {
	const customNameHeader = "X-Custom-Operator-Name"
	const customEmailHeader = "X-Custom-Operator-Email"

	nextCalled := false
	cfg := identity.Config{
		NameHeader:  customNameHeader,
		EmailHeader: customEmailHeader,
	}

	handler := identity.Mw(cfg, zap.NewNop(), &identity.Metrics{})(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			nextCalled = true
			w.WriteHeader(http.StatusOK)
		}),
	)

	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	// Set only the default headers — middleware must NOT read from them when custom headers are configured.
	req.Header.Set(httpmw.DefaultOperatorNameHeader, "Alice Default")
	req.Header.Set(httpmw.DefaultOperatorEmailHeader, "alice.default@example.com")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.False(t, nextCalled, "request using default headers must be rejected when custom inbound headers are configured")
	assert.Equal(t, http.StatusUnauthorized, rr.Code)
}

func TestMw_ProductionReject_HeaderValuesNeverLogged(t *testing.T) {
	const secretName = "secret-operator-name-never-logged"
	const secretEmail = "secret-operator-email-never-logged"

	metrics, reader := newTestMetrics(t)
	core, logs := observer.New(zapcore.WarnLevel)
	logger := zap.New(core)

	handler := identity.Mw(productionConfig(), logger, metrics)(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
	)

	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.Header.Set(httpmw.DefaultOperatorNameHeader, secretName+"\x01")
	req.Header.Set(httpmw.DefaultOperatorEmailHeader, secretEmail+"\x00")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	require.Equal(t, http.StatusUnauthorized, rr.Code)
	assert.Equal(t, int64(1), rejectionCount(t, reader))

	for _, entry := range logs.All() {
		for _, field := range entry.Context {
			assert.NotContains(t, field.String, secretName)
			assert.NotContains(t, field.String, secretEmail)
		}
	}
}
