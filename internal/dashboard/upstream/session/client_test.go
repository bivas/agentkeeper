package session

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/dashboard/domain"
	"github.com/bivas/agentkeeper/internal/dashboard/identity"
	"github.com/bivas/agentkeeper/internal/dashboard/upstream"
	"github.com/bivas/agentkeeper/pkg/httpmw"
)

const testClientID = "11111111-1111-1111-1111-111111111111"

const testListAPIKeysJSON = `{
  "keys": [
    {
      "id": "22222222-2222-2222-2222-222222222222",
      "client_id": "11111111-1111-1111-1111-111111111111",
      "key_prefix": "ak_live_abc",
      "status": "active",
      "created_at": "2026-06-22T10:00:00Z"
    }
  ]
}`

func newTestClient(t *testing.T, url string, countCfg CountConfig) *Client {
	t.Helper()
	return NewClient(
		url,
		5*time.Second,
		countCfg,
		identity.DownstreamHeaders{
			NameHeader:  httpmw.DefaultOperatorNameHeader,
			EmailHeader: httpmw.DefaultOperatorEmailHeader,
		},
		zap.NewNop(),
		traceNoop.Tracer{},
		nil,
	)
}

func TestListAPIKeys_Success_DecodesKeyPrefixOnly(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/v1/api-keys", r.URL.Path)
		assert.Equal(t, testClientID, r.URL.Query().Get("client_id"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, testListAPIKeysJSON)
	}))
	defer srv.Close()

	keys, err := newTestClient(t, srv.URL, CountConfig{}).ListAPIKeys(context.Background(), testClientID)
	require.NoError(t, err)
	require.Len(t, keys, 1)
	assert.Equal(t, "22222222-2222-2222-2222-222222222222", keys[0].ID)
	assert.Equal(t, testClientID, keys[0].ClientID)
	assert.Equal(t, "ak_live_abc", keys[0].KeyPrefix)
	assert.Equal(t, "active", keys[0].Status)
	assert.Equal(t, "2026-06-22T10:00:00Z", keys[0].CreatedAt)
}

func TestListAPIKeys_Non2xx_ReturnsTypedError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	_, err := newTestClient(t, srv.URL, CountConfig{}).ListAPIKeys(context.Background(), testClientID)
	require.Error(t, err)
	assert.ErrorIs(t, err, upstream.ErrUpstreamUnavailable)
}

type sessionRequest struct {
	start  time.Time
	end    time.Time
	cursor string
}

