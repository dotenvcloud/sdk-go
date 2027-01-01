package dotenv

import (
	"time"
)

// Organization represents a DotEnv organization
type Organization struct {
	ID   string `json:"id"`
	ULID string `json:"ulid"`
	Name string `json:"name"`
	// Deprecated: the API no longer sends an organization slug, so Slug is
	// always empty. Use ULID to identify an organization.
	Slug      string    `json:"slug"`
	Status    string    `json:"status"`
	PlanName  string    `json:"plan_name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Project represents a DotEnv project
type Project struct {
	ID               string    `json:"id"`
	ULID             string    `json:"ulid"`
	OrganizationID   string    `json:"organization_id"`
	Name             string    `json:"name"`
	Slug             string    `json:"slug"`
	Description      string    `json:"description"`
	SecretFormat     string    `json:"secret_format"`
	EncryptionType   string    `json:"encryption_type"` // "server" or "client"
	HasSecrets       bool      `json:"has_secrets"`
	SecretCount      int       `json:"secret_count"`
	EnvironmentCount int       `json:"environment_count"`
	TargetCount      int       `json:"target_count"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// Target represents a deployment target
type Target struct {
	ID               string    `json:"id"`
	ProjectID        string    `json:"project_id"`
	Name             string    `json:"name"`
	Slug             string    `json:"slug"`
	Description      string    `json:"description"`
	EnvironmentCount int       `json:"environment_count"`
	SecretCount      int       `json:"secret_count"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// Environment represents an environment
type Environment struct {
	ID          string    `json:"id"`
	ProjectID   string    `json:"project_id"`
	TargetID    string    `json:"target_id"`
	Name        string    `json:"name"`
	Slug        string    `json:"slug"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Secret represents an encrypted secret
type Secret struct {
	ID              string    `json:"id"`
	ProjectID       string    `json:"project_id"`
	TargetID        *string   `json:"target_id,omitempty"`
	EnvironmentID   *string   `json:"environment_id,omitempty"`
	Key             string    `json:"key"`
	Value           string    `json:"value"` // Encrypted value
	IsEncrypted     bool      `json:"is_encrypted"`
	EncryptionKeyID string    `json:"encryption_key_id"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// EncryptionKey represents an encryption key descriptor returned by the
// encryption-key endpoint.
//
//   - Managed == "server": Key holds the raw key.
//   - Managed == "client": Key is empty (the server never holds it). KeyCheckSalt
//     and KeyCheckIterations are the PBKDF2 parameters the client uses to compute
//     the proof it must send on every write (see DeriveKeyProof).
type EncryptionKey struct {
	ID              string    `json:"id"`
	ProjectID       string    `json:"project_id"`
	Key             string    `json:"key"` // server-managed only
	IsActive        bool      `json:"is_active"`
	IsClientManaged bool      `json:"is_client_managed"`
	CreatedAt       time.Time `json:"created_at"`

	Managed            string `json:"managed,omitempty"` // "server" | "client"
	Version            int    `json:"version,omitempty"`
	KeyCheckSalt       string `json:"key_check_salt,omitempty"`
	KeyCheckIterations int    `json:"key_check_iterations,omitempty"`
}

// API Response Types for JSON:API format
type JSONAPIResponse struct {
	Data     any            `json:"data"`
	Meta     *Meta          `json:"meta,omitempty"`
	Links    *Links         `json:"links,omitempty"`
	Included []any          `json:"included,omitempty"`
	Errors   []JSONAPIError `json:"errors,omitempty"`
}

// JSONAPIData represents a JSON:API data element
type JSONAPIData struct {
	Type          string         `json:"type"`
	ID            string         `json:"id"`
	Attributes    any            `json:"attributes"`
	Relationships map[string]any `json:"relationships,omitempty"`
}

// JSONAPIError represents a JSON:API error
type JSONAPIError struct {
	Status string `json:"status"`
	Code   string `json:"code"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

// Meta contains pagination metadata
type Meta struct {
	CurrentPage int `json:"current_page"`
	From        int `json:"from"`
	LastPage    int `json:"last_page"`
	PerPage     int `json:"per_page"`
	To          int `json:"to"`
	Total       int `json:"total"`
}

// Links contains pagination links
type Links struct {
	First string `json:"first"`
	Last  string `json:"last"`
	Prev  string `json:"prev"`
	Next  string `json:"next"`
}

// Request types

// StoreSecretsRequest upserts the already-encrypted .env blob for a level
// (the deepest of project/target/environment provided).
type StoreSecretsRequest struct {
	Project     string `json:"project"`
	Target      string `json:"target,omitempty"`
	Environment string `json:"environment,omitempty"`
	Content     string `json:"content"`
	// Deprecated: send KeyProofV2.
	KeyProof string `json:"key_proof,omitempty"`
	// KeyProofV2 proves the client holds the project's key (client-managed
	// only, see DeriveKeyProof); the server rejects a mismatch so a wrong key
	// cannot corrupt secrets.
	KeyProofV2 string `json:"key_proof_v2,omitempty"`
	// NoBackup skips writing a backup version for this write.
	NoBackup bool `json:"no_backup,omitempty"`
}

// ProjectCreateOptions carries encryption setup for project creation. For
// client-managed projects the client computes the key proof (KeyCheck/Salt/
// Iterations via DeriveKeyProof) and registers it here so future pushes verify.
type ProjectCreateOptions struct {
	StorageMode        string // "server" | "client" (empty defers to the server default)
	EncryptionKey      string // server-managed: explicit key (else the server generates one)
	KeyHint            string
	KeyCheck           string // client-managed: key proof (see GenerateKeyProof)
	KeyCheckSalt       string // client-managed: base64 salt
	KeyCheckIterations int    // client-managed: PBKDF2 iteration count
}

// DeleteSecretsRequest clears the secrets blob for a level.
type DeleteSecretsRequest struct {
	Project     string `json:"project"`
	Target      string `json:"target,omitempty"`
	Environment string `json:"environment,omitempty"`
	// NoBackup purges history and hard-deletes; requires Confirmed.
	NoBackup  bool `json:"no_backup,omitempty"`
	Confirmed bool `json:"confirmed,omitempty"`
}

// SecretVersion is the metadata of a single backup version (no content).
type SecretVersion struct {
	ID                   string         `json:"-"`
	Action               string         `json:"action"`
	SizeBytes            int            `json:"size_bytes"`
	IsClientEncrypted    bool           `json:"is_client_encrypted"`
	EncryptionKeyVersion string         `json:"encryption_key_version"`
	KeyVersion           string         `json:"key_version,omitempty"`
	CreatedAt            string         `json:"created_at"`
	CreatedBy            *VersionActor  `json:"created_by,omitempty"`
	Metadata             map[string]any `json:"metadata,omitempty"`
	// Locked is true when this version is outside the organization plan's
	// retention window: its metadata is still listed, but Get/Restore return
	// ErrVersionLocked until the plan is upgraded. Older servers omit the field
	// (defaults to false).
	Locked       bool   `json:"locked,omitempty"`
	LockedReason string `json:"locked_reason,omitempty"`
}

// VersionActor identifies who created a version.
type VersionActor struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// SecretVersionContent is a version plus its encrypted blob and key descriptor.
type SecretVersionContent struct {
	SecretVersion
	Content string                `json:"content"`
	Key     *EncryptionKeyVersion `json:"key,omitempty"`
}

// EncryptionKeyVersion is one key in the project's key history. It never exposes
// server-managed key material; for client-managed keys it carries the proof so
// callers can validate a user-supplied old key locally.
type EncryptionKeyVersion struct {
	Version            string `json:"version"`
	Managed            string `json:"managed"`
	KeyCheck           string `json:"key_check,omitempty"`
	KeyCheckSalt       string `json:"key_check_salt,omitempty"`
	KeyCheckIterations int    `json:"key_check_iterations,omitempty"`
	IsActive           bool   `json:"is_active"`
	CreatedAt          string `json:"created_at"`
	RotatedAt          string `json:"rotated_at,omitempty"`
}

// VersionListOptions controls version history pagination.
type VersionListOptions struct {
	Page    int
	PerPage int
}

// RestoreVersionRequest carries the optional client re-encrypted content and the
// current key proof, needed only when restoring a client-managed old-key version.
type RestoreVersionRequest struct {
	Content string `json:"content,omitempty"`
	// Deprecated: send KeyProofV2.
	KeyProof   string `json:"key_proof,omitempty"`
	KeyProofV2 string `json:"key_proof_v2,omitempty"`
}

// PurgeHistoryRequest purges version history for a level or the whole project.
type PurgeHistoryRequest struct {
	Project     string `json:"project"`
	Target      string `json:"target,omitempty"`
	Environment string `json:"environment,omitempty"`
	Scope       string `json:"scope,omitempty"` // "level" (default) | "project"
	Confirmed   bool   `json:"confirmed"`
}

// PendingVersion is a historical version awaiting client re-encryption.
type PendingVersion struct {
	ID         int    `json:"id"`
	Content    string `json:"content"`
	KeyVersion string `json:"key_version"`
}

// ReencryptedVersion is a version re-encrypted under the current key by the client.
type ReencryptedVersion struct {
	ID      int    `json:"id"`
	Content string `json:"content"`
}

// RotatedSecret is one secret re-encrypted under the NEW key during a
// client-managed rotation. The ID is a string per the API contract (distinct
// from ReencryptedVersion, whose integer IDs identify version rows).
type RotatedSecret struct {
	ID      string `json:"id"`
	Content string `json:"content"`
}

// ClientKeyRotationRequest rotates a client-managed key: the re-encrypted current
// secrets plus the new key's proof, and an optional history policy.
type ClientKeyRotationRequest struct {
	Secrets            []RotatedSecret `json:"secrets"`
	KeyCheck           string          `json:"key_check"`
	KeyCheckSalt       string          `json:"key_check_salt"`
	KeyCheckIterations int             `json:"key_check_iterations"`
	HistoryPolicy      string          `json:"history_policy,omitempty"`
}

// RotateOptions controls server-managed key rotation.
type RotateOptions struct {
	HistoryPolicy string `json:"history_policy,omitempty"` // "keep" | "re_encrypt"
}

// OrganizationCreateRequest represents a request to create an organization
type OrganizationCreateRequest struct {
	Name string `json:"name"`
	Slug string `json:"slug,omitempty"`
}

// OrganizationUpdateRequest represents a request to update an organization
type OrganizationUpdateRequest struct {
	Name *string `json:"name,omitempty"`
	Slug *string `json:"slug,omitempty"`
}

// RetrieveParams represents parameters for retrieving secrets
type RetrieveParams struct {
	Project     string `json:"project"`
	Target      string `json:"target,omitempty"`
	Environment string `json:"environment,omitempty"`
	Action      string `json:"action,omitempty"` // read, decrypt, key:retrieve (default: read)
	Merge       string `json:"merge,omitempty"`  // 'true' or 'false' (default: 'false')
	Raw         bool   `json:"raw,omitempty"`    // Simple key-value output
	Filters     struct {
		Names  []string `json:"names,omitempty"`
		Tags   []string `json:"tags,omitempty"`
		Search string   `json:"search,omitempty"`
	} `json:"filters"`
}

// Options for API calls
type ListOptions struct {
	Page    int
	PerPage int
	Sort    string
	Filter  map[string]string
}

// EncryptionMode represents the encryption mode
type EncryptionMode string

const (
	EncryptionModeServerManaged EncryptionMode = "server_managed"
	EncryptionModeClientManaged EncryptionMode = "client_managed"
	EncryptionModeHybrid        EncryptionMode = "hybrid"
)

// SecretsHierarchyResponse represents the hierarchical secrets response from the API
type SecretsHierarchyResponse struct {
	Data struct {
		Type       string `json:"type"`
		Attributes struct {
			Encrypted bool                   `json:"encrypted"`
			Format    string                 `json:"format"`
			Levels    map[string]SecretLevel `json:"levels"`
		} `json:"attributes"`
	} `json:"data"`
	Meta struct {
		APIPath   string `json:"api_path"`
		Format    string `json:"format"`
		Merged    string `json:"merged"`
		Timestamp string `json:"timestamp"`
		Hierarchy struct {
			Project     string  `json:"project"`
			Target      *string `json:"target"`
			Environment *string `json:"environment"`
		} `json:"hierarchy"`
		Action string `json:"action"`
	} `json:"meta"`
}

// RetrieveResult is the response of SecretsService.Retrieve.
type RetrieveResult struct {
	Data struct {
		Type       string             `json:"type"`
		Attributes RetrieveAttributes `json:"attributes"`
	} `json:"data"`
	Meta RetrieveMeta `json:"meta"`
}

// RetrieveAttributes holds the merged content (merge "true" or "both") and/or
// the per-level blobs (merge "false" or "both").
type RetrieveAttributes struct {
	Encrypted bool                   `json:"encrypted"`
	Format    string                 `json:"format"`
	Content   string                 `json:"content,omitempty"`
	Levels    map[string]SecretLevel `json:"levels,omitempty"`
}

// RetrieveMeta describes a Retrieve response.
type RetrieveMeta struct {
	APIPath   string `json:"api_path"`
	Format    string `json:"format"`
	Merged    string `json:"merged"`
	Timestamp string `json:"timestamp"`
	Hierarchy struct {
		Project     string  `json:"project"`
		Target      *string `json:"target"`
		Environment *string `json:"environment"`
	} `json:"hierarchy"`
	Action string `json:"action"`
}

// SecretLevel represents a single level of secrets in the hierarchy
type SecretLevel struct {
	ID        int    `json:"id,omitempty"` // secret id, used as RotatedSecret.ID
	Encrypted bool   `json:"encrypted"`
	Content   string `json:"content"`
	Source    string `json:"source"`
}
