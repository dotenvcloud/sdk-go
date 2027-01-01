package dotenv

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// EncryptionService handles encryption key operations
type EncryptionService struct {
	client *Client
}

// GetEncryptionKey retrieves the encryption key descriptor for a project.
//
// Client-managed projects are NOT an error: the descriptor's Managed field is
// "client" and it carries the PBKDF2 proof parameters (KeyCheckSalt,
// KeyCheckIterations) instead of a key. Callers decide whether they need to
// resolve a client key based on Managed/IsClientManaged.
func (s *EncryptionService) GetEncryptionKey(ctx context.Context, project string) (*EncryptionKey, *http.Response, error) {
	if err := s.client.requireOrganization(); err != nil {
		return nil, nil, err
	}
	ctx = WithRequestResource(ctx, "encryption_key", project)
	u, err := apiPath(s.client.organization, project, "encryption-key")
	if err != nil {
		return nil, nil, err
	}

	req, err := s.client.NewRequest(ctx, "GET", u, nil)
	if err != nil {
		return nil, nil, err
	}

	var apiResp JSONAPIResponse
	resp, err := s.client.Do(ctx, req, &apiResp)
	if err != nil {
		return nil, resp, err
	}

	key := new(EncryptionKey)
	if data, ok := apiResp.Data.(map[string]any); ok {
		if attrs, ok := data["attributes"].(map[string]any); ok {
			// The key descriptor is a JSON string inside the content field.
			if content, ok := attrs["content"].(string); ok {
				var contentData map[string]any
				if err := json.Unmarshal([]byte(content), &contentData); err != nil {
					return nil, resp, fmt.Errorf("failed to parse encryption key content: %w", err)
				}

				if keyData, ok := contentData["key"].(map[string]any); ok {
					applyKeyDescriptor(key, keyData)
				}
			}
		}

		// Set ID from data if available
		if id, ok := data["id"].(string); ok {
			key.ID = id
		}
	}

	return key, resp, nil
}

func applyKeyDescriptor(key *EncryptionKey, keyData map[string]any) {
	if managed, ok := keyData["managed"].(string); ok {
		key.Managed = managed
		key.IsClientManaged = managed == "client"
	}
	// Server-managed only.
	if keyStr, ok := keyData["key"].(string); ok {
		key.Key = keyStr
	}
	// Client-managed only: proof params (never the key).
	if salt, ok := keyData["key_check_salt"].(string); ok {
		key.KeyCheckSalt = salt
	}
	if iters, ok := keyData["key_check_iterations"].(float64); ok {
		key.KeyCheckIterations = int(iters)
	}
	if version, ok := keyData["version"].(float64); ok {
		key.Version = int(version)
	}
	if createdAt, ok := keyData["created_at"].(string); ok {
		if t, err := time.Parse(time.RFC3339, createdAt); err == nil {
			key.CreatedAt = t
		}
	}
}

// RotateClientKeys rotates a client-managed key: the client re-encrypts the
// current secrets under a new key and submits them with the new key's proof. The
// server rolls over to a new key row, preserving the old one so historical
// versions stay decryptable. Set req.HistoryPolicy to "re_encrypt" to also move
// historical versions onto the new key (drive the move via ListPendingReencrypt /
// SubmitReencryptedHistory).
func (s *EncryptionService) RotateClientKeys(ctx context.Context, project string, req ClientKeyRotationRequest) (*http.Response, error) {
	if err := s.client.requireOrganization(); err != nil {
		return nil, err
	}
	ctx = WithRequestResource(ctx, "encryption_key", project)
	u, err := apiPath(s.client.organization, project, "secrets", "rotate-client-keys")
	if err != nil {
		return nil, err
	}

	httpReq, err := s.client.NewRequest(ctx, "POST", u, req)
	if err != nil {
		return nil, err
	}

	return s.client.Do(ctx, httpReq, nil)
}

