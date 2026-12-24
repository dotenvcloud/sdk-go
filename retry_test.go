package dotenv_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	dotenv "github.com/dotenvcloud/sdk-go"
)

const retryTestPath = "/api/v1/retry"

func useRetryConfig(t *testing.T, maxRetries int, wait time.Duration) {
	t.Helper()
	original := dotenv.DefaultRetryConfig
	t.Cleanup(func() { dotenv.DefaultRetryConfig = original })
	dotenv.DefaultRetryConfig.MaxRetries = maxRetries
	dotenv.DefaultRetryConfig.MinWaitTime = wait
	dotenv.DefaultRetryConfig.MaxWaitTime = wait
}

// dropConnections closes the connection without a response for the first n requests.
func dropConnections(t *testing.T, n int32, hits *atomic.Int32) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if hits.Add(1) <= n {
			conn, _, err := http.NewResponseController(w).Hijack()
			if err != nil {
				t.Errorf("hijack: %v", err)
				return
			}
			_ = conn.Close()
			return
		}
		writeBody(t, w, `{}`)
	}
}

func sendRetryRequest(t *testing.T, server *httptest.Server, method string, body any) error {
	t.Helper()
	// Fresh connections per attempt keep net/http's own request replay out of the picture.
	client := newTestClient(server, dotenv.WithHTTPClient(&http.Client{Transport: &http.Transport{DisableKeepAlives: true}}))
	ctx := context.Background()
	req, err := client.NewRequest(ctx, method, retryTestPath, body)
	require.NoError(t, err)
	resp, err := client.Do(ctx, req, nil)
	closeBody(resp)
	return err
}

func TestRetryNetworkErrorNotRetriedForPost(t *testing.T) {
	useRetryConfig(t, 3, time.Millisecond)
	var hits atomic.Int32
	server := httptest.NewServer(dropConnections(t, 1, &hits))
	defer server.Close()

	err := sendRetryRequest(t, server, http.MethodPost, nil)

	require.Error(t, err)
	assert.Equal(t, int32(1), hits.Load())
}

func TestRetryNetworkErrorRetriedForGet(t *testing.T) {
	useRetryConfig(t, 3, time.Millisecond)
	var hits atomic.Int32
	server := httptest.NewServer(dropConnections(t, 2, &hits))
	defer server.Close()

	err := sendRetryRequest(t, server, http.MethodGet, nil)

	require.NoError(t, err)
	assert.Equal(t, int32(3), hits.Load())
}

func TestRetryResendsIdenticalBody(t *testing.T) {
	useRetryConfig(t, 3, time.Millisecond)
	var (
		mu     sync.Mutex
		bodies []string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(data))
		attempt := len(bodies)
		mu.Unlock()
		if attempt < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		writeBody(t, w, `{}`)
	}))
	defer server.Close()

	err := sendRetryRequest(t, server, http.MethodDelete, map[string]string{"reason": "cleanup"})

	require.NoError(t, err)
	require.Len(t, bodies, 3)
	assert.Contains(t, bodies[0], `"reason":"cleanup"`)
	assert.Equal(t, bodies[0], bodies[1])
	assert.Equal(t, bodies[0], bodies[2])
}

func TestRetryFinalFailureKeepsServerErrorBody(t *testing.T) {
	useRetryConfig(t, 2, time.Millisecond)
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
		writeBody(t, w, `{"message": "maintenance in progress"}`)
	}))
	defer server.Close()

	err := sendRetryRequest(t, server, http.MethodGet, nil)

	require.Error(t, err)
	assert.Equal(t, int32(3), hits.Load())
	assert.True(t, strings.Contains(err.Error(), "maintenance in progress"), "got %v", err)
}

func TestRetryDoesNotSleepAfterLastAttempt(t *testing.T) {
	const wait = 200 * time.Millisecond
	useRetryConfig(t, 1, wait)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	start := time.Now()
	err := sendRetryRequest(t, server, http.MethodGet, nil)
	elapsed := time.Since(start)

	require.Error(t, err)
	assert.GreaterOrEqual(t, elapsed, wait)
	assert.Less(t, elapsed, 2*wait, "slept after the final attempt")
}
