package dotenv

import (
	"context"
	"fmt"
	"net/http"
)

// EnvironmentsService handles environment operations
type EnvironmentsService struct {
	client *Client
}

// List returns all environments for a project and target
func (s *EnvironmentsService) List(
	ctx context.Context, projectSlug, targetSlug string, opts *ListOptions,
) ([]*Environment, *http.Response, error) {
	if err := s.client.requireOrganization(); err != nil {
		return nil, nil, err
	}
	if projectSlug == "" {
		return nil, nil, fmt.Errorf("project identifier cannot be empty")
	}
	if targetSlug == "" {
		return nil, nil, fmt.Errorf("target identifier cannot be empty")
	}

	ctx = WithRequestResource(ctx, resourceEnvironment, "")
	u, err := apiPath(s.client.organization, projectSlug, targetSlug, "environments")
	if err != nil {
		return nil, nil, err
	}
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

	environments, err := decodeResourceList[Environment](apiResp.Data)
	if err != nil {
		return nil, resp, err
	}

	return environments, resp, nil
}

// Get returns a single environment
func (s *EnvironmentsService) Get(
	ctx context.Context, projectSlug, targetSlug, environmentSlug string,
) (*Environment, *http.Response, error) {
	if err := s.client.requireOrganization(); err != nil {
		return nil, nil, err
	}
	ctx = WithRequestResource(ctx, resourceEnvironment, environmentSlug)
	u, err := apiPath(s.client.organization, projectSlug, targetSlug, environmentSlug)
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

	environment := new(Environment)
	if err := decodeResource(apiResp.Data, environment); err != nil {
		return nil, resp, err
	}

	return environment, resp, nil
}

// Create creates a new environment
func (s *EnvironmentsService) Create(
	ctx context.Context, projectSlug, targetSlug string, environment *Environment,
) (*Environment, *http.Response, error) {
	if err := s.client.requireOrganization(); err != nil {
		return nil, nil, err
	}
	u, err := apiPath(s.client.organization, projectSlug, targetSlug, "environments")
	if err != nil {
		return nil, nil, err
	}

	// Flat body, matching the API's StoreEnvironmentApiRequest.
	reqData := map[string]any{
		fieldName: environment.Name,
	}
	if environment.Status != "" {
		reqData["status"] = environment.Status
	}
	if environment.Description != "" {
		reqData["description"] = environment.Description
	}

	req, err := s.client.NewRequest(ctx, "POST", u, reqData)
	if err != nil {
		return nil, nil, err
	}

	var apiResp JSONAPIResponse
	resp, err := s.client.Do(ctx, req, &apiResp)
	if err != nil {
		return nil, resp, err
	}

	e := new(Environment)
	if err := decodeResource(apiResp.Data, e); err != nil {
		return nil, resp, err
	}

	return e, resp, nil
}

// Update updates an existing environment
func (s *EnvironmentsService) Update(
	ctx context.Context, projectSlug, targetSlug, environmentSlug string, environment *Environment,
) (*Environment, *http.Response, error) {
	if err := s.client.requireOrganization(); err != nil {
		return nil, nil, err
	}
	ctx = WithRequestResource(ctx, resourceEnvironment, environmentSlug)
	u, err := apiPath(s.client.organization, projectSlug, targetSlug, environmentSlug)
	if err != nil {
		return nil, nil, err
	}

	// Flat body, matching the API's UpdateEnvironmentApiRequest. Only populated
	// fields are sent so partial (PATCH) updates work.
	reqData := map[string]any{}
	if environment.Name != "" {
		reqData[fieldName] = environment.Name
	}
	if environment.Status != "" {
		reqData["status"] = environment.Status
	}
	if environment.Description != "" {
		reqData["description"] = environment.Description
	}
	if environment.Slug != "" {
		reqData["slug"] = environment.Slug
	}

	req, err := s.client.NewRequest(ctx, "PATCH", u, reqData)
	if err != nil {
		return nil, nil, err
	}

	var apiResp JSONAPIResponse
	resp, err := s.client.Do(ctx, req, &apiResp)
	if err != nil {
		return nil, resp, err
	}

	e := new(Environment)
	if err := decodeResource(apiResp.Data, e); err != nil {
		return nil, resp, err
	}

	return e, resp, nil
}

// Delete deletes an environment
func (s *EnvironmentsService) Delete(ctx context.Context, projectSlug, targetSlug, environmentSlug string) (*http.Response, error) {
	if err := s.client.requireOrganization(); err != nil {
		return nil, err
	}
	ctx = WithRequestResource(ctx, resourceEnvironment, environmentSlug)
	u, err := apiPath(s.client.organization, projectSlug, targetSlug, environmentSlug)
	if err != nil {
		return nil, err
	}

	req, err := s.client.NewRequest(ctx, "DELETE", u, nil)
	if err != nil {
		return nil, err
	}

	return s.client.Do(ctx, req, nil)
}