// RotateEncryptionKey rotates a server-managed key. Set opts.HistoryPolicy to
// "re_encrypt" to re-encrypt historical versions onto the new key server-side.
func (s *EncryptionService) RotateEncryptionKey(
	ctx context.Context, project string, opts *RotateOptions,
) (*EncryptionKey, *http.Response, error) {
	if err := s.client.requireOrganization(); err != nil {
		return nil, nil, err
	}
	ctx = WithRequestResource(ctx, "encryption_key", project)
	u, err := apiPath(s.client.organization, project, "encryption-key", "rotate")
	if err != nil {
		return nil, nil, err
	}

	var body any
	if opts != nil {
		body = opts
	}

	httpReq, err := s.client.NewRequest(ctx, "POST", u, body)
	if err != nil {
		return nil, nil, err
	}

	var env struct {
		Data struct {
			Key struct {
				ID         string `json:"id"`
				Attributes struct {
					EncryptionKey
					// The resource's attributes diverge from the SDK struct's
					// types: id is NUMERIC (row id) and version is a STRING.
					// Shadow both so embedding EncryptionKey doesn't fail to
					// unmarshal, then convert below.
					ID      json.RawMessage `json:"id"`
					Version string          `json:"version"`
				} `json:"attributes"`
			} `json:"key"`
		} `json:"data"`
	}
	resp, err := s.client.Do(ctx, httpReq, &env)
	if err != nil {
		return nil, resp, err
	}

	key := env.Data.Key.Attributes.EncryptionKey
	key.ID = env.Data.Key.ID
	if v, convErr := strconv.Atoi(env.Data.Key.Attributes.Version); convErr == nil {
		key.Version = v
	}

	return &key, resp, nil
}

// GetKeyHistory lists the project's encryption key versions, newest first, with
// each key's salt and iterations. Stored proofs are not returned; check an old
// key by decrypting a version under it.
func (s *EncryptionService) GetKeyHistory(ctx context.Context, project string) ([]*EncryptionKeyVersion, *http.Response, error) {
	if err := s.client.requireOrganization(); err != nil {
		return nil, nil, err
	}
	ctx = WithRequestResource(ctx, "encryption_key", project)
	u, err := apiPath(s.client.organization, project, "encryption-key", "history")
	if err != nil {
		return nil, nil, err
	}

	req, err := s.client.NewRequest(ctx, "GET", u, nil)
	if err != nil {
		return nil, nil, err
	}

	var env struct {
		Data []*EncryptionKeyVersion `json:"data"`
	}
	resp, err := s.client.Do(ctx, req, &env)
	if err != nil {
		return nil, resp, err
	}

	return env.Data, resp, nil
}

// ListPendingReencrypt returns up to limit client-managed historical versions
// awaiting re-encryption onto the current key, plus the total remaining.
func (s *EncryptionService) ListPendingReencrypt(
	ctx context.Context, project string, limit int,
) ([]PendingVersion, int, *http.Response, error) {
	if err := s.client.requireOrganization(); err != nil {
		return nil, 0, nil, err
	}
	ctx = WithRequestResource(ctx, "encryption_key", project)
	u, err := apiPath(s.client.organization, project, "secrets", "re-encrypt-history", "pending")
	if err != nil {
		return nil, 0, nil, err
	}

	body := map[string]any{}
	if limit > 0 {
		body["limit"] = limit
	}

	req, err := s.client.NewRequest(ctx, "POST", u, body)
	if err != nil {
		return nil, 0, nil, err
	}

	var env struct {
		Data []PendingVersion `json:"data"`
		Meta struct {
			Remaining int `json:"remaining"`
		} `json:"meta"`
	}
	resp, err := s.client.Do(ctx, req, &env)
	if err != nil {
		return nil, 0, resp, err
	}

	return env.Data, env.Meta.Remaining, resp, nil
}

// SubmitReencryptedHistory submits versions re-encrypted under the current key,
// proven by keyProof (the v2 proof, see DeriveKeyProof), returning how many were
// updated and how many remain.
func (s *EncryptionService) SubmitReencryptedHistory(
	ctx context.Context, project string, versions []ReencryptedVersion, keyProof string,
) (updated, remaining int, resp *http.Response, err error) {
	return s.SubmitReencryptedHistoryWithProofs(ctx, project, versions, KeyProofs{V2: keyProof})
}

