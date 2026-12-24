package dotenv

import (
	"net/http"
	"testing"
	"time"
)

func rateLimited(retryAfter string) *http.Response {
	header := http.Header{}
	header.Set("Retry-After", retryAfter)
	return &http.Response{StatusCode: http.StatusTooManyRequests, Header: header, Body: http.NoBody}
}

func TestRetryAfterIsClampedToTheMaximumWait(t *testing.T) {
	config := RetryConfig{MinWaitTime: time.Second, MaxWaitTime: 30 * time.Second}
	cases := map[string]string{
		"a day in seconds":     "86400",
		"overflowing seconds":  "9223372036854775807",
		"a date in the future": time.Now().Add(48 * time.Hour).UTC().Format(http.TimeFormat),
	}
	for name, header := range cases {
		t.Run(name, func(t *testing.T) {
			resp := rateLimited(header)
			defer resp.Body.Close()

			wait := calculateWaitTime(0, resp, config)

			if wait < 0 || wait > config.MaxWaitTime {
				t.Fatalf("wait %v outside [0, %v]", wait, config.MaxWaitTime)
			}
		})
	}
}

func TestRetryAfterInThePastWaitsNothing(t *testing.T) {
	config := RetryConfig{MinWaitTime: time.Second, MaxWaitTime: 30 * time.Second}
	for _, header := range []string{"-5", time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat)} {
		resp := rateLimited(header)
		_ = resp.Body.Close()

		if wait := calculateWaitTime(0, resp, config); wait != 0 {
			t.Fatalf("Retry-After %q: wait %v, want 0", header, wait)
		}
	}
}
