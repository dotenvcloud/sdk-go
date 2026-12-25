package dotenv

import (
	"context"
	"fmt"
	"net/http"
)

// TargetsService handles target operations
type TargetsService struct {
	client *Client
}

// List returns all targets for a project
func (s *TargetsService) List(ctx context.Context, projectSlug string, opts *ListOptions) ([]*Target, *http.Response, error) {
	if err := s.client.requireOrganization(); err != nil {
		return nil, nil, err
	}
	if projectSlug == "" {
		return nil, nil, fmt.Errorf("project identifier cannot be empty")
	}

	ctx = WithRequestResource(ctx, resourceTarget, "")
	u, err := apiPath(s.client.organization, projectSlug, "targets")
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

	targets, err := decodeResourceList[Target](apiResp.Data)
	if err != nil {
		return nil, resp, err
	}

	return targets, resp, nil
}

// Get returns a single target
func (s *TargetsService) Get(ctx context.Context, projectSlug, targetSlug string) (*Target, *http.Response, error) {
	if err := s.client.requireOrganization(); err != nil {
		return nil, nil, err
	}
	ctx = WithRequestResource(ctx, resourceTarget, targetSlug)
	u, err := apiPath(s.client.organization, projectSlug, targetSlug)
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

	target := new(Target)
	if err := decodeResource(apiResp.Data, target); err != nil {
		return nil, resp, err
	}

	return target, resp, nil
}

// Create creates a new target
func (s *TargetsService) Create(ctx context.Context, projectSlug string, target *Target) (*Target, *http.Response, error) {
	if err := s.client.requireOrganization(); err != nil {
		return nil, nil, err
	}
	u, err := apiPath(s.client.organization, projectSlug, "targets")
	if err != nil {
		return nil, nil, err
	}

	// Flat body, matching the API's StoreTargetApiRequest.
	reqData := map[string]any{
		fieldName: target.Name,
	}
	if target.Description != "" {
		reqData["description"] = target.Description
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

	t := new(Target)
	if err := decodeResource(apiResp.Data, t); err != nil {
		return nil, resp, err
	}

	return t, resp, nil
}

// Update updates an existing target
func (s *TargetsService) Update(ctx context.Context, projectSlug, targetSlug string, target *Target) (*Target, *http.Response, error) {
	if err := s.client.requireOrganization(); err != nil {
		return nil, nil, err
	}
	ctx = WithRequestResource(ctx, resourceTarget, targetSlug)
	u, err := apiPath(s.client.organization, projectSlug, targetSlug)
	if err != nil {
		return nil, nil, err
	}

	// Flat body, matching the API's UpdateTargetApiRequest. Only populated
	// fields are sent so partial (PATCH) updates work.
	reqData := map[string]any{}
	if target.Name != "" {
		reqData[fieldName] = target.Name
	}
	if target.Description != "" {
		reqData["description"] = target.Description
	}
	if target.Slug != "" {
		reqData["slug"] = target.Slug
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

	t := new(Target)
	if err := decodeResource(apiResp.Data, t); err != nil {
		return nil, resp, err
	}

	return t, resp, nil
}

// Delete deletes a target
func (s *TargetsService) Delete(ctx context.Context, projectSlug, targetSlug string) (*http.Response, error) {
	if err := s.client.requireOrganization(); err != nil {
		return nil, err
	}
	ctx = WithRequestResource(ctx, resourceTarget, targetSlug)
	u, err := apiPath(s.client.organization, projectSlug, targetSlug)
	if err != nil {
		return nil, err
	}

	req, err := s.client.NewRequest(ctx, "DELETE", u, nil)
	if err != nil {
		return nil, err
	}

	return s.client.Do(ctx, req, nil)
}