// SubmitReencryptedHistoryWithProofs is SubmitReencryptedHistory with the proof
// in a KeyProofs.
func (s *EncryptionService) SubmitReencryptedHistoryWithProofs(
	ctx context.Context, project string, versions []ReencryptedVersion, proofs KeyProofs,
) (updated, remaining int, resp *http.Response, err error) {
	if orgErr := s.client.requireOrganization(); orgErr != nil {
		return 0, 0, nil, orgErr
	}
	ctx = WithRequestResource(ctx, "encryption_key", project)
	u, err := apiPath(s.client.organization, project, "secrets", "re-encrypt-history")
	if err != nil {
		return 0, 0, nil, err
	}

	body := map[string]any{"versions": versions}
	if proofs.Legacy != "" {
		body["key_proof"] = proofs.Legacy
	}
	if proofs.V2 != "" {
		body["key_proof_v2"] = proofs.V2
	}

	req, err := s.client.NewRequest(ctx, "POST", u, body)
	if err != nil {
		return 0, 0, nil, err
	}

	var env struct {
		Data struct {
			Updated   int `json:"updated"`
			Remaining int `json:"remaining"`
		} `json:"data"`
	}
	resp, err = s.client.Do(ctx, req, &env)
	if err != nil {
		return 0, 0, resp, err
	}

	return env.Data.Updated, env.Data.Remaining, resp, nil
}

// ErrInvalidDataKey is returned when a data key is not exactly 32 bytes.
var ErrInvalidDataKey = errors.New("dotenv: data key must be 32 bytes")

// EncryptWithKey encrypts plaintext with AES-256-GCM under the data key derived
// from key, saltB64 and iterations (see DeriveDataKey). saltB64 and iterations
// are the project's KeyCheckSalt and KeyCheckIterations.
func EncryptWithKey(plaintext, key, saltB64 string, iterations int) (string, error) {
	dataKey, err := DeriveDataKey(key, saltB64, iterations)
	if err != nil {
		return "", err
	}
	return EncryptWithDataKey(plaintext, dataKey)
}

// DecryptWithKey decrypts ciphertext written by EncryptWithKey.
func DecryptWithKey(ciphertext, key, saltB64 string, iterations int) (string, error) {
	dataKey, err := DeriveDataKey(key, saltB64, iterations)
	if err != nil {
		return "", err
	}
	return DecryptWithDataKey(ciphertext, dataKey)
}

// EncryptWithDataKey encrypts plaintext with AES-256-GCM under a 32-byte data
// key from DeriveDataKey.
func EncryptWithDataKey(plaintext string, dataKey []byte) (string, error) {
	if len(dataKey) != 32 {
		return "", ErrInvalidDataKey
	}
	return seal(plaintext, dataKey)
}

// DecryptWithDataKey decrypts ciphertext written by EncryptWithDataKey.
func DecryptWithDataKey(ciphertext string, dataKey []byte) (string, error) {
	if len(dataKey) != 32 {
		return "", ErrInvalidDataKey
	}
	return open(ciphertext, dataKey)
}

// DecryptWithLegacyProjectKey decrypts ciphertext written under a key that has
// no salt, using the key string '0'-padded or truncated to 32 bytes.
//
// Deprecated: only for data under a key without a salt. Use DecryptWithKey.
func DecryptWithLegacyProjectKey(ciphertext, key string) (string, error) {
	if key == "" {
		return "", ErrEmptyKey
	}
	return open(ciphertext, padKey([]byte(key)))
}

// Encrypt encrypts data using AES-256-GCM, '0'-padding a key shorter than 32
// bytes and truncating a longer one.
//
// Deprecated: Use EncryptWithKey or EncryptWithDataKey.
func Encrypt(plaintext string, key []byte) (string, error) {
	return seal(plaintext, padKey(key))
}

// ErrKeyTooShort is returned by EncryptWithStrictKey when the supplied key is
// shorter than the 32 bytes required for AES-256.
var ErrKeyTooShort = errors.New("dotenv: encryption key must be at least 32 bytes")

// EncryptWithStrictKey encrypts data using AES-256-GCM and rejects keys
// shorter than 32 bytes. Unlike Encrypt this does not silently pad — short
// keys are a programmer error worth surfacing.
func EncryptWithStrictKey(plaintext string, key []byte) (string, error) {
	if len(key) < 32 {
		return "", ErrKeyTooShort
	}
	return seal(plaintext, key[:32])
}

// Decrypt decrypts data encrypted with AES-256-GCM, padding or truncating the
// key like Encrypt.
//
// Deprecated: Use DecryptWithKey or DecryptWithDataKey, or
// DecryptWithLegacyProjectKey for data under a key without a salt.
func Decrypt(ciphertext string, key []byte) (string, error) {
	return open(ciphertext, padKey(key))
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// seal returns base64(nonce[12] + ciphertext + tag[16]).
func seal(plaintext string, key []byte) (string, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, 12)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte(plaintext), nil)), nil
}

