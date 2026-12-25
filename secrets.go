package dotenv

import (
	"context"
	"net/http"
)

// SecretsService handles secret operations.
//
// Secrets are stored as one encrypted .env blob per level (project, target or
// environment) — mirroring the web app (the source of truth). Reads return the
// per-level blob; writes upsert/clear the per-level blob.
type SecretsService struct {
	client *Client
}

// GetProjectSecrets retrieves secrets for a project with optional target and environment
func (s *SecretsService) GetProjectSecrets(
	ctx context.Context, project, target, environment string,
) (*SecretsHierarchyResponse, *http.Response, error) {
	if err := s.client.requireOrganization(); err != nil {
		return nil, nil, err
	}

	// Build URL with path segments, NOT query parameters
	// Using the SHORT format as confirmed by curl tests
	segments := []string{s.client.organization, project}
	if target != "" {
		segments = append(segments, target)
		if environment != "" {
			segments = append(segments, environment)
		}
	}
	u, err := apiPath(append(segments, "secrets")...)
	if err != nil {
		return nil, nil, err
	}

	req, err := s.client.NewRequest(ctx, "GET", u, nil)
	if err != nil {
		return nil, nil, err
	}

	var apiResp SecretsHierarchyResponse
	resp, err := s.client.Do(ctx, req, &apiResp)
	if err != nil {
		return nil, resp, err
	}

	return &apiResp, resp, nil
}

const defaultRetrieveAction = "read"

// Retrieve fetches secrets for params.Action "read" (default) or "decrypt".
// Raw is ignored: the JSON response is always requested. "key:retrieve"
// returns a different shape; use Encryption.GetEncryptionKey instead.
func (s *SecretsService) Retrieve(ctx context.Context, params RetrieveParams) (*RetrieveResult, *http.Response, error) {
	if err := s.client.requireOrganization(); err != nil {
		return nil, nil, err
	}
	ctx = withDeepestResource(ctx, params.Project, params.Target, params.Environment)
	u, err := apiPath(s.client.organization, "secrets", "retrieve")
	if err != nil {
		return nil, nil, err
	}

	if params.Action == "" {
		params.Action = defaultRetrieveAction
	}
	params.Raw = false

	req, err := s.client.NewRequest(ctx, "POST", u, params)
	if err != nil {
		return nil, nil, err
	}

	var result RetrieveResult
	resp, err := s.client.Do(ctx, req, &result)
	if err != nil {
		return nil, resp, err
	}

	return &result, resp, nil
}

// RetrieveSecrets fetches secrets with complex queries
//
// Deprecated: use Retrieve.
func (s *SecretsService) RetrieveSecrets(ctx context.Context, params RetrieveParams) (map[string]string, *http.Response, error) {
	if err := s.client.requireOrganization(); err != nil {
		return nil, nil, err
	}
	u, err := apiPath(s.client.organization, "secrets", "retrieve")
	if err != nil {
		return nil, nil, err
	}

	// Default action to 'read' if not specified
	if params.Action == "" {
		params.Action = defaultRetrieveAction
	}

	req, err := s.client.NewRequest(ctx, "POST", u, params)
	if err != nil {
		return nil, nil, err
	}

	// If raw is true, API returns simple key-value object
	if params.Raw {
		var result map[string]string
		rawResp, rawErr := s.client.Do(ctx, req, &result)
		if rawErr != nil {
			return nil, rawResp, rawErr
		}
		return result, rawResp, nil
	}

	// Otherwise, API returns structured response
	var apiResp JSONAPIResponse
	resp, err := s.client.Do(ctx, req, &apiResp)
	if err != nil {
		return nil, resp, err
	}

	// Parse secrets from structured response
	secrets := make(map[string]string)
	if data, ok := apiResp.Data.(map[string]any); ok {
		// Handle grouped or merged response structure
		if secretsData, ok := data["secrets"].(map[string]any); ok {
			for k, v := range secretsData {
				if str, ok := v.(string); ok {
					secrets[k] = str
				}
			}
		}
	}

	return secrets, resp, nil
}

