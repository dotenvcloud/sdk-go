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

func captureBody(t *testing.T, reply string, status int) (*dotenv.Client, func() map[string]interface{}, func()) {
	t.Helper()
	var body map[string]interface{}
	client, server := newSecretsTestClient(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	})
	return client, func() map[string]interface{} { return body }, server.Close
}

func TestStoreSecretsWithProofsSendsBothProofs(t *testing.T) {
	client, body, done := captureBody(t, `{"data":{"type":"secrets"},"message":"ok"}`, 200)
	defer done()

	resp, err := client.Secrets.StoreSecretsWithProofs(context.Background(), "p", "", "", "CIPHER",
		dotenv.KeyProofs{Legacy: "LEGACY", V2: "v2:NEW"}, true)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()

	b := body()
	if b["key_proof"] != "LEGACY" || b["key_proof_v2"] != "v2:NEW" || b["no_backup"] != true {
		t.Fatalf("body = %v", b)
	}
}

func TestSubmitReencryptedHistoryWithProofsSendsBothProofs(t *testing.T) {
	client, body, done := captureBody(t, `{"data":{"updated":1,"remaining":0}}`, 200)
	defer done()

	_, _, resp, err := client.Encryption.SubmitReencryptedHistoryWithProofs(context.Background(), "p",
		[]dotenv.ReencryptedVersion{{ID: 1, Content: "C"}}, dotenv.KeyProofs{Legacy: "LEGACY", V2: "v2:NEW"})
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()

	b := body()
	if b["key_proof"] != "LEGACY" || b["key_proof_v2"] != "v2:NEW" {
		t.Fatalf("body = %v", b)
	}
}

func TestClientOutdatedErrorIsMapped(t *testing.T) {
	client, _, done := captureBody(t, `{"error":"key_proof_client_outdated","message":"update"}`, 422)
	defer done()

	_, err := client.Secrets.StoreSecretsWithProofs(context.Background(), "p", "", "", "C", dotenv.KeyProofs{Legacy: "L"}, false)
	if !errors.Is(err, dotenv.ErrKeyProofClientOutdated) {
		t.Fatalf("err = %v, want ErrKeyProofClientOutdated", err)
	}
}