// ErrDecryptionFailed matches, with errors.Is, a ciphertext that is not valid
// base64, is too short, or does not open under the key.
var ErrDecryptionFailed = errors.New("dotenv: decryption failed")

type decryptionError struct{ err error }

func (e decryptionError) Error() string   { return e.err.Error() }
func (e decryptionError) Unwrap() []error { return []error{ErrDecryptionFailed, e.err} }

func open(ciphertext string, key []byte) (string, error) {
	data, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", decryptionError{err}
	}
	if len(data) < 28 {
		return "", decryptionError{fmt.Errorf("ciphertext too short")}
	}
	gcm, err := newGCM(key)
	if err != nil {
		return "", err
	}
	plaintext, err := gcm.Open(nil, data[:12], data[12:], nil)
	if err != nil {
		return "", decryptionError{err}
	}
	return string(plaintext), nil
}

// DeriveProjectKey returns the key string '0'-padded or truncated to 32 bytes.
//
// Deprecated: Use DeriveDataKey.
func DeriveProjectKey(key string) []byte {
	return padKey([]byte(key))
}

// ErrEmptyKey is returned when an empty project key reaches the crypto layer.
// An empty key would otherwise pad to a publicly-known constant ('0' x32),
// encrypting secrets under a key any attacker can reproduce.
var ErrEmptyKey = errors.New("dotenv: project key must not be empty")

// EncryptWithProjectKey encrypts plaintext with a project key string, padded or
// truncated to 32 bytes.
//
// Deprecated: Use EncryptWithKey.
func EncryptWithProjectKey(plaintext, key string) (string, error) {
	if key == "" {
		return "", ErrEmptyKey
	}
	return seal(plaintext, padKey([]byte(key)))
}

// DecryptWithProjectKey decrypts ciphertext written by EncryptWithProjectKey.
//
// Deprecated: Use DecryptWithKey, or DecryptWithLegacyProjectKey for data under
// a key without a salt.
func DecryptWithProjectKey(ciphertext, key string) (string, error) {
	return DecryptWithLegacyProjectKey(ciphertext, key)
}

// GenerateKey generates a new 32-byte encryption key
func GenerateKey() ([]byte, error) {
	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, err
	}
	return key, nil
}

// EncodeKey encodes a key to base64
func EncodeKey(key []byte) string {
	return base64.StdEncoding.EncodeToString(key)
}

// DecodeKey decodes a base64 encoded key
func DecodeKey(encoded string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(encoded)
}

// padKey pads or truncates a key to exactly 32 bytes for AES-256
// This matches the web application's key padding behavior
func padKey(key []byte) []byte {
	if len(key) >= 32 {
		// Key is 32 bytes or longer, truncate to 32 bytes
		return key[:32]
	}

	// Key is shorter than 32 bytes, pad with '0' bytes
	padded := make([]byte, 32)
	copy(padded, key)
	for i := len(key); i < 32; i++ {
		padded[i] = '0'
	}
	return padded
}

// --- Key proof: client-managed key verification ---
//
// The server never holds a client-managed key, so it stores a one-way proof and
// compares it on every write. Cross-language contract (web PHP, browser JS and
// the SDKs, pinned by testdata/key-proof-v2-vectors.json):
//
//	dataKey = DeriveDataKey(key, salt, iterations)
//	proof   = "v2:" + base64(HMAC-SHA256(dataKey, "dotenv:key-proof:v2"))

// KeyProofIterations is the platform-fixed PBKDF2 iteration count for key proofs.
const KeyProofIterations = 600000

const (
	keyProofSaltLen = 16
	keyProofDKLen   = 32
	keyProofPrefix  = "v2:"
	keyProofMessage = "dotenv:key-proof:v2"
)

// KeyProofs carries the key proof sent on writes.
type KeyProofs struct {
	// Deprecated: the server accepts only V2.
	Legacy string
	V2     string
}

// DeriveKeyProof computes the v2 key proof for a key string given a base64
// salt and an iteration count (zero/negative falls back to KeyProofIterations).
func DeriveKeyProof(key, saltB64 string, iterations int) (string, error) {
	dataKey, err := DeriveDataKey(key, saltB64, iterations)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, dataKey)
	mac.Write([]byte(keyProofMessage))
	return keyProofPrefix + base64.StdEncoding.EncodeToString(mac.Sum(nil)), nil
}