// StoreSecrets upserts the encrypted .env blob for a level (the deepest of
// project/target/environment provided; target/environment may be empty).
// content must already be encrypted — it is the inverse of the per-level
// content returned by GetProjectSecrets. keyProof is sent as the pre-v2 proof;
// use StoreSecretsWithProofs to send both formats.
func (s *SecretsService) StoreSecrets(ctx context.Context, project, target, environment, content, keyProof string) (*http.Response, error) {
	return s.StoreSecretsWithProofs(ctx, project, target, environment, content, KeyProofs{Legacy: keyProof}, false)
}

// withDeepestResource tags the request with the deepest hierarchy level
// (environment > target > project). On a 404 the error then names the most
// likely missing resource — e.g. "environment 'production2' not found" — rather
// than a generic "secret not found", since these endpoints fail when the
// project/target/environment path can't be resolved.
func withDeepestResource(ctx context.Context, project, target, environment string) context.Context {
	switch {
	case environment != "":
		return WithRequestResource(ctx, resourceEnvironment, environment)
	case target != "":
		return WithRequestResource(ctx, resourceTarget, target)
	default:
		return WithRequestResource(ctx, resourceProject, project)
	}
}

// StoreSecretsWithOptions is StoreSecrets with a noBackup flag that skips writing
// a backup version for this write.
func (s *SecretsService) StoreSecretsWithOptions(
	ctx context.Context, project, target, environment, content, keyProof string, noBackup bool,
) (*http.Response, error) {
	return s.StoreSecretsWithProofs(ctx, project, target, environment, content, KeyProofs{Legacy: keyProof}, noBackup)
}

// StoreSecretsWithProofs stores a level's encrypted blob, sending both key
// proof formats (see DeriveKeyProofs) for client-managed projects.
func (s *SecretsService) StoreSecretsWithProofs(
	ctx context.Context, project, target, environment, content string, proofs KeyProofs, noBackup bool,
) (*http.Response, error) {
	if err := s.client.requireOrganization(); err != nil {
		return nil, err
	}
	ctx = withDeepestResource(ctx, project, target, environment)
	u, err := apiPath(s.client.organization, "secrets", "store")
	if err != nil {
		return nil, err
	}

	body := StoreSecretsRequest{
		Project:     project,
		Target:      target,
		Environment: environment,
		Content:     content,
		KeyProof:    proofs.Legacy,
		KeyProofV2:  proofs.V2,
		NoBackup:    noBackup,
	}

	req, err := s.client.NewRequest(ctx, "POST", u, body)
	if err != nil {
		return nil, err
	}

	return s.client.Do(ctx, req, nil)
}

// DeleteSecretLevel clears (deletes) the secrets blob for the deepest provided level.
func (s *SecretsService) DeleteSecretLevel(ctx context.Context, project, target, environment string) (*http.Response, error) {
	if err := s.client.requireOrganization(); err != nil {
		return nil, err
	}
	ctx = withDeepestResource(ctx, project, target, environment)
	u, err := apiPath(s.client.organization, "secrets", "delete")
	if err != nil {
		return nil, err
	}

	body := DeleteSecretsRequest{
		Project:     project,
		Target:      target,
		Environment: environment,
	}

	req, err := s.client.NewRequest(ctx, "POST", u, body)
	if err != nil {
		return nil, err
	}

	return s.client.Do(ctx, req, nil)
}

// DeleteSecretLevelWithOptions is DeleteSecretLevel with a noBackup flag. When
// noBackup is true the level's history is purged and the row hard-deleted, so
// confirmed is sent as required by the server.
func (s *SecretsService) DeleteSecretLevelWithOptions(
	ctx context.Context, project, target, environment string, noBackup bool,
) (*http.Response, error) {
	if err := s.client.requireOrganization(); err != nil {
		return nil, err
	}
	ctx = withDeepestResource(ctx, project, target, environment)
	u, err := apiPath(s.client.organization, "secrets", "delete")
	if err != nil {
		return nil, err
	}

	body := DeleteSecretsRequest{
		Project:     project,
		Target:      target,
		Environment: environment,
		NoBackup:    noBackup,
		Confirmed:   noBackup,
	}

	req, err := s.client.NewRequest(ctx, "POST", u, body)
	if err != nil {
		return nil, err
	}

	return s.client.Do(ctx, req, nil)
}
