package dotenv

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func skipsVerify(c *Client) bool {
	t, ok := c.httpClient.Transport.(*http.Transport)
	return ok && t.TLSClientConfig != nil && t.TLSClientConfig.InsecureSkipVerify
}

func TestTLSSkipEnvIgnoredForRemoteHosts(t *testing.T) {
	t.Setenv("DOTENV_TLS_SKIP_VERIFY", "true")

	for _, base := range remoteBaseURLs {
		if skipsVerify(NewClient(WithBaseURL(base))) {
			t.Fatalf("TLS verification skipped for %s", base)
		}
	}
}

func TestTLSSkipEnvHonouredForLocalHosts(t *testing.T) {
	t.Setenv("DOTENV_TLS_SKIP_VERIFY", "true")

	for _, base := range localBaseURLs {
		if !skipsVerify(NewClient(WithBaseURL(base))) {
			t.Fatalf("TLS verification not skipped for %s", base)
		}
	}
}

func TestTLSSkipKeepsDefaultTransportSettings(t *testing.T) {
	t.Setenv("DOTENV_TLS_SKIP_VERIFY", "true")

	tr, ok := NewClient(WithBaseURL("https://localhost")).httpClient.Transport.(*http.Transport)
	if !ok || tr.Proxy == nil {
		t.Fatal("transport lost the default proxy settings")
	}
}

var (
	remoteBaseURLs = []string{defaultBaseURL, "https://evil.example.com", "https://printer.local"}
	localBaseURLs  = []string{"https://localhost:8443", "https://127.0.0.1", "https://dotenv.test"}
)

func TestWithInsecureSkipVerifyIgnoredForRemoteHosts(t *testing.T) {
	if skipsVerify(NewClient(WithInsecureSkipVerify())) {
		t.Fatal("TLS verification skipped for the default base URL")
	}
	for _, base := range remoteBaseURLs {
		if skipsVerify(NewClient(WithInsecureSkipVerify(), WithBaseURL(base))) {
			t.Fatalf("TLS verification skipped for %s", base)
		}
		if skipsVerify(NewClient(WithBaseURL(base), WithInsecureSkipVerify())) {
			t.Fatalf("TLS verification skipped for %s", base)
		}
	}
}

func TestWithInsecureSkipVerifyHonouredForLocalHosts(t *testing.T) {
	for _, base := range localBaseURLs {
		if !skipsVerify(NewClient(WithInsecureSkipVerify(), WithBaseURL(base))) {
			t.Fatalf("TLS verification not skipped for %s", base)
		}
		if !skipsVerify(NewClient(WithBaseURL(base), WithInsecureSkipVerify())) {
			t.Fatalf("TLS verification not skipped for %s", base)
		}
	}
}

func TestSetTLSSkipVerifyIgnoredForRemoteHosts(t *testing.T) {
	for _, base := range remoteBaseURLs {
		c := NewClient(WithBaseURL(base))
		c.SetTLSSkipVerify(true)
		if skipsVerify(c) {
			t.Fatalf("TLS verification skipped for %s", base)
		}
	}
}

func TestSetTLSSkipVerifyTogglesForLocalHosts(t *testing.T) {
	for _, base := range localBaseURLs {
		c := NewClient(WithBaseURL(base))
		c.SetTLSSkipVerify(true)
		if !skipsVerify(c) {
			t.Fatalf("TLS verification not skipped for %s", base)
		}
		c.SetTLSSkipVerify(false)
		if skipsVerify(c) {
			t.Fatalf("TLS verification not restored for %s", base)
		}
	}
}

// redirectingClient returns a client for a local TLS server that redirects to
// target; every dial is routed to that server so remote hostnames resolve locally.
func redirectingClient(t *testing.T, target string, opts ...ClientOption) (client *Client, hits *int) {
	t.Helper()
	count := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/start" {
			http.Redirect(w, r, target, http.StatusFound)
			return
		}
		count++
	}))
	t.Cleanup(server.Close)

	addr := server.Listener.Addr().String()
	dialer := &net.Dialer{}
	transport := &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return dialer.DialContext(ctx, network, addr)
	}}
	base := []ClientOption{WithBaseURL(server.URL), WithHTTPClient(&http.Client{Transport: transport})}
	return NewClient(append(base, opts...)...), &count
}

func getStart(t *testing.T, c *Client) error {
	t.Helper()
	req, err := c.NewRequest(context.Background(), http.MethodGet, "/start", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.httpClient.Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}
	return err
}

func TestTLSSkipRefusesRedirectToRemoteHost(t *testing.T) {
	c, hits := redirectingClient(t, "https://api.example.com/next", WithInsecureSkipVerify())

	if err := getStart(t, c); err == nil || *hits != 0 {
		t.Fatalf("redirect to remote host followed: err=%v hits=%d", err, *hits)
	}
}

func TestSetTLSSkipVerifyRefusesRedirectToRemoteHost(t *testing.T) {
	c, hits := redirectingClient(t, "https://api.example.com/next")
	c.SetTLSSkipVerify(true)

	if err := getStart(t, c); err == nil || *hits != 0 {
		t.Fatalf("redirect to remote host followed: err=%v hits=%d", err, *hits)
	}
}

func TestTLSSkipFollowsRedirectToLocalHost(t *testing.T) {
	c, hits := redirectingClient(t, "https://dotenv.test/next", WithInsecureSkipVerify())

	if err := getStart(t, c); err != nil || *hits != 1 {
		t.Fatalf("redirect to local host not followed: err=%v hits=%d", err, *hits)
	}
}

func TestRedirectToRemoteHostAllowedAfterSkipDisabled(t *testing.T) {
	c, _ := redirectingClient(t, "https://api.example.com/next", WithInsecureSkipVerify())
	c.SetTLSSkipVerify(false)

	var verifyErr *tls.CertificateVerificationError
	if err := getStart(t, c); !errors.As(err, &verifyErr) {
		t.Fatalf("expected certificate verification failure, got %v", err)
	}
}