// DeriveLegacyKeyProof computes the pre-v2 proof format.
//
// Deprecated: the server no longer accepts this format. Use DeriveKeyProof.
func DeriveLegacyKeyProof(key, saltB64 string, iterations int) (string, error) {
	salt, err := base64.StdEncoding.DecodeString(saltB64)
	if err != nil {
		return "", fmt.Errorf("invalid key proof salt: %w", err)
	}
	if iterations <= 0 {
		iterations = KeyProofIterations
	}
	proof, err := pbkdf2.Key(sha256.New, string(padKey([]byte(key))), salt, iterations, keyProofDKLen)
	if err != nil {
		return "", fmt.Errorf("derive key proof: %w", err)
	}
	return base64.StdEncoding.EncodeToString(proof), nil
}

// DeriveKeyProofs returns the v2 key proof in V2.
//
// Deprecated: Use DeriveKeyProof.
func DeriveKeyProofs(key, saltB64 string, iterations int) (KeyProofs, error) {
	v2, err := DeriveKeyProof(key, saltB64, iterations)
	if err != nil {
		return KeyProofs{}, err
	}
	return KeyProofs{V2: v2}, nil
}

// dataKeyDKLen is the AES-256 key length (bytes) derived for client-managed
// projects.
const dataKeyDKLen = 32

// DeriveDataKey derives the 32-byte AES-256 data key for a client-managed
// project from a passphrase, using PBKDF2-HMAC-SHA256 over the project's salt
// and iteration count.
//
// This replaces the legacy padKey derivation (raw passphrase '0'-padded to 32
// bytes, with no salt and no stretching) for client-managed encryption. padKey
// made a weak/short passphrase trivially brute-forceable offline against stolen
// ciphertext and reused the same AES key across projects with the same
// passphrase. PBKDF2 salts (per project) and stretches (iterations) the
// passphrase, raising offline brute force to `iterations` rounds per guess.
//
// Cross-language contract — MUST match the browser's EncryptionUtils.deriveDataKey
// byte-for-byte:
//
//	salt   = base64decode(saltB64)
//	aesKey = PBKDF2-HMAC-SHA256(passphrase, salt, iterations, dkLen=32)
//
// The passphrase is used as raw UTF-8 bytes — NOT padKey'd; that padding is the
// weakness being removed. A zero/negative iteration count falls back to
// KeyProofIterations. The salt/iterations are the project's existing
// key_check_salt / key_check_iterations, so no new key material is needed.
func DeriveDataKey(passphrase, saltB64 string, iterations int) ([]byte, error) {
	if passphrase == "" {
		return nil, ErrEmptyKey
	}
	salt, err := base64.StdEncoding.DecodeString(saltB64)
	if err != nil {
		return nil, fmt.Errorf("invalid data key salt: %w", err)
	}
	if iterations <= 0 {
		iterations = KeyProofIterations
	}
	key, err := pbkdf2.Key(sha256.New, passphrase, salt, iterations, dataKeyDKLen)
	if err != nil {
		return nil, fmt.Errorf("derive data key: %w", err)
	}
	return key, nil
}

// GenerateKeyProof creates a fresh random salt and the matching v2 proof for a
// key string. Used when ESTABLISHING a client-managed key (project create / key
// rotation).
func GenerateKeyProof(key string) (saltB64, proofB64 string, iterations int, err error) {
	salt := make([]byte, keyProofSaltLen)
	if _, err = io.ReadFull(rand.Reader, salt); err != nil {
		return "", "", 0, err
	}
	saltB64 = base64.StdEncoding.EncodeToString(salt)
	proofB64, err = DeriveKeyProof(key, saltB64, KeyProofIterations)
	if err != nil {
		return "", "", 0, err
	}
	return saltB64, proofB64, KeyProofIterations, nil
}

// VerifyKeyProof reports whether key matches a stored v2 proof for the given
// salt and iteration count, using a constant-time comparison. A proof in any
// other format never matches. Used to validate a user-supplied old key locally
// (against a key-history descriptor) before attempting to decrypt an old
// version — a wrong key is rejected up front.
func VerifyKeyProof(key, saltB64 string, iterations int, expectedProofB64 string) (bool, error) {
	if !strings.HasPrefix(expectedProofB64, keyProofPrefix) {
		return false, nil
	}
	got, err := DeriveKeyProof(key, saltB64, iterations)
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(expectedProofB64)) == 1, nil
}
