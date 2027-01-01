# DotEnv Go SDK

Official Go SDK for the DotEnv API - secure environment variable management for your applications.

## Installation

```bash
go get github.com/dotenvcloud/sdk-go
```

## Quick Start

```go
package main

import (
    "context"
    "fmt"
    "log"
    
    dotenv "github.com/dotenvcloud/sdk-go"
)

func main() {
    // Initialize client
    client := dotenv.NewClient(
        dotenv.WithAPIKey("your-api-key"),
        dotenv.WithOrganization("your-org"),
    )
    
    // List organizations
    orgs, _, err := client.Organizations.List(context.Background(), nil)
    if err != nil {
        log.Fatal(err)
    }
    
    for _, org := range orgs {
        fmt.Printf("Organization: %s\n", org.Name)
    }
}
```

## Configuration

### Custom Base URL

```go
client := dotenv.NewClient(
    dotenv.WithAPIKey("your-api-key"),
    dotenv.WithBaseURL("https://api.custom.dotenv.cloud"),
)
```

### Custom HTTP Client

```go
httpClient := &http.Client{
    Timeout: 60 * time.Second,
}
client := dotenv.NewClient(
    dotenv.WithAPIKey("your-api-key"),
    dotenv.WithHTTPClient(httpClient),
)
```

### Development Mode

For local development with self-signed certificates. The variable is ignored unless the base URL is `localhost`, a loopback address, or a `.test` or `.localhost` host. While it applies, redirects to any other host are refused:

```bash
export DOTENV_TLS_SKIP_VERIFY=true
export DOTENV_BASE_URL=https://dotenv.test
```

## API Coverage

### Organizations
- `List(ctx, opts)` - List all organizations
- `Get(ctx, slug)` - Get a specific organization

### Projects
- `List(ctx, opts)` - List projects in the client's organization
- `Get(ctx, projectSlug)` - Get a specific project
- `Create(ctx, project, opts)` - Create a new project
- `Update(ctx, projectSlug, project)` - Update a project
- `Delete(ctx, projectSlug)` - Delete a project

### Secrets
- `GetProjectSecrets(ctx, project, target, environment)` - Get each level's encrypted blob; `Levels[name].ID` is the level's secret id, sent as `RotatedSecret.ID` (`strconv.Itoa`) to `RotateClientKeys`
- `Retrieve(ctx, params)` - Retrieve secrets (`Action` "read" or "decrypt", `Merge` "false", "true" or "both"); returns merged `Content` and/or per-level `Levels` plus `Meta`
- `RetrieveSecrets(ctx, params)` - Deprecated: use `Retrieve`
- `StoreSecrets(ctx, project, target, environment, content, keyProof)` / `StoreSecretsWithOptions(..., noBackup)` - Store a level's encrypted blob; `keyProof` is the v2 key proof (client-managed projects)
- `DeleteSecretLevel(ctx, project, target, environment)` / `DeleteSecretLevelWithOptions(..., noBackup)` - Clear a level's blob

### Targets & Environments
- `Targets.List(ctx, projectSlug, opts)` - List targets
- `Environments.List(ctx, projectSlug, targetSlug, opts)` - List environments

### Encryption
- `GetEncryptionKey(ctx, project)` - Get the active encryption key descriptor
- `GetKeyHistory(ctx, project)` - List encryption key version history
- `RotateEncryptionKey(ctx, project, opts)` - Rotate a server-managed key
- `RotateClientKeys(ctx, project, req)` - Rotate a client-managed key
- `ListPendingReencrypt(ctx, project, limit)` / `SubmitReencryptedHistory(ctx, project, versions, keyProof)` - Client-driven history re-encryption
- `DeriveKeyProof(key, salt, iterations)` - The v2 key proof to send on writes
- `GenerateKeyProof(key)` - Salt and v2 proof for a new client-managed key
- `VerifyKeyProof(key, salt, iterations, proof)` - Validate a key against a v2 proof

### Secret Versions
- `SecretVersions.List(ctx, project, target, environment, opts)` - List backup version history
- `SecretVersions.Get(ctx, versionID)` - Fetch a version (encrypted content + key descriptor)
- `SecretVersions.Restore(ctx, versionID, req)` - Restore a version (append-only)
- `SecretVersions.Delete(ctx, versionID)` - Delete a single version
- `SecretVersions.PurgeHistory(ctx, req)` - Purge level/project history

## Encryption

The SDK provides built-in AES-256-GCM encryption. For a client-managed project the data key is derived from your key with PBKDF2-HMAC-SHA256, using the salt and iteration count stored with the project's key proof (`KeyCheckSalt`, `KeyCheckIterations`):

