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