func TestCountActiveSessions_MandatoryStartEndAndWindowIteration(t *testing.T) {
	fixedNow := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)
	lookback := 336 * time.Hour
	window := 168 * time.Hour

	var requests []sessionRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v1/sessions", r.URL.Path)
		q := r.URL.Query()
		assert.Equal(t, testClientID, q.Get("client_id"))
		assert.Equal(t, "active", q.Get("status"))
		assert.Equal(t, "50", q.Get("limit"))

		startStr := q.Get("start")
		endStr := q.Get("end")
		require.NotEmpty(t, startStr, "start is mandatory on every page")
		require.NotEmpty(t, endStr, "end is mandatory on every page")

		start, err := time.Parse(time.RFC3339Nano, startStr)
		if err != nil {
			start, err = time.Parse(time.RFC3339, startStr)
		}
		require.NoError(t, err)
		end, err := time.Parse(time.RFC3339Nano, endStr)
		if err != nil {
			end, err = time.Parse(time.RFC3339, endStr)
		}
		require.NoError(t, err)
		assert.True(t, start.Location() == time.UTC || startStr == start.UTC().Format(time.RFC3339))
		assert.True(t, end.Sub(start) <= 7*24*time.Hour, "window span must be ≤ 7 days")

		requests = append(requests, sessionRequest{
			start:  start.UTC(),
			end:    end.UTC(),
			cursor: q.Get("cursor"),
		})

		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"sessions":[{"sessionId":"s1"}],"nextCursor":""}`)
	}))
	defer srv.Close()

	client := newTestClient(t, srv.URL, CountConfig{
		Lookback: lookback,
		Window:   window,
		MaxPages: 20,
	})
	client.now = func() time.Time { return fixedNow }

	count, capped, err := client.CountActiveSessions(context.Background(), testClientID)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
	assert.True(t, capped, "oldest window with active rows must set capped=true")

	require.Len(t, requests, 2)
	assert.Equal(t, fixedNow, requests[0].end)
	assert.Equal(t, fixedNow.Add(-window), requests[0].start)
	assert.Equal(t, requests[0].start, requests[1].end)
	assert.Equal(t, fixedNow.Add(-lookback), requests[1].start)
}

func TestCountActiveSessions_SumsAcrossWindowsAndPages(t *testing.T) {
	fixedNow := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)
	window := 168 * time.Hour

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		end, err := time.Parse(time.RFC3339, r.URL.Query().Get("end"))
		require.NoError(t, err)
		cursor := r.URL.Query().Get("cursor")

		w.Header().Set("Content-Type", "application/json")
		if !end.Equal(fixedNow) {
			_, _ = io.WriteString(w, `{"sessions":[],"nextCursor":""}`)
			return
		}
		switch cursor {
		case "":
			_, _ = io.WriteString(w, `{"sessions":[{"sessionId":"a"},{"sessionId":"b"}],"nextCursor":"page1"}`)
		case "page1":
			_, _ = io.WriteString(w, `{"sessions":[{"sessionId":"c"}],"nextCursor":""}`)
		default:
			_, _ = io.WriteString(w, `{"sessions":[],"nextCursor":""}`)
		}
	}))
	defer srv.Close()

	client := newTestClient(t, srv.URL, CountConfig{
		Lookback: 336 * time.Hour,
		Window:   window,
		MaxPages: 20,
	})
	client.now = func() time.Time { return fixedNow }

	count, capped, err := client.CountActiveSessions(context.Background(), testClientID)
	require.NoError(t, err)
	assert.Equal(t, 3, count)
	assert.False(t, capped)
}

func TestCountActiveSessions_CappedOnPageCap(t *testing.T) {
	fixedNow := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"sessions":[{"sessionId":"a"}],"nextCursor":"more"}`)
	}))
	defer srv.Close()

	client := newTestClient(t, srv.URL, CountConfig{
		Lookback: 168 * time.Hour,
		Window:   168 * time.Hour,
		MaxPages: 1,
	})
	client.now = func() time.Time { return fixedNow }

	count, capped, err := client.CountActiveSessions(context.Background(), testClientID)
	require.NoError(t, err)
	assert.Equal(t, 1, count)
	assert.True(t, capped)
}

func TestCountActiveSessions_DownstreamError(t *testing.T) {
	fixedNow := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()

	client := newTestClient(t, srv.URL, CountConfig{
		Lookback: 168 * time.Hour,
		Window:   168 * time.Hour,
		MaxPages: 20,
	})
	client.now = func() time.Time { return fixedNow }

	_, _, err := client.CountActiveSessions(context.Background(), testClientID)
	require.Error(t, err)
	assert.ErrorIs(t, err, upstream.ErrUpstreamRejected)
}

func TestCountActiveSessions_EmptyWindows(t *testing.T) {
	fixedNow := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"sessions":[],"nextCursor":""}`)
	}))
	defer srv.Close()

	client := newTestClient(t, srv.URL, CountConfig{
		Lookback: 168 * time.Hour,
		Window:   168 * time.Hour,
		MaxPages: 20,
	})
	client.now = func() time.Time { return fixedNow }

	count, capped, err := client.CountActiveSessions(context.Background(), testClientID)
	require.NoError(t, err)
	assert.Equal(t, 0, count)
	assert.False(t, capped)
}

func TestListAPIKeys_ResponseHasNoKeyField(t *testing.T) {
	body := testListAPIKeysJSON
	assert.NotContains(t, body, `"key"`)
	var keys []domain.APIKeySummary
	require.NoError(t, json.Unmarshal([]byte(`[{"id":"x","clientId":"y","keyPrefix":"p","status":"active","createdAt":"2026-01-01T00:00:00Z"}]`), &keys))
}

func TestCountActiveSessions_AllRequestsUseRFC3339UTC(t *testing.T) {
	fixedNow := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)
	var rawQueries []url.Values

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rawQueries = append(rawQueries, r.URL.Query())
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"sessions":[],"nextCursor":""}`)
	}))
	defer srv.Close()

	client := newTestClient(t, srv.URL, CountConfig{
		Lookback: 168 * time.Hour,
		Window:   168 * time.Hour,
		MaxPages: 20,
	})
	client.now = func() time.Time { return fixedNow }

	_, _, err := client.CountActiveSessions(context.Background(), testClientID)
	require.NoError(t, err)
	require.NotEmpty(t, rawQueries)

	for _, q := range rawQueries {
		for _, field := range []string{"start", "end"} {
			val := q.Get(field)
			require.NotEmpty(t, val)
			parsed, parseErr := time.Parse(time.RFC3339Nano, val)
			if parseErr != nil {
				parsed, parseErr = time.Parse(time.RFC3339, val)
			}
			require.NoError(t, parseErr)
			assert.True(t, parsed.Location() == time.UTC || strings.HasSuffix(val, "Z"))
		}
	}
}

