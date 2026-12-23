package dotenv_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	dotenv "github.com/dotenvcloud/sdk-go"
)

const (
	testAPIKey            = "test-key"
	testContentType       = "application/json"
	testTypeOrganizations = "organizations"
	testOrgID             = "org-123"
	testOrgULID           = "01HQNWK1XQXQY1XQXQY1XQXQY1"
	testOrgName           = "Test Organization"
	testOrgSlug           = "test-org"
	testOtherOrgID        = "org-456"
	testOtherOrgSlug      = "another-org"
	testStatusActive      = "active"
	testPlanPro           = "pro"
	testRoleOwner         = "owner"
	testRoleMember        = "member"
	testMissingSlug       = "non-existent"
	testServerError       = "server error"

	testProject          = "myproj"
	testTarget           = "prod"
	testCiphertext       = "CIPHER"
	testNewCiphertext    = "NEWCIPHER"
	testKeyProof         = "PROOF"
	testLegacyProof      = "LEGACY"
	testV2Proof          = "v2:NEW"
	testSaltB64          = "U0FMVA=="
	testHistoryReEncrypt = "re_encrypt"
	testHistoryKeep      = "keep"
	testFieldContent     = "content"
	testManagedClient    = "client"
	testTypeSecrets      = "secrets"
	testLevelProject     = "project"
	testFieldProject     = "project"
)

func writeJSON(t testing.TB, w http.ResponseWriter, v any) {
	t.Helper()
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Errorf("encode response: %v", err)
	}
}

func writeBody(t testing.TB, w http.ResponseWriter, body string) {
	t.Helper()
	if _, err := w.Write([]byte(body)); err != nil {
		t.Errorf("write response: %v", err)
	}
}

func writeAPIError(t testing.TB, w http.ResponseWriter, status int) {
	t.Helper()
	writeJSON(t, w, dotenv.JSONAPIResponse{
		Errors: []dotenv.JSONAPIError{{
			Status: strconv.Itoa(status),
			Title:  http.StatusText(status),
			Detail: "Error occurred",
		}},
	})
}

func closeBody(resp *http.Response) {
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
}

func newTestClient(server *httptest.Server, opts ...dotenv.ClientOption) *dotenv.Client {
	base := []dotenv.ClientOption{dotenv.WithAPIKey(testAPIKey), dotenv.WithBaseURL(server.URL)}
	return dotenv.NewClient(append(base, opts...)...)
}

func newOrgTestServer(handler http.HandlerFunc) (*dotenv.Client, *httptest.Server) {
	server := httptest.NewServer(handler)
	return newTestClient(server, dotenv.WithOrganization(testOrgSlug)), server
}
