package dotenv_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"

	dotenv "github.com/dotenvcloud/sdk-go"
)

func captureBody(t *testing.T, reply string, status int) (client *dotenv.Client, body func() map[string]any, done func()) {
	t.Helper()
	var captured map[string]any
	client, server := newOrgTestServer(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &captured)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	})
	return client, func() map[string]any { return captured }, server.Close
}

func TestStoreSecretsWithProofsSendsOnlyTheV2Proof(t *testing.T) {
	client, body, done := captureBody(t, `{"data":{"type":"secrets"},"message":"ok"}`, 200)
	defer done()

	resp, err := client.Secrets.StoreSecretsWithProofs(context.Background(), "p", "", "", testCiphertext,
		dotenv.KeyProofs{V2: testV2Proof}, true)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()

	b := body()
	if _, sent := b["key_proof"]; sent || b["key_proof_v2"] != testV2Proof || b["no_backup"] != true {
		t.Fatalf("body = %v", b)
	}
}

func TestSubmitReencryptedHistorySendsTheProofAsV2(t *testing.T) {
	client, body, done := captureBody(t, `{"data":{"updated":1,"remaining":0}}`, 200)
	defer done()

	updated, remaining, resp, err := client.Encryption.SubmitReencryptedHistory(context.Background(), "p",
		[]dotenv.ReencryptedVersion{{ID: 1, Content: "C"}}, testV2Proof)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()

	b := body()
	if _, sent := b["key_proof"]; sent || b["key_proof_v2"] != testV2Proof || updated != 1 || remaining != 0 {
		t.Fatalf("body = %v, updated = %d, remaining = %d", b, updated, remaining)
	}
}

func TestClientOutdatedErrorIsMapped(t *testing.T) {
	client, _, done := captureBody(t, `{"error":"key_proof_client_outdated","message":"update"}`, 422)
	defer done()

	resp, err := client.Secrets.StoreSecrets(context.Background(), "p", "", "", "C", testV2Proof)
	defer closeBody(resp)
	if !errors.Is(err, dotenv.ErrKeyProofClientOutdated) {
		t.Fatalf("err = %v, want ErrKeyProofClientOutdated", err)
	}
}

func TestTypedErrorsKeepTheServerErrorCode(t *testing.T) {
	for _, tc := range []struct {
		status int
		code   string
	}{
		{401, dotenv.CodeInvalidToken},
		{402, dotenv.CodePlanLimitExceeded},
		{403, dotenv.CodeInsufficientPermissions},
		{404, dotenv.CodeNotFound},
		{409, dotenv.CodeRotationInProgress},
		{422, dotenv.CodeValidationFailed},
		{422, dotenv.CodeKeyProofMismatch},
		{429, dotenv.CodeRateLimitExceeded},
	} {
		client, _, done := captureBody(t, `{"error":"`+tc.code+`","message":"m","errors":{"name":["bad"]}}`, tc.status)
		_, resp, err := client.Projects.Get(context.Background(), "p")
		closeBody(resp)
		done()

		var apiErr *dotenv.ErrorResponse
		if !errors.As(err, &apiErr) || apiErr.ErrorCode != tc.code {
			t.Errorf("status %d: err = %T %v, want ErrorCode %q", tc.status, err, err, tc.code)
		}
	}
}
