package dotenv

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

type keyProofVectors struct {
	SaltB64    string `json:"salt_b64"`
	Iterations int    `json:"iterations"`
	Cases      []struct {
		Name       string `json:"name"`
		Key        string `json:"key"`
		DataKeyB64 string `json:"data_key_b64"`
		ProofV1    string `json:"proof_v1_bytes"`
		ProofV2    string `json:"proof_v2"`
	} `json:"cases"`
}

func loadKeyProofVectors(t *testing.T) keyProofVectors {
	t.Helper()
	raw, err := os.ReadFile("testdata/key-proof-v2-vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v keyProofVectors
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestKeyProofV2SharedVectors(t *testing.T) {
	v := loadKeyProofVectors(t)
	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			dk, err := DeriveDataKey(c.Key, v.SaltB64, v.Iterations)
			if err != nil {
				t.Fatal(err)
			}
			if got := base64.StdEncoding.EncodeToString(dk); got != c.DataKeyB64 {
				t.Fatalf("data key = %s, want %s", got, c.DataKeyB64)
			}
			proof, err := DeriveKeyProof(c.Key, v.SaltB64, v.Iterations)
			if err != nil {
				t.Fatal(err)
			}
			if proof != c.ProofV2 {
				t.Fatalf("proof = %s, want %s", proof, c.ProofV2)
			}
			legacy, err := DeriveLegacyKeyProof(c.Key, v.SaltB64, v.Iterations)
			if err != nil {
				t.Fatal(err)
			}
			if legacy != c.ProofV1 {
				t.Fatalf("legacy proof = %s, want %s", legacy, c.ProofV1)
			}
		})
	}
}

func TestDeriveKeyProofsReturnsOnlyTheV2Proof(t *testing.T) {
	v := loadKeyProofVectors(t)
	c := v.Cases[0]
	proofs, err := DeriveKeyProofs(c.Key, v.SaltB64, v.Iterations)
	if err != nil {
		t.Fatal(err)
	}
	if proofs.Legacy != "" || proofs.V2 != c.ProofV2 {
		t.Fatalf("got %+v", proofs)
	}
}

func TestGenerateKeyProofIsV2(t *testing.T) {
	salt, proof, iters, err := GenerateKeyProof("some-client-key")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(proof, "v2:") {
		t.Fatalf("proof %q is not v2", proof)
	}
	again, err := DeriveKeyProof("some-client-key", salt, iters)
	if err != nil || again != proof {
		t.Fatalf("derive mismatch: %v %s %s", err, again, proof)
	}
}

func TestVerifyKeyProofAcceptsOnlyV2Proofs(t *testing.T) {
	v := loadKeyProofVectors(t)
	c := v.Cases[0]
	ok, err := VerifyKeyProof(c.Key, v.SaltB64, v.Iterations, c.ProofV2)
	if err != nil || !ok {
		t.Fatalf("v2 proof: ok=%v err=%v", ok, err)
	}
	if ok, _ = VerifyKeyProof("wrong", v.SaltB64, v.Iterations, c.ProofV2); ok {
		t.Fatal("wrong key verified against the v2 proof")
	}
	if ok, err = VerifyKeyProof(c.Key, v.SaltB64, v.Iterations, c.ProofV1); err != nil || ok {
		t.Fatalf("legacy proof: ok=%v err=%v", ok, err)
	}
}

func TestKeyProofCoversTheWholeKey(t *testing.T) {
	const salt = "AAECAwQFBgcICQoLDA0ODw=="
	prefix := strings.Repeat("A", 32)
	a, _ := DeriveKeyProof(prefix+"x", salt, 1000)
	b, _ := DeriveKeyProof(prefix+"y", salt, 1000)
	if a == b {
		t.Fatalf("keys sharing a 32-byte prefix produced the same proof %s", a)
	}
}