func TestCountActiveSessions_ConsecutiveNonOverlappingWindows(t *testing.T) {
	fixedNow := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)
	window := 168 * time.Hour
	lookback := 504 * time.Hour

	type windowBounds struct{ start, end time.Time }
	var windows []windowBounds

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start, _ := time.Parse(time.RFC3339, r.URL.Query().Get("start"))
		end, _ := time.Parse(time.RFC3339, r.URL.Query().Get("end"))
		if r.URL.Query().Get("cursor") == "" {
			windows = append(windows, windowBounds{start: start.UTC(), end: end.UTC()})
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"sessions":[],"nextCursor":""}`)
	}))
	defer srv.Close()

	client := newTestClient(t, srv.URL, CountConfig{
		Lookback: lookback,
		Window:   window,
		MaxPages: 20,
	})
	client.now = func() time.Time { return fixedNow }

	_, _, err := client.CountActiveSessions(context.Background(), testClientID)
	require.NoError(t, err)
	require.Len(t, windows, 3)

	for i := 1; i < len(windows); i++ {
		assert.Equal(t, windows[i].end, windows[i-1].start, "windows must be consecutive and non-overlapping")
	}
}

func TestCountActiveSessions_TransportError(t *testing.T) {
	client := newTestClient(t, "http://127.0.0.1:1", CountConfig{
		Lookback: 168 * time.Hour,
		Window:   168 * time.Hour,
		MaxPages: 20,
	})
	client.now = func() time.Time { return time.Now().UTC() }

	_, _, err := client.CountActiveSessions(context.Background(), testClientID)
	require.Error(t, err)
	assert.ErrorIs(t, err, upstream.ErrUpstreamUnavailable)
}

func TestListAPIKeys_ForwardsClientIDQuery(t *testing.T) {
	var gotQuery url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"keys":[]}`)
	}))
	defer srv.Close()

	_, err := newTestClient(t, srv.URL, CountConfig{}).ListAPIKeys(context.Background(), testClientID)
	require.NoError(t, err)
	assert.Equal(t, testClientID, gotQuery.Get("client_id"))
}

func TestCountActiveSessions_MultipleWindowsSum(t *testing.T) {
	fixedNow := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)
	window := 168 * time.Hour
	lookback := 336 * time.Hour

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		end, _ := time.Parse(time.RFC3339, r.URL.Query().Get("end"))
		count := 1
		if end.Equal(fixedNow.Add(-window)) {
			count = 2
		}
		sessions := make([]string, count)
		for i := range sessions {
			sessions[i] = fmt.Sprintf(`{"sessionId":"s%d"}`, i)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, fmt.Sprintf(`{"sessions":[%s],"nextCursor":""}`, strings.Join(sessions, ",")))
	}))
	defer srv.Close()

	client := newTestClient(t, srv.URL, CountConfig{
		Lookback: lookback,
		Window:   window,
		MaxPages: 20,
	})
	client.now = func() time.Time { return fixedNow }

	count, capped, err := client.CountActiveSessions(context.Background(), testClientID)
	require.NoError(t, err)
	assert.Equal(t, 3, count)
	assert.True(t, capped)
}

const (
	testKeyID        = "22222222-2222-2222-2222-222222222222"
	testRawAPIKey    = "agk_deadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef"
	testKeyPrefix    = "deadbeef"
	testRawSecret    = "cred-secret-raw-once-value-xyz"
	testCredentialID = "33333333-3333-3333-3333-333333333333"
)

