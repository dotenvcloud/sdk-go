//go:build integration

package dotenv_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	dotenv "github.com/dotenvcloud/sdk-go"
)

const (
	testIntegrationProjectKey = "integration-project-key"
	testIntegrationPlaintext  = "DATABASE_URL=postgres://localhost/app"
	testIntegrationProject    = "test-project"
	testIntegrationTarget     = "production"
	testIntegrationEnv        = "web"
	testIntegrationTotal      = 5
	testIntegrationPerPage    = 2

	testKeyData       = "data"
	testKeyAttributes = "attributes"
	testKeyName       = "name"
	testKeySlug       = "slug"
	testKeyEncrypted  = "encrypted"
	testKeyType       = "type"
)

func TestIntegration_FullWorkflow(t *testing.T) {
	ciphertext, err := dotenv.EncryptWithProjectKey(testIntegrationPlaintext, testIntegrationProjectKey)
	require.NoError(t, err)

	server := createIntegrationServer(t, ciphertext)
	defer server.Close()

	client := newIntegrationClient(server)
	ctx := context.Background()

	orgs, resp, err := client.Organizations.List(ctx, nil)
	closeBody(resp)
	require.NoError(t, err)
	require.Len(t, orgs, 1)

	org, resp, err := client.Organizations.Get(ctx, orgs[0].Slug)
	closeBody(resp)
	require.NoError(t, err)
	assert.Equal(t, orgs[0].ID, org.ID)

	projects, resp, err := client.Projects.List(ctx, nil)
	closeBody(resp)
	require.NoError(t, err)
	require.Len(t, projects, 2)

	project, resp, err := client.Projects.Get(ctx, projects[0].Slug)
	closeBody(resp)
	require.NoError(t, err)
	assert.Equal(t, projects[0].ID, project.ID)

	envs, resp, err := client.Environments.List(ctx, project.Slug, testIntegrationTarget, nil)
	closeBody(resp)
	require.NoError(t, err)
	assert.Len(t, envs, 2)

	key, resp, err := client.Encryption.GetEncryptionKey(ctx, project.Slug)
	closeBody(resp)
	require.NoError(t, err)
	assert.Equal(t, testIntegrationProjectKey, key.Key)

	secrets, resp, err := client.Secrets.GetProjectSecrets(ctx, project.Slug, testIntegrationTarget, testIntegrationEnv)
	closeBody(resp)
	require.NoError(t, err)
	require.NotEmpty(t, secrets.Data.Attributes.Levels)

	for name, level := range secrets.Data.Attributes.Levels {
		decrypted, err := dotenv.DecryptWithProjectKey(level.Content, key.Key)
		require.NoError(t, err, name)
		assert.Equal(t, testIntegrationPlaintext, decrypted, name)
	}
}

func TestIntegration_ConcurrentRequests(t *testing.T) {
	server := createIntegrationServer(t, "")
	defer server.Close()

	client := newIntegrationClient(server)
	ctx := context.Background()

	var wg sync.WaitGroup
	errChan := make(chan error, 10)

	for range 10 {
		wg.Go(func() {
			_, resp, err := client.Organizations.List(ctx, nil)
			closeBody(resp)
			if err != nil {
				errChan <- err
			}
		})
	}

	wg.Wait()
	close(errChan)

	for err := range errChan {
		t.Errorf("concurrent request failed: %v", err)
	}
}

func TestIntegration_Pagination(t *testing.T) {
	server := createPaginationServer(t)
	defer server.Close()

	client := newIntegrationClient(server)
	ctx := context.Background()

	opts := &dotenv.ListOptions{Page: 1, PerPage: testIntegrationPerPage}
	var all []*dotenv.Project
	for {
		projects, resp, err := client.Projects.List(ctx, opts)
		closeBody(resp)
		require.NoError(t, err)

		all = append(all, projects...)
		if len(projects) < opts.PerPage {
			break
		}
		opts.Page++
	}

	assert.Len(t, all, testIntegrationTotal)
}

func TestIntegration_ErrorHandling(t *testing.T) {
	tests := []struct {
		name         string
		handler      func(t *testing.T, hits int32, w http.ResponseWriter)
		check        func(t *testing.T, err error)
		expectedHits int
	}{
		{
			name: "rate limit is retried then surfaced",
			handler: func(t *testing.T, _ int32, w http.ResponseWriter) {
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(http.StatusTooManyRequests)
				writeBody(t, w, `{"message": "Rate limit exceeded"}`)
			},
			check: func(t *testing.T, err error) {
				assert.True(t, dotenv.IsRateLimited(err), "got %v", err)
			},
			expectedHits: dotenv.DefaultRetryConfig.MaxRetries + 1,
		},
		{
			name: "server error recovers after retry",
			handler: func(t *testing.T, hits int32, w http.ResponseWriter) {
				if hits < 3 {
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				writeBody(t, w, `{"data": []}`)
			},
			check: func(t *testing.T, err error) {
				assert.NoError(t, err)
			},
			expectedHits: 3,
		},
		{
			name: "validation error is not retried",
			handler: func(t *testing.T, _ int32, w http.ResponseWriter) {
				w.WriteHeader(http.StatusUnprocessableEntity)
				writeBody(t, w, `{"message": "Validation failed"}`)
			},
			check: func(t *testing.T, err error) {
				var apiErr *dotenv.ErrorResponse
				require.True(t, errors.As(err, &apiErr), "got %v", err)
				assert.Equal(t, http.StatusUnprocessableEntity, apiErr.Response.StatusCode)
			},
			expectedHits: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var hits atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", testContentType)
				tt.handler(t, hits.Add(1), w)
			}))
			defer server.Close()

			_, resp, err := newTestClient(server).Organizations.List(context.Background(), nil)
			closeBody(resp)

			tt.check(t, err)
			assert.Equal(t, tt.expectedHits, int(hits.Load()))
		})
	}
}

