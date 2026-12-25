package dotenv

import (
	"context"
	"net/http"
)

const organizationsPath = "/api/v1/organizations"

// OrganizationsService handles organization operations
type OrganizationsService struct {
	client *Client
}

// List returns all organizations for the authenticated user
func (s *OrganizationsService) List(ctx context.Context, opts *ListOptions) ([]*Organization, *http.Response, error) {
	ctx = WithRequestResource(ctx, resourceOrganization, "")
	u := organizationsPath
	u = addOptions(u, opts)

	req, err := s.client.NewRequest(ctx, "GET", u, nil)
	if err != nil {
		return nil, nil, err
	}

	var apiResp JSONAPIResponse
	resp, err := s.client.Do(ctx, req, &apiResp)
	if err != nil {
		return nil, resp, err
	}

	// Parse JSON:API response
	orgs, err := decodeResourceList[Organization](apiResp.Data)
	if err != nil {
		return nil, resp, err
	}

	return orgs, resp, nil
}

// Get returns a single organization by its ULID; the API does not look
// organizations up by slug.
func (s *OrganizationsService) Get(ctx context.Context, ulid string) (*Organization, *http.Response, error) {
	ctx = WithRequestResource(ctx, resourceOrganization, ulid)
	u, err := apiPath("organizations", ulid)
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

	org := new(Organization)
	if err := decodeResource(apiResp.Data, org); err != nil {
		return nil, resp, err
	}

	return org, resp, nil
}

// Create creates a new organization
func (s *OrganizationsService) Create(ctx context.Context, org *OrganizationCreateRequest) (*Organization, *http.Response, error) {
	u := organizationsPath

	req, err := s.client.NewRequest(ctx, "POST", u, org)
	if err != nil {
		return nil, nil, err
	}

	var apiResp JSONAPIResponse
	resp, err := s.client.Do(ctx, req, &apiResp)
	if err != nil {
		return nil, resp, err
	}

	organization := new(Organization)
	if err := decodeResource(apiResp.Data, organization); err != nil {
		return nil, resp, err
	}

	return organization, resp, nil
}

// Update updates an organization
func (s *OrganizationsService) Update(
	ctx context.Context, id string, org *OrganizationUpdateRequest,
) (*Organization, *http.Response, error) {
	ctx = WithRequestResource(ctx, resourceOrganization, id)
	u, err := apiPath("organizations", id)
	if err != nil {
		return nil, nil, err
	}

	req, err := s.client.NewRequest(ctx, "PATCH", u, org)
	if err != nil {
		return nil, nil, err
	}

	var apiResp JSONAPIResponse
	resp, err := s.client.Do(ctx, req, &apiResp)
	if err != nil {
		return nil, resp, err
	}

	organization := new(Organization)
	if err := decodeResource(apiResp.Data, organization); err != nil {
		return nil, resp, err
	}

	return organization, resp, nil
}

// Delete deletes an organization
func (s *OrganizationsService) Delete(ctx context.Context, id string) (*http.Response, error) {
	ctx = WithRequestResource(ctx, resourceOrganization, id)
	u, err := apiPath("organizations", id)
	if err != nil {
		return nil, err
	}

	req, err := s.client.NewRequest(ctx, "DELETE", u, nil)
	if err != nil {
		return nil, err
	}

	return s.client.Do(ctx, req, nil)
}
