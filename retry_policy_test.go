package dotenv_test

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	dotenv "github.com/dotenvcloud/sdk-go"
)

func failingThenOK(status int, failures int32, hits *atomic.Int32) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if hits.Add(1) <= failures {
			w.WriteHeader(status)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}
}

func TestRetryPolicyDefaults(t *testing.T) {
	assert.Equal(t, 3, dotenv.DefaultRetryConfig.MaxRetries)
	assert.Equal(t, 30*time.Second, dotenv.DefaultRetryConfig.MaxWaitTime)
	assert.ElementsMatch(t, []string{"GET", "HEAD", "OPTIONS", "PUT", "DELETE"}, dotenv.DefaultRetryConfig.RetryableHTTPMethods)
	assert.ElementsMatch(t, []int{500, 502, 503, 504}, dotenv.DefaultRetryConfig.RetryableStatusCodes)
}

func TestRetryPolicyByMethodAndStatus(t *testing.T) {
	cases := []struct {
		method   string
		status   int
		attempts int32
	}{
		{http.MethodGet, http.StatusInternalServerError, 2},
		{http.MethodPut, http.StatusServiceUnavailable, 2},
		{http.MethodDelete, http.StatusBadGateway, 2},
		{http.MethodPost, http.StatusTooManyRequests, 2},
		{http.MethodPatch, http.StatusTooManyRequests, 2},
		{http.MethodPost, http.StatusServiceUnavailable, 1},
		{http.MethodPatch, http.StatusInternalServerError, 1},
		{http.MethodGet, http.StatusNotImplemented, 1},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+http.StatusText(tc.status), func(t *testing.T) {
			useRetryConfig(t, 3, time.Millisecond)
			var hits atomic.Int32
			server := httptest.NewServer(failingThenOK(tc.status, 1, &hits))
			t.Cleanup(server.Close)

			_ = sendRetryRequest(t, server, tc.method, map[string]string{"k": "v"})

			assert.Equal(t, tc.attempts, hits.Load())
		})
	}
}
