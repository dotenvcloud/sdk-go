package dotenv

import (
	"net/http"
	"testing"
)

func skipsVerify(c *Client) bool {
	t, ok := c.httpClient.Transport.(*http.Transport)
	return ok && t.TLSClientConfig != nil && t.TLSClientConfig.InsecureSkipVerify
}

func TestTLSSkipEnvIgnoredForRemoteHosts(t *testing.T) {
	t.Setenv("DOTENV_TLS_SKIP_VERIFY", "true")

	for _, base := range []string{"https://api.dotenv.cloud", "https://evil.example.com"} {
		if skipsVerify(NewClient(WithBaseURL(base))) {
			t.Fatalf("TLS verification skipped for %s", base)
		}
	}
}

func TestTLSSkipEnvHonouredForLocalHosts(t *testing.T) {
	t.Setenv("DOTENV_TLS_SKIP_VERIFY", "true")

	for _, base := range []string{"https://localhost:8443", "https://127.0.0.1", "https://dotenv.test"} {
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
	remoteBaseURLs = []string{"https://api.dotenv.cloud", "https://evil.example.com"}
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