func TestCreateAPIKey_Success_DecodesRawKey(t *testing.T) {
	expires := "2026-12-31T00:00:00Z"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/v1/api-keys", r.URL.Path)

		var body createAPIKeyWireRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, testClientID, body.ClientID)
		require.NotNil(t, body.ExpiresAt)
		assert.Equal(t, expires, *body.ExpiresAt)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, fmt.Sprintf(`{
			"id": %q,
			"client_id": %q,
			"key": %q,
			"key_prefix": %q,
			"status": "active",
			"created_at": "2026-06-22T10:00:00Z",
			"expires_at": %q
		}`, testKeyID, testClientID, testRawAPIKey, testKeyPrefix, expires))
	}))
	defer srv.Close()

	created, err := newTestClient(t, srv.URL, CountConfig{}).CreateAPIKey(
		context.Background(), testClientID, &expires,
	)
	require.NoError(t, err)
	assert.Equal(t, testKeyID, created.ID)
	assert.Equal(t, testClientID, created.ClientID)
	assert.Equal(t, testRawAPIKey, created.Key)
	assert.Equal(t, testKeyPrefix, created.KeyPrefix)
	assert.Equal(t, "active", created.Status)
}

func TestCreateAPIKey_Non2xx_ReturnsTypedError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
	}))
	defer srv.Close()

	_, err := newTestClient(t, srv.URL, CountConfig{}).CreateAPIKey(context.Background(), testClientID, nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, upstream.ErrUpstreamConflict)
}

func TestRevokeAPIKey_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/v1/api-keys/"+testKeyID, r.URL.Path)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	err := newTestClient(t, srv.URL, CountConfig{}).RevokeAPIKey(context.Background(), testKeyID)
	require.NoError(t, err)
}

func TestRevokeAPIKey_NotFound_ReturnsTypedError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	err := newTestClient(t, srv.URL, CountConfig{}).RevokeAPIKey(context.Background(), testKeyID)
	require.Error(t, err)
	assert.ErrorIs(t, err, upstream.ErrUpstreamNotFound)
}

func TestCreateCredential_Success_DecodesRawSecret(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/v1/credentials", r.URL.Path)

		var body createCredentialWireRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, testClientID, body.ClientID)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, fmt.Sprintf(`{
			"credentialId": %q,
			"clientId": %q,
			"secret": %q,
			"createdAt": "2026-06-22T10:00:00Z"
		}`, testCredentialID, testClientID, testRawSecret))
	}))
	defer srv.Close()

	created, err := newTestClient(t, srv.URL, CountConfig{}).CreateCredential(context.Background(), testClientID)
	require.NoError(t, err)
	assert.Equal(t, testCredentialID, created.CredentialID)
	assert.Equal(t, testClientID, created.ClientID)
	assert.Equal(t, testRawSecret, created.Secret)
}

func TestCreateCredential_Non2xx_ReturnsTypedError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	_, err := newTestClient(t, srv.URL, CountConfig{}).CreateCredential(context.Background(), testClientID)
	require.Error(t, err)
	assert.ErrorIs(t, err, upstream.ErrUpstreamUnavailable)
}

func TestRevokeClientSessions_Success_DecodesRevokedCount(t *testing.T) {
	const revokedCount = 3
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/v1/sessions/by-client/"+testClientID, r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, fmt.Sprintf(`{"clientId":%q,"revokedCount":%d}`, testClientID, revokedCount))
	}))
	defer srv.Close()

	result, err := newTestClient(t, srv.URL, CountConfig{}).RevokeClientSessions(context.Background(), testClientID)
	require.NoError(t, err)
	assert.Equal(t, testClientID, result.ClientID)
	assert.Equal(t, revokedCount, result.RevokedCount)
}

func TestRevokeClientSessions_ZeroCount_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, fmt.Sprintf(`{"clientId":%q,"revokedCount":0}`, testClientID))
	}))
	defer srv.Close()

	result, err := newTestClient(t, srv.URL, CountConfig{}).RevokeClientSessions(context.Background(), testClientID)
	require.NoError(t, err)
	assert.Equal(t, testClientID, result.ClientID)
	assert.Equal(t, 0, result.RevokedCount)
}

func TestRevokeClientSessions_Non2xx_ReturnsTypedError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	_, err := newTestClient(t, srv.URL, CountConfig{}).RevokeClientSessions(context.Background(), testClientID)
	require.Error(t, err)
	assert.ErrorIs(t, err, upstream.ErrUpstreamUnavailable)
}
