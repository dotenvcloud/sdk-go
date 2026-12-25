package dotenv_test

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	dotenv "github.com/dotenvcloud/sdk-go"
)

func TestPathSegments_AreEscaped(t *testing.T) {
	var gotRawPath string
	client, server := newOrgTestServer(func(w http.ResponseWriter, r *http.Request) {
		gotRawPath = r.URL.EscapedPath()
		w.Header().Set("Content-Type", "application/json")
		writeBody(t, w, `{"data":{}}`)
	})
	defer server.Close()

	_, resp, err := client.Secrets.GetProjectSecrets(context.Background(), "my proj", "prod+eu", "grün")
	require.NoError(t, err)
	closeBody(resp)

	assert.Equal(t, "/api/v1/test-org/my%20proj/prod+eu/gr%C3%BCn/secrets", gotRawPath)
}

func newRejectingServer(t *testing.T) (client *dotenv.Client, requests *atomic.Int32) {
	t.Helper()
	requests = &atomic.Int32{}
	client, server := newOrgTestServer(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		writeBody(t, w, `{}`)
	})
	t.Cleanup(server.Close)
	return client, requests
}

func requireValidationError(t *testing.T, err error) {
	t.Helper()
	var verr *dotenv.ErrValidation
	require.True(t, errors.As(err, &verr), "want *ErrValidation, got %T: %v", err, err)
}

func TestPathSegments_RejectUnsafeSegments(t *testing.T) {
	for _, segment := range []string{"", ".", "..", "app/prod", `a\b`, "app%2Fprod", "5?force=1", "c?d", "e#f"} {
		t.Run(segment, func(t *testing.T) {
			client, requests := newRejectingServer(t)

			resp, err := client.Targets.Delete(context.Background(), testProject, segment)
			closeBody(resp)

			requireValidationError(t, err)
			assert.Zero(t, requests.Load(), "request must not reach the server")
		})
	}
}

func TestPathSegments_RejectedInEveryService(t *testing.T) {
	ctx := context.Background()
	calls := map[string]func(c *dotenv.Client) (*http.Response, error){
		"projects": func(c *dotenv.Client) (*http.Response, error) {
			_, resp, err := c.Projects.Get(ctx, "..")
			return resp, err
		},
		"targets": func(c *dotenv.Client) (*http.Response, error) {
			_, resp, err := c.Targets.Get(ctx, testProject, ".")
			return resp, err
		},
		"environments": func(c *dotenv.Client) (*http.Response, error) {
			return c.Environments.Delete(ctx, testProject, testTarget, "")
		},
		"secrets": func(c *dotenv.Client) (*http.Response, error) {
			_, resp, err := c.Secrets.GetProjectSecrets(ctx, "a/b", "", "")
			return resp, err
		},
		"secret versions": func(c *dotenv.Client) (*http.Response, error) {
			_, resp, err := c.SecretVersions.Get(ctx, "5?force=1")
			return resp, err
		},
		"api keys": func(c *dotenv.Client) (*http.Response, error) {
			return c.APIKeys.Delete(ctx, "org", "a%2Fb")
		},
		"organizations": func(c *dotenv.Client) (*http.Response, error) {
			return c.Organizations.Delete(ctx, `a\b`)
		},
		"encryption": func(c *dotenv.Client) (*http.Response, error) {
			_, resp, err := c.Encryption.GetEncryptionKey(ctx, "..")
			return resp, err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			client, requests := newRejectingServer(t)

			resp, err := call(client)
			closeBody(resp)

			requireValidationError(t, err)
			assert.Zero(t, requests.Load(), "request must not reach the server")
		})
	}
}
