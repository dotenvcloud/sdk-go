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

func captureBody(t *testing.T, reply string, status int) (client *dotenv.Client, body func() map[string]interface{}, done func()) {
	t.Helper()
	var captured map[string]interface{}
	client, server := newSecretsTestClient(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &captured)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	})
	return client, func() map[string]interface{} { return captured }, server.Close
}

func TestStoreSecretsWithProofsSendsBothProofs(t *testing.T) {
	client, body, done := captureBody(t, `{"data":{"type":"secrets"},"message":"ok"}`, 200)
	defer done()

	resp, err := client.Secrets.StoreSecretsWithProofs(context.Background(), "p", "", "", testCiphertext,
		dotenv.KeyProofs{Legacy: testLegacyProof, V2: testV2Proof}, true)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()

	b := body()
	if b["key_proof"] != testLegacyProof || b["key_proof_v2"] != testV2Proof || b["no_backup"] != true {
		t.Fatalf("body = %v", b)
	}
}

func TestSubmitReencryptedHistoryWithProofsSendsBothProofs(t *testing.T) {
	client, body, done := captureBody(t, `{"data":{"updated":1,"remaining":0}}`, 200)
	defer done()

	_, _, resp, err := client.Encryption.SubmitReencryptedHistoryWithProofs(context.Background(), "p",
		[]dotenv.ReencryptedVersion{{ID: 1, Content: "C"}}, dotenv.KeyProofs{Legacy: testLegacyProof, V2: testV2Proof})
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()

	b := body()
	if b["key_proof"] != testLegacyProof || b["key_proof_v2"] != testV2Proof {
		t.Fatalf("body = %v", b)
	}
}

func TestClientOutdatedErrorIsMapped(t *testing.T) {
	client, _, done := captureBody(t, `{"error":"key_proof_client_outdated","message":"update"}`, 422)
	defer done()

	resp, err := client.Secrets.StoreSecretsWithProofs(context.Background(), "p", "", "", "C", dotenv.KeyProofs{Legacy: "L"}, false)
	defer closeBody(resp)
	if !errors.Is(err, dotenv.ErrKeyProofClientOutdated) {
		t.Fatalf("err = %v, want ErrKeyProofClientOutdated", err)
	}
}
