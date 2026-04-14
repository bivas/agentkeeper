//go:build system

package system

import (
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// T205: Concurrent soft-delete + path-rule-grant must not leave a path rule
// on a deleted client. The atomic SQL guards eliminate the TOCTOU window.
func TestRace_ConcurrentDeleteAndGrant_NoPathRuleOnDeletedClient(t *testing.T) {
	env := setupAdminTestEnv(t)
	const iterations = 10

	for i := 0; i < iterations; i++ {
		t.Run(fmt.Sprintf("iteration_%d", i), func(t *testing.T) {
			client := createTestClient(t, env, fmt.Sprintf("race-client-%d", i))

			var wg sync.WaitGroup
			wg.Add(2)

			var deleteStatus int
			var grantStatus int

			go func() {
				defer wg.Done()
				resp := env.del(t, "/v1/clients/"+client.ID)
				deleteStatus = resp.StatusCode
				resp.Body.Close()
			}()

			go func() {
				defer wg.Done()
				resp := env.postJSON(t, "/v1/clients/"+client.ID+"/path-rules", map[string]interface{}{
					"pattern":   fmt.Sprintf("race/%d/secret", i),
					"createdBy": "tester",
				})
				grantStatus = resp.StatusCode
				resp.Body.Close()
			}()

			wg.Wait()

			// After both operations complete, verify invariant:
			// if the client is deleted, no path rule should exist for it.
			profileResp := env.get(t, "/v1/clients/"+client.ID)
			require.Equal(t, http.StatusOK, profileResp.StatusCode)
			profile := decodeBody[adminProfileResp](t, profileResp)

			if profile.Status == "deleted" {
				assert.Empty(t, profile.PathRules,
					"deleted client must not have path rules (delete=%d, grant=%d)",
					deleteStatus, grantStatus)
			}
		})
	}
}
