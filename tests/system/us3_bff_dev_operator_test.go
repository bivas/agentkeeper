//go:build system

package system

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	metricNoop "go.opentelemetry.io/otel/metric/noop"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/bivas/agentkeeper/internal/dashboard/identity"
	dashboardhttp "github.com/bivas/agentkeeper/internal/dashboard/transport/http"
	"github.com/stretchr/testify/require"
)

const (
	devOperatorName  = "Local Dev Operator"
	devOperatorEmail = "dev@localhost"
)

type bffDevOperatorTestEnv struct {
	baseURL string
	logs    *observer.ObservedLogs
}

func setupBFFDevOperatorTestEnv(t *testing.T) *bffDevOperatorTestEnv {
	t.Helper()

	core, logs := observer.New(zapcore.WarnLevel)
	logger := zap.New(core)

	devCfg := identity.DevConfig{
		Enabled: true,
		Name:    devOperatorName,
		Email:   devOperatorEmail,
	}
	identity.AnnounceDevOperator(logger, devCfg)

	idCfg := identity.Config{
		NameHeader:  defaultOperatorNameHeader,
		EmailHeader: defaultOperatorEmailHeader,
		Dev:         devCfg,
	}
	metrics, err := identity.NewMetrics(metricNoop.Meter{})
	requireNoError(t, err)

	router := dashboardhttp.NewRouter(dashboardhttp.RouterDeps{
		Logger:             logger,
		IdentityMiddleware: identity.Mw(idCfg, logger, metrics),
		MeHandler:          dashboardhttp.MeHandler(),
		RolesHandler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusNotImplemented)
		}),
		Readiness: &bffAlwaysReadyChecker{},
	})

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	return &bffDevOperatorTestEnv{
		baseURL: srv.URL,
		logs:    logs,
	}
}

func devOperatorAnnouncementCount(logs *observer.ObservedLogs) int {
	count := 0
	for _, entry := range logs.All() {
		if entry.Level == zapcore.WarnLevel && entry.Message == identity.DevOperatorAnnouncementMessage {
			count++
		}
	}
	return count
}

// TestUS3_BFFDevOperator verifies SC-006: with dev-operator enabled, identity-less
// /api/me returns the synthetic operator and the relaxed mode is announced once at startup.
func TestUS3_BFFDevOperator(t *testing.T) {
	env := setupBFFDevOperatorTestEnv(t)

	require.Equal(t, 1, devOperatorAnnouncementCount(env.logs),
		"relaxed dev-operator mode must be announced exactly once at startup")

	resp, err := http.Get(env.baseURL + "/api/me")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var body map[string]string
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	require.Equal(t, devOperatorName, body["name"])
	require.Equal(t, devOperatorEmail, body["email"])

	require.Equal(t, 1, devOperatorAnnouncementCount(env.logs),
		"startup announcement must not repeat on request handling")
}