```go
// A new key: generate its salt, iteration count and v2 proof
salt, proof, iterations, err := dotenv.GenerateKeyProof(key)
if err != nil {
    log.Fatal(err)
}

// Encrypt data
encrypted, err := dotenv.EncryptWithKey("sensitive-data", key, salt, iterations)
if err != nil {
    log.Fatal(err)
}

// Decrypt data
decrypted, err := dotenv.DecryptWithKey(encrypted, key, salt, iterations)
if err != nil {
    log.Fatal(err)
}
```

`DeriveDataKey` returns the 32-byte data key for use with `EncryptWithDataKey` / `DecryptWithDataKey` when encrypting many values.

A ciphertext that is not valid base64, is too short, or does not open under the key returns an error that matches `errors.Is(err, dotenv.ErrDecryptionFailed)`.

Deprecated, kept for compatibility: `Encrypt`, `Decrypt`, `DeriveProjectKey`, `EncryptWithProjectKey` and `DecryptWithProjectKey` pad or truncate the key to 32 bytes; `DecryptWithLegacyProjectKey` reads data written that way under a key without a salt. `DeriveLegacyKeyProof` and `DeriveKeyProofs` remain, but the server accepts only the v2 proof.

## Error Handling

The SDK provides typed errors for common scenarios:

```go
project, _, err := client.Projects.Get(ctx, "my-project")
if err != nil {
    if dotenv.IsNotFound(err) {
        // Handle not found
    } else if dotenv.IsUnauthorized(err) {
        // Handle unauthorized
    } else if dotenv.IsRateLimited(err) {
        rateLimitErr := err.(*dotenv.ErrRateLimited)
        // Wait for rateLimitErr.RetryAfter seconds
    } else if dotenv.IsValidation(err) {
        validationErr := err.(*dotenv.ErrValidation)
        // Handle validation errors
    } else if dotenv.IsForbidden(err) {
        forbiddenErr := err.(*dotenv.ErrForbidden)
        // forbiddenErr.RequiredPermission names the missing permission, when the server sends it
    } else if dotenv.IsPlanLimitExceeded(err) {
        limitErr := err.(*dotenv.ErrPlanLimitExceeded)
        // limitErr.UpgradeURL links to the organization's billing page, when the server sends it
    } else if dotenv.IsPaymentOverdue(err) {
        overdueErr := err.(*dotenv.ErrPaymentOverdue)
        // overdueErr.PayURL links to the overdue invoice
    }
}
```

Every code the API sends has a `Code` constant in `error_codes.go` to compare with the response's `ErrorCode`:

```go
var apiErr *dotenv.ErrorResponse
if errors.As(err, &apiErr) && apiErr.ErrorCode == dotenv.CodeRotationInProgress {
    // A key rotation is running on this project
}
```

## Advanced Usage

### Pagination

```go
opts := &dotenv.ListOptions{
    Page:    2,
    PerPage: 50,
    Sort:    "name",
}

projects, resp, err := client.Projects.List(ctx, opts)
// Check resp for pagination metadata
```

### Filtering

```go
opts := &dotenv.ListOptions{
    Filter: map[string]string{
        "status": "active",
        "has_secrets": "true",
    },
}
```

### Retrieving Secrets

```go
out, _, err := client.Secrets.Retrieve(ctx, dotenv.RetrieveParams{
    Project:     "my-project",
    Target:      "production",
    Environment: "web",
    Action:      "decrypt",
    Merge:       "true",
})
if err != nil {
    log.Fatal(err)
}
fmt.Print(out.Data.Attributes.Content)
```

`Merge` "true" or "both" requires `Action: "decrypt"`, which only server-managed projects support (`Encrypted` is `true` and `Content` is empty otherwise). With `Merge: "false"` each level is returned under `out.Data.Attributes.Levels` ("project", "target", "environment") with its secret `ID`, `Content` and `Source`; for client-managed projects the content is encrypted and is decrypted locally.

### Context Support

All methods support context for cancellation:

```go
ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
defer cancel()

secrets, _, err := client.Secrets.GetProjectSecrets(ctx, "project-slug", "", "")
```

## Retry Logic

The SDK automatically retries failed requests with exponential backoff:
- 429 responses are retried for every method, after `Retry-After` (capped at 30 seconds)
- Network errors and 500/502/503/504 are retried for idempotent methods only: GET, HEAD, OPTIONS, PUT, DELETE (never POST or PATCH)
- Maximum of 3 retry attempts
- Exponential backoff with jitter (1s, 2s, 4s, capped at 30s)

## Testing

Run tests:
```bash
go test ./...
```

Run with coverage:
```bash
go test -cover ./...
```

## Examples

See the [examples](examples/) directory for more detailed usage examples.

## Contributing

Please read CONTRIBUTING.md for details on our code of conduct and the process for submitting pull requests.

## License

This project is licensed under the MIT License - see the LICENSE file for details.