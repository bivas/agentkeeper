//go:build system

package system

import (
	"fmt"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// T205: Concurrent soft-delete + path-rule-grant must not leave a path rule
// on a deleted client. The FOR UPDATE lock on the client row in Grant
// serializes with the UPDATE in Delete, eliminating the TOCTOU window.
// Delete also purges path_rules in the same CTE as a defense-in-depth measure.
func TestRace_ConcurrentDeleteAndGrant_NoPathRuleOnDeletedClient(t *testing.T) {
	env := setupAdminTestEnv(t)
	const iterations = 10

	for i := 0; i < iterations; i++ {
		t.Run(fmt.Sprintf("iteration_%d", i), func(t *testing.T) {
			client := createTestClient(t, env, fmt.Sprintf("race-client-%d", i))

			var wg sync.WaitGroup
			wg.Add(2)

			var deleteStatus atomic.Int32
			var grantStatus atomic.Int32

			go func() {
				defer wg.Done()
				resp := env.del(t, "/v1/clients/"+client.ID)
				deleteStatus.Store(int32(resp.StatusCode))
				_, _ = io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
			}()

			go func() {
				defer wg.Done()
				resp := env.postJSON(t, "/v1/clients/"+client.ID+"/path-rules", map[string]interface{}{
					"pattern":   fmt.Sprintf("race/%d/secret", i),
					"createdBy": "tester",
				})
				grantStatus.Store(int32(resp.StatusCode))
				_, _ = io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
			}()

			wg.Wait()

			profileResp := env.get(t, "/v1/clients/"+client.ID)
			require.Equal(t, http.StatusOK, profileResp.StatusCode)
			profile := decodeBody[adminProfileResp](t, profileResp)

			if profile.Status == "deleted" {
				assert.Empty(t, profile.PathRules,
					"deleted client must not have path rules (delete=%d, grant=%d)",
					deleteStatus.Load(), grantStatus.Load())
			}
		})
	}
}
