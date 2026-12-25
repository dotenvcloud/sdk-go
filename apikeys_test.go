package dotenv_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	dotenv "github.com/dotenvcloud/sdk-go"
)

const (
	apiKeysOrg            = "01htest0000000000000000000"
	testAbilitySecretRead = "secret:read"
	testAPIKeyName        = "CI key"
	testExpirationCustom  = "custom"
)

func TestAPIKeysService_List(t *testing.T) {
	var gotPath, gotMethod string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotMethod = r.URL.Path, r.Method
		w.Header().Set("Content-Type", "application/json")
		// Flat ApiTokenResource shape (id is a string).
		_, _ = w.Write([]byte(`{"data":[
			{"id":"7","name":"CI key","abilities":["secret:read"],"created_at":"2024-01-01T00:00:00Z"}
		]}`))
	}))
	defer server.Close()

	keys, resp, err := newTestClient(server).APIKeys.List(context.Background(), apiKeysOrg)
	require.NoError(t, err)
	if resp != nil {
		_ = resp.Body.Close()
	}

	assert.Equal(t, http.MethodGet, gotMethod)
	assert.Equal(t, "/api/v1/organizations/"+apiKeysOrg+"/api-keys", gotPath)
	require.Len(t, keys, 1)
	assert.Equal(t, "7", keys[0].ID)
	assert.Equal(t, "CI key", keys[0].Name)
	assert.Equal(t, []string{testAbilitySecretRead}, keys[0].Abilities)
}

func TestAPIKeysService_Create(t *testing.T) {
	var gotPath, gotMethod string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotMethod = r.URL.Path, r.Method
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		// store() returns a flat {token:{...}} object.
		_, _ = w.Write([]byte(`{"token":{"name":"CI key","token":"dotenv_abc123","abilities":["secret:read"],"expires_at":null},"message":"ok"}`))
	}))
	defer server.Close()

	out, resp, err := newTestClient(server).APIKeys.Create(context.Background(), apiKeysOrg, dotenv.APIKeyCreateRequest{
		Name:      "CI key",
		Abilities: []string{testAbilitySecretRead},
	})
	require.NoError(t, err)
	if resp != nil {
		_ = resp.Body.Close()
	}

	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/api/v1/organizations/"+apiKeysOrg+"/api-keys", gotPath)
	assert.Equal(t, "dotenv_abc123", out.Token)
	require.NotNil(t, out.APIKey)
	assert.Equal(t, "CI key", out.Name)
	assert.Equal(t, []string{testAbilitySecretRead}, out.Abilities)
}

func TestAPIKeysService_Update(t *testing.T) {
	var gotPath, gotMethod string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotMethod = r.URL.Path, r.Method
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"id":"7","name":"Renamed","abilities":["secret:read"],"created_at":"2024-01-01T00:00:00Z"}}`))
	}))
	defer server.Close()

	key, resp, err := newTestClient(server).APIKeys.Update(context.Background(), apiKeysOrg, "7", dotenv.APIKeyUpdateRequest{Name: "Renamed"})
	require.NoError(t, err)
	if resp != nil {
		_ = resp.Body.Close()
	}

	assert.Equal(t, http.MethodPut, gotMethod)
	assert.Equal(t, "/api/v1/organizations/"+apiKeysOrg+"/api-keys/7", gotPath)
	assert.Equal(t, "7", key.ID)
	assert.Equal(t, "Renamed", key.Name)
}

func TestAPIKeysService_Delete(t *testing.T) {
	var gotPath, gotMethod string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotMethod = r.URL.Path, r.Method
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	resp, err := newTestClient(server).APIKeys.Delete(context.Background(), apiKeysOrg, "7")
	require.NoError(t, err)
	if resp != nil {
		_ = resp.Body.Close()
	}

	assert.Equal(t, http.MethodDelete, gotMethod)
	assert.Equal(t, "/api/v1/organizations/"+apiKeysOrg+"/api-keys/7", gotPath)
}

func TestAPIKeysService_Rotate(t *testing.T) {
	var gotPath, gotMethod string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotMethod = r.URL.Path, r.Method
		w.Header().Set("Content-Type", "application/json")
		// ApiTokenCreationResource shape: {data:{token, api_key:{...}}}.
		_, _ = w.Write([]byte(`{"data":{"token":"dotenv_new456","api_key":` +
			`{"id":"7","name":"CI key","abilities":["secret:read"],"created_at":"2024-01-01T00:00:00Z"}}}`))
	}))
	defer server.Close()

	out, resp, err := newTestClient(server).APIKeys.Rotate(context.Background(), apiKeysOrg, "7")
	require.NoError(t, err)
	if resp != nil {
		_ = resp.Body.Close()
	}

	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/api/v1/organizations/"+apiKeysOrg+"/api-keys/7/rotate", gotPath)
	assert.Equal(t, "dotenv_new456", out.Token)
	assert.Equal(t, "7", out.ID)
	require.NotNil(t, out.APIKey)
	assert.Equal(t, "CI key", out.Name)
}

func TestAPIKeysService_ErrorResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"insufficient_permissions","message":"Insufficient permissions"}`))
	}))
	defer server.Close()

	_, resp, err := newTestClient(server).APIKeys.List(context.Background(), apiKeysOrg)
	closeBody(resp)
	assert.Error(t, err)
}

func captureAPIKeyBody(t *testing.T, status int, response string, got map[string]any) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(response))
	}))
}

func TestAPIKeysService_Create_Expiration(t *testing.T) {
	expiresAt := time.Date(2030, 1, 2, 0, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		expiresAt *time.Time
		want      any
	}{
		"with expires_at":    {&expiresAt, testExpirationCustom},
		"without expires_at": {nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			got := map[string]any{}
			server := captureAPIKeyBody(t, http.StatusCreated, `{"token":{"name":"CI key","token":"dotenv_abc123"}}`, got)
			defer server.Close()

			_, resp, err := newTestClient(server).APIKeys.Create(context.Background(), apiKeysOrg, dotenv.APIKeyCreateRequest{
				Name: testAPIKeyName, Abilities: []string{testAbilitySecretRead}, ExpiresAt: tc.expiresAt,
			})
			require.NoError(t, err)
			closeBody(resp)

			assert.Equal(t, tc.want, got["expiration"])
			if tc.expiresAt != nil {
				assert.Equal(t, "2030-01-02T00:00:00Z", got["expires_at"])
			} else {
				assert.NotContains(t, got, "expires_at")
			}
		})
	}
}

func TestAPIKeysService_Update_Expiration(t *testing.T) {
	expiresAt := time.Date(2030, 1, 2, 0, 0, 0, 0, time.UTC)
	got := map[string]any{}
	server := captureAPIKeyBody(t, http.StatusOK, `{"data":{"id":"7","name":"CI key"}}`, got)
	defer server.Close()

	_, resp, err := newTestClient(server).APIKeys.Update(
		context.Background(), apiKeysOrg, "7", dotenv.APIKeyUpdateRequest{ExpiresAt: &expiresAt},
	)
	require.NoError(t, err)
	closeBody(resp)

	assert.Equal(t, map[string]any{"expiration": testExpirationCustom, "expires_at": "2030-01-02T00:00:00Z"}, got)
}