func TestIntegration_Timeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, resp, err := newTestClient(server).Organizations.List(ctx, nil)
	closeBody(resp)
	require.Error(t, err)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

func newIntegrationClient(server *httptest.Server) *dotenv.Client {
	return dotenv.NewClient(
		dotenv.WithAPIKey(testAPIKey),
		dotenv.WithBaseURL(server.URL),
		dotenv.WithOrganization(testOrgULID),
	)
}

func integrationResource(resourceType, id string, attributes map[string]interface{}) map[string]interface{} {
	return map[string]interface{}{testKeyType: resourceType, "id": id, testKeyAttributes: attributes}
}

func integrationProject(n int) map[string]interface{} {
	return integrationResource("projects", fmt.Sprintf("proj-%d", n), map[string]interface{}{
		testKeyName: fmt.Sprintf("Project %d", n),
		testKeySlug: fmt.Sprintf("project-%d", n),
	})
}

func integrationOrganization() map[string]interface{} {
	return integrationResource(testTypeOrganizations, testOrgID, map[string]interface{}{
		"ulid":      testOrgULID,
		testKeyName: testOrgName,
		testKeySlug: testOrgSlug,
		"status":    testStatusActive,
	})
}

func createIntegrationServer(t *testing.T, ciphertext string) *httptest.Server {
	t.Helper()
	orgPrefix := "/api/v1/" + testOrgULID
	projectPrefix := orgPrefix + "/" + testIntegrationProject
	keyContent := fmt.Sprintf(`{"key":{"managed":"server","key":%q}}`, testIntegrationProjectKey)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/organizations", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(t, w, map[string]interface{}{testKeyData: []interface{}{integrationOrganization()}})
	})
	mux.HandleFunc("GET /api/v1/organizations/"+testOrgSlug, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(t, w, map[string]interface{}{testKeyData: integrationOrganization()})
	})
	mux.HandleFunc("GET "+orgPrefix+"/projects", func(w http.ResponseWriter, _ *http.Request) {
		first := integrationResource("projects", "proj-1", map[string]interface{}{testKeySlug: testIntegrationProject})
		writeJSON(t, w, map[string]interface{}{testKeyData: []interface{}{first, integrationProject(2)}})
	})
	mux.HandleFunc("GET "+projectPrefix, func(w http.ResponseWriter, _ *http.Request) {
		data := integrationResource("projects", "proj-1", map[string]interface{}{testKeySlug: testIntegrationProject})
		writeJSON(t, w, map[string]interface{}{testKeyData: data})
	})
	mux.HandleFunc("GET "+projectPrefix+"/"+testIntegrationTarget+"/environments", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(t, w, map[string]interface{}{testKeyData: []interface{}{
			integrationResource("environments", "env-1", map[string]interface{}{testKeySlug: testIntegrationEnv}),
			integrationResource("environments", "env-2", map[string]interface{}{testKeySlug: "worker"}),
		}})
	})
	mux.HandleFunc("GET "+projectPrefix+"/encryption-key", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(t, w, map[string]interface{}{
			testKeyData: integrationResource("encryption_keys", "key-1", map[string]interface{}{testFieldContent: keyContent}),
		})
	})
	secretsPath := projectPrefix + "/" + testIntegrationTarget + "/" + testIntegrationEnv + "/secrets"
	mux.HandleFunc("GET "+secretsPath, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(t, w, map[string]interface{}{testKeyData: map[string]interface{}{
			testKeyType: "secrets",
			testKeyAttributes: map[string]interface{}{
				testKeyEncrypted: true,
				"levels": map[string]interface{}{
					testIntegrationEnv: map[string]interface{}{testKeyEncrypted: true, testFieldContent: ciphertext},
				},
			},
		}})
	})

	return httptest.NewServer(contentTypeJSON(mux))
}

func createPaginationServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/"+testOrgULID+"/projects", func(w http.ResponseWriter, r *http.Request) {
		page, err := strconv.Atoi(r.URL.Query().Get("page"))
		if err != nil || page < 1 {
			page = 1
		}
		perPage, err := strconv.Atoi(r.URL.Query().Get("per_page"))
		if err != nil || perPage < 1 {
			perPage = testIntegrationTotal
		}

		data := []interface{}{}
		for n := (page-1)*perPage + 1; n <= min(page*perPage, testIntegrationTotal); n++ {
			data = append(data, integrationProject(n))
		}
		writeJSON(t, w, map[string]interface{}{testKeyData: data})
	})

	return httptest.NewServer(contentTypeJSON(mux))
}

func contentTypeJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", testContentType)
		next.ServeHTTP(w, r)
	})
}
