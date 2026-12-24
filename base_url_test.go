package dotenv

import (
	"context"
	"testing"
)

func TestInvalidBaseURLFailsRequestsInsteadOfPanicking(t *testing.T) {
	for _, base := range []string{"://bad", "api.example.test", "ftp://api.example.test"} {
		t.Run(base, func(t *testing.T) {
			c := NewClient(WithBaseURL(base), WithInsecureSkipVerify())

			_, err := c.NewRequest(context.Background(), "GET", "/api/v1/x", nil)

			if err == nil {
				t.Fatalf("NewRequest succeeded with base URL %q", base)
			}
		})
	}
}

func TestValidBaseURLIsUsed(t *testing.T) {
	c := NewClient(WithBaseURL("https://api.example.test/"))

	req, err := c.NewRequest(context.Background(), "GET", "/api/v1/x", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := req.URL.String(); got != "https://api.example.test/api/v1/x" {
		t.Fatalf("URL = %s", got)
	}
}
