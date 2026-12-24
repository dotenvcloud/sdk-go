package dotenv

import (
	"context"
	"math"
	"math/rand"
	"net/http"
	"slices"
	"strconv"
	"time"
)

// RetryConfig defines retry behavior. A 429 is retried for any method, after
// Retry-After (capped at MaxWaitTime); network errors and
// RetryableStatusCodes are retried only for RetryableHTTPMethods.
type RetryConfig struct {
	MaxRetries           int
	MinWaitTime          time.Duration
	MaxWaitTime          time.Duration
	RetryableHTTPMethods []string
	RetryableStatusCodes []int
}

// DefaultRetryConfig provides sensible defaults
var DefaultRetryConfig = RetryConfig{
	MaxRetries:           3,
	MinWaitTime:          1 * time.Second,
	MaxWaitTime:          30 * time.Second,
	RetryableHTTPMethods: []string{"GET", "HEAD", "OPTIONS", "PUT", "DELETE"},
	RetryableStatusCodes: []int{500, 502, 503, 504},
}

// doWithRetry performs request with retry logic; each retry resends the body
// from GetBody.
func (c *Client) doWithRetry(ctx context.Context, req *http.Request) (*http.Response, error) {
	retryConfig := DefaultRetryConfig
	original := req

	for attempt := 0; ; attempt++ {
		if attempt > 0 {
			var err error
			if req, err = cloneForRetry(ctx, original); err != nil {
				return nil, err
			}
		}

		resp, err := c.httpClient.Do(req)

		if attempt >= retryConfig.MaxRetries || !shouldRetry(req, resp, err, retryConfig) {
			return resp, err
		}

		waitTime := calculateWaitTime(attempt, resp, retryConfig)

		if resp != nil {
			_ = resp.Body.Close()
		}

		select {
		case <-time.After(waitTime):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// cloneForRetry copies req with a fresh body from GetBody.
func cloneForRetry(ctx context.Context, req *http.Request) (*http.Request, error) {
	clone := req.Clone(ctx)
	if req.GetBody != nil {
		body, err := req.GetBody()
		if err != nil {
			return nil, err
		}
		clone.Body = body
	}
	return clone, nil
}

// shouldRetry determines if request should be retried
func shouldRetry(req *http.Request, resp *http.Response, err error, config RetryConfig) bool {
	if req.Context().Err() != nil {
		return false
	}

	if req.Body != nil && req.Body != http.NoBody && req.GetBody == nil {
		return false
	}

	if err == nil && resp.StatusCode == http.StatusTooManyRequests {
		return true
	}

	if !slices.Contains(config.RetryableHTTPMethods, req.Method) {
		return false
	}

	if err != nil {
		return true
	}

	return slices.Contains(config.RetryableStatusCodes, resp.StatusCode)
}

// calculateWaitTime calculates exponential backoff with jitter
func calculateWaitTime(attempt int, resp *http.Response, config RetryConfig) time.Duration {
	// Check for Retry-After header
	if resp != nil && resp.StatusCode == 429 {
		if wait, ok := parseRetryAfter(resp.Header.Get("Retry-After")); ok {
			return min(max(wait, 0), config.MaxWaitTime)
		}
	}

	// Exponential backoff with jitter
	waitTime := config.MinWaitTime * time.Duration(math.Pow(2, float64(attempt)))

	// Add jitter (up to 25% of wait time)
	jitter := time.Duration(rand.Int63n(int64(waitTime / 4))) // #nosec G404 -- backoff jitter, not security-sensitive
	waitTime += jitter

	// Cap at max wait time
	if waitTime > config.MaxWaitTime {
		waitTime = config.MaxWaitTime
	}

	return waitTime
}

// parseRetryAfter reads a Retry-After value given in seconds or as an HTTP date.
func parseRetryAfter(value string) (time.Duration, bool) {
	if seconds, err := strconv.ParseInt(value, 10, 64); err == nil {
		if seconds > int64(math.MaxInt64/time.Second) {
			return math.MaxInt64, true
		}
		return time.Duration(seconds) * time.Second, true
	}
	if t, err := http.ParseTime(value); err == nil {
		return time.Until(t), true
	}
	return 0, false
}
