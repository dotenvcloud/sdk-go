package dotenv

import (
	"errors"
	"testing"
)

const testKeySalt = "AAECAwQFBgcICQoLDA0ODw=="

func TestEncryptWithKeyRoundTrip(t *testing.T) {
	ct, err := EncryptWithKey(testRoundTripPlaintext, "client-key", testKeySalt, 1000)
	if err != nil {
		t.Fatal(err)
	}
	pt, err := DecryptWithKey(ct, "client-key", testKeySalt, 1000)
	if err != nil || pt != testRoundTripPlaintext {
		t.Fatalf("got %q, %v", pt, err)
	}
	dataKey, err := DeriveDataKey("client-key", testKeySalt, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if pt, err = DecryptWithDataKey(ct, dataKey); err != nil || pt != testRoundTripPlaintext {
		t.Fatalf("data key decrypt got %q, %v", pt, err)
	}
	if _, err = DecryptWithKey(ct, "other-key", testKeySalt, 1000); err == nil {
		t.Fatal("decrypted with the wrong key")
	}
}

func TestDataKeyMustBe32Bytes(t *testing.T) {
	if _, err := EncryptWithDataKey("x", make([]byte, 31)); !errors.Is(err, ErrInvalidDataKey) {
		t.Fatalf("encrypt err = %v", err)
	}
	if _, err := DecryptWithDataKey("eA==", make([]byte, 33)); !errors.Is(err, ErrInvalidDataKey) {
		t.Fatalf("decrypt err = %v", err)
	}
}

func TestDeriveDataKeyRejectsAnEmptyKey(t *testing.T) {
	if _, err := DeriveDataKey("", testKeySalt, 1000); !errors.Is(err, ErrEmptyKey) {
		t.Fatalf("err = %v", err)
	}
	if _, err := EncryptWithKey("x", "", testKeySalt, 1000); !errors.Is(err, ErrEmptyKey) {
		t.Fatalf("EncryptWithKey err = %v", err)
	}
}

func TestDecryptWithLegacyProjectKeyReadsPaddedKeyData(t *testing.T) {
	ct, err := Encrypt(testRoundTripPlaintext, []byte("short-key"))
	if err != nil {
		t.Fatal(err)
	}
	pt, err := DecryptWithLegacyProjectKey(ct, "short-key")
	if err != nil || pt != testRoundTripPlaintext {
		t.Fatalf("got %q, %v", pt, err)
	}
	if _, err = DecryptWithLegacyProjectKey(ct, ""); !errors.Is(err, ErrEmptyKey) {
		t.Fatalf("empty key err = %v", err)
	}
}

func TestDecryptFailuresMatchErrDecryptionFailed(t *testing.T) {
	key := make([]byte, 32)
	ct, err := EncryptWithDataKey(testRoundTripPlaintext, key)
	if err != nil {
		t.Fatal(err)
	}
	otherKey := make([]byte, 32)
	otherKey[0] = 1

	for name, ciphertext := range map[string]string{"wrong key": ct, "not base64": "%%%", "too short": "AAAA"} {
		t.Run(name, func(t *testing.T) {
			if _, openErr := DecryptWithDataKey(ciphertext, otherKey); !errors.Is(openErr, ErrDecryptionFailed) {
				t.Fatalf("err = %v, want ErrDecryptionFailed", openErr)
			}
		})
	}

	_, err = DecryptWithDataKey(ct, otherKey)
	if err.Error() != "cipher: message authentication failed" {
		t.Fatalf("message = %q", err.Error())
	}
}
