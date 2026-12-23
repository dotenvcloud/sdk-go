package dotenv_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	dotenv "github.com/dotenvcloud/sdk-go"
)

func BenchmarkClient_Organizations_List(b *testing.B) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		writeBody(b, w, `{"data": [{"type": "organizations", "id": "1", "attributes": {"name": "Test Org", "slug": "test-org"}}]}`)
	}))
	defer server.Close()

	client := newTestClient(server, dotenv.WithOrganization(testOrgSlug))
	ctx := context.Background()

	for b.Loop() {
		_, resp, err := client.Organizations.List(ctx, nil)
		closeBody(resp)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEncryption(b *testing.B) {
	key, _ := dotenv.GenerateKey()
	plaintext := "This is a test secret value that needs to be encrypted"

	b.Run("Encrypt", func(b *testing.B) {
		for b.Loop() {
			_, err := dotenv.Encrypt(plaintext, key)
			if err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Decrypt", func(b *testing.B) {
		encrypted, _ := dotenv.Encrypt(plaintext, key)
		for b.Loop() {
			_, err := dotenv.Decrypt(encrypted, key)
			if err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("EncryptDecrypt", func(b *testing.B) {
		for b.Loop() {
			encrypted, err := dotenv.Encrypt(plaintext, key)
			if err != nil {
				b.Fatal(err)
			}
			_, err = dotenv.Decrypt(encrypted, key)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkKeyOperations(b *testing.B) {
	b.Run("GenerateKey", func(b *testing.B) {
		for b.Loop() {
			_, err := dotenv.GenerateKey()
			if err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("EncodeDecodeKey", func(b *testing.B) {
		key, _ := dotenv.GenerateKey()
		for b.Loop() {
			encoded := dotenv.EncodeKey(key)
			_, err := dotenv.DecodeKey(encoded)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkJSONParsing(b *testing.B) {
	var largeResponse dotenv.SecretsHierarchyResponse
	largeResponse.Data.Type = testTypeSecrets
	largeResponse.Data.Attributes.Levels = make(map[string]dotenv.SecretLevel, 100)
	for i := range 100 {
		n := strconv.Itoa(i)
		largeResponse.Data.Attributes.Levels["level-"+n] = dotenv.SecretLevel{
			Content: "SECRET_" + n + "=encrypted_value_here_with_some_long_content_to_simulate_real_data",
			Source:  testLevelProject,
		}
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		writeJSON(b, w, largeResponse)
	}))
	defer server.Close()

	client := newTestClient(server, dotenv.WithOrganization(testOrgSlug))
	ctx := context.Background()

	for b.Loop() {
		_, resp, err := client.Secrets.GetProjectSecrets(ctx, "test-project", "", "")
		closeBody(resp)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkConcurrentRequests(b *testing.B) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		writeBody(b, w, `{"data": []}`)
	}))
	defer server.Close()

	client := newTestClient(server, dotenv.WithOrganization(testOrgSlug))
	ctx := context.Background()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			_, resp, err := client.Organizations.List(ctx, nil)
			closeBody(resp)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}
