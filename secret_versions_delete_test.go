package dotenv_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	dotenv "github.com/dotenvcloud/sdk-go"
)

func versionDeleteServer(t *testing.T) (client *dotenv.Client, request *string) {
	t.Helper()
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Method + " " + r.URL.RequestURI()
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	return dotenv.NewClient(dotenv.WithBaseURL(srv.URL), dotenv.WithAPIKey("k"), dotenv.WithOrganization("o")), &got
}

func TestDeleteVersionSendsNoForceByDefault(t *testing.T) {
	c, got := versionDeleteServer(t)

	if _, err := c.SecretVersions.Delete(context.Background(), "7"); err != nil { //nolint:bodyclose // the SDK closes it
		t.Fatal(err)
	}

	if *got != "DELETE /api/v1/o/secrets/versions/7" {
		t.Fatalf("request = %q", *got)
	}
}

func TestDeleteVersionCanForceAProtectedVersion(t *testing.T) {
	c, got := versionDeleteServer(t)

	opts := dotenv.DeleteVersionOptions{Force: true}
	if _, err := c.SecretVersions.DeleteWithOptions(context.Background(), "7", opts); err != nil { //nolint:bodyclose // the SDK closes it
		t.Fatal(err)
	}

	if *got != "DELETE /api/v1/o/secrets/versions/7?force=1" {
		t.Fatalf("request = %q", *got)
	}
}
