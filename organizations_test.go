package dotenv_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	dotenv "github.com/dotenvcloud/sdk-go"
)

const (
	testOrganizationsPath = "/api/v1/organizations"
	testPlanFree          = "free"
	testOrgPathFormat     = "/api/v1/organizations/%s"

	testCaseUnauthorized          = "unauthorized"
	testCaseNotFound              = "not found"
	testCaseForbiddenNoPermission = "forbidden - no permission"
)

func newTestOrg(id, ulid, name, slug, plan string) *dotenv.Organization {
	now := time.Now().UTC().Round(time.Second)
	return &dotenv.Organization{
		ID:        id,
		ULID:      ulid,
		Name:      name,
		Slug:      slug,
		Status:    testStatusActive,
		PlanName:  plan,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func orgResource(org *dotenv.Organization) dotenv.JSONAPIData {
	return dotenv.JSONAPIData{Type: testTypeOrganizations, ID: org.ID, Attributes: org}
}

func newOrgServer(t *testing.T, method, path string, status int, data interface{}, checkRequest func(*http.Request)) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, path, r.URL.Path)
		assert.Equal(t, method, r.Method)
		if checkRequest != nil {
			checkRequest(r)
		}

		w.Header().Set("Content-Type", testContentType)
		w.WriteHeader(status)

		switch {
		case status >= http.StatusBadRequest:
			writeAPIError(t, w, status)
		case data != nil:
			writeJSON(t, w, dotenv.JSONAPIResponse{Data: data})
		}
	}))
}

func assertOrgError(t *testing.T, err error, org *dotenv.Organization, checkError func(t *testing.T, err error)) {
	t.Helper()
	assert.Error(t, err)
	assert.Nil(t, org)
	if checkError != nil {
		checkError(t, err)
	}
}

func TestOrganizationsService_List(t *testing.T) {
	tests := []struct {
		name           string
		mockOrgs       []*dotenv.Organization
		mockStatusCode int
		wantErr        bool
		checkError     func(t *testing.T, err error)
	}{
		{
			name: "successful organizations retrieval",
			mockOrgs: []*dotenv.Organization{
				newTestOrg(testOrgID, testOrgULID, testOrgName, testOrgSlug, testPlanPro),
				newTestOrg(testOtherOrgID, "01HQNWK1XQXQY1XQXQY1XQXQY2", "Another Organization", testOtherOrgSlug, "enterprise"),
			},
			mockStatusCode: http.StatusOK,
		},
		{
			name:           "empty organizations list",
			mockOrgs:       []*dotenv.Organization{},
			mockStatusCode: http.StatusOK,
		},
		{
			name:           testCaseUnauthorized,
			mockStatusCode: http.StatusUnauthorized,
			wantErr:        true,
			checkError: func(t *testing.T, err error) {
				assert.True(t, dotenv.IsUnauthorized(err))
			},
		},
		{
			name:           "forbidden - API key authentication",
			mockStatusCode: http.StatusForbidden,
			wantErr:        true,
			checkError: func(t *testing.T, err error) {
				assert.True(t, dotenv.IsForbidden(err))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var data interface{}
			if tt.mockOrgs != nil {
				resources := make([]dotenv.JSONAPIData, 0, len(tt.mockOrgs))
				for _, org := range tt.mockOrgs {
					resources = append(resources, orgResource(org))
				}
				data = resources
			}
			server := newOrgServer(t, http.MethodGet, testOrganizationsPath, tt.mockStatusCode, data, nil)
			defer server.Close()

			orgs, resp, err := newTestClient(server).Organizations.List(context.Background(), nil)
			defer closeBody(resp)

			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, orgs)
				if tt.checkError != nil {
					tt.checkError(t, err)
				}
				return
			}
			require.NoError(t, err)
			require.NotNil(t, orgs)
			require.NotNil(t, resp)

			assert.Equal(t, len(tt.mockOrgs), len(orgs))
			for i, org := range orgs {
				assert.Equal(t, tt.mockOrgs[i].ID, org.ID)
				assert.Equal(t, tt.mockOrgs[i].ULID, org.ULID)
				assert.Equal(t, tt.mockOrgs[i].Name, org.Name)
				assert.Equal(t, tt.mockOrgs[i].Slug, org.Slug)
				assert.Equal(t, tt.mockOrgs[i].Status, org.Status)
				assert.Equal(t, tt.mockOrgs[i].PlanName, org.PlanName)
			}
		})
	}
}

func TestOrganizationsService_Get(t *testing.T) {
	mockOrg := newTestOrg(testOrgID, testOrgULID, testOrgName, testOrgSlug, testPlanPro)

	tests := []struct {
		name           string
		slug           string
		mockOrg        *dotenv.Organization
		mockStatusCode int
		wantErr        bool
		checkError     func(t *testing.T, err error)
	}{
		{
			name:           "successful get",
			slug:           testOrgSlug,
			mockOrg:        mockOrg,
			mockStatusCode: http.StatusOK,
		},
		{
			name:           testCaseNotFound,
			slug:           testMissingSlug,
			mockStatusCode: http.StatusNotFound,
			wantErr:        true,
			checkError: func(t *testing.T, err error) {
				assert.True(t, dotenv.IsNotFound(err))
			},
		},
		{
			name:           testCaseUnauthorized,
			slug:           testOrgSlug,
			mockStatusCode: http.StatusUnauthorized,
			wantErr:        true,
			checkError: func(t *testing.T, err error) {
				assert.True(t, dotenv.IsUnauthorized(err))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var data interface{}
			if tt.mockOrg != nil {
				data = orgResource(tt.mockOrg)
			}
			server := newOrgServer(t, http.MethodGet, fmt.Sprintf(testOrgPathFormat, tt.slug), tt.mockStatusCode, data, nil)
			defer server.Close()

			org, resp, err := newTestClient(server).Organizations.Get(context.Background(), tt.slug)
			defer closeBody(resp)

			if tt.wantErr {
				assertOrgError(t, err, org, tt.checkError)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, org)
			require.NotNil(t, resp)

			assert.Equal(t, tt.mockOrg.ID, org.ID)
			assert.Equal(t, tt.mockOrg.Name, org.Name)
			assert.Equal(t, tt.mockOrg.Slug, org.Slug)
		})
	}
}

func TestOrganizationsService_Create(t *testing.T) {
	const newOrgName, newOrgSlug, autoSlugName = "New Organization", "new-org", "Auto Slug Organization"

	tests := []struct {
		name           string
		createReq      *dotenv.OrganizationCreateRequest
		mockOrg        *dotenv.Organization
		mockStatusCode int
		wantErr        bool
		checkError     func(t *testing.T, err error)
	}{
		{
			name:           "successful create",
			createReq:      &dotenv.OrganizationCreateRequest{Name: newOrgName, Slug: newOrgSlug},
			mockOrg:        newTestOrg("org-789", "01HQNWK1XQXQY1XQXQY1XQXQY3", newOrgName, newOrgSlug, testPlanFree),
			mockStatusCode: http.StatusCreated,
		},
		{
			name:           "create without slug",
			createReq:      &dotenv.OrganizationCreateRequest{Name: autoSlugName},
			mockOrg:        newTestOrg("org-890", "01HQNWK1XQXQY1XQXQY1XQXQY4", autoSlugName, "auto-slug-organization", testPlanFree),
			mockStatusCode: http.StatusCreated,
		},
		{
			name:           "conflict - duplicate slug",
			createReq:      &dotenv.OrganizationCreateRequest{Name: "Duplicate Org", Slug: "existing-org"},
			mockStatusCode: http.StatusConflict,
			wantErr:        true,
			checkError: func(t *testing.T, err error) {
				assert.True(t, dotenv.IsConflict(err))
			},
		},
		{
			name:           "unauthorized - no permission to create",
			createReq:      &dotenv.OrganizationCreateRequest{Name: "No Permission Org"},
			mockStatusCode: http.StatusUnauthorized,
			wantErr:        true,
			checkError: func(t *testing.T, err error) {
				assert.True(t, dotenv.IsUnauthorized(err))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var data interface{}
			if tt.mockOrg != nil {
				data = orgResource(tt.mockOrg)
			}
			checkRequest := func(r *http.Request) {
				var reqBody dotenv.OrganizationCreateRequest
				assert.NoError(t, json.NewDecoder(r.Body).Decode(&reqBody))
				assert.Equal(t, tt.createReq.Name, reqBody.Name)
				if tt.createReq.Slug != "" {
					assert.Equal(t, tt.createReq.Slug, reqBody.Slug)
				}
			}
			server := newOrgServer(t, http.MethodPost, testOrganizationsPath, tt.mockStatusCode, data, checkRequest)
			defer server.Close()

			org, resp, err := newTestClient(server).Organizations.Create(context.Background(), tt.createReq)
			defer closeBody(resp)

			if tt.wantErr {
				assertOrgError(t, err, org, tt.checkError)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, org)
			require.NotNil(t, resp)

			assert.Equal(t, tt.mockOrg.Name, org.Name)
			assert.Equal(t, tt.mockOrg.Slug, org.Slug)
			assert.Equal(t, tt.mockOrg.Status, org.Status)
		})
	}
}

func TestOrganizationsService_Update(t *testing.T) {
	newName := "Updated Organization"
	newSlug := "updated-org"

	renamed := newTestOrg(testOrgID, testOrgULID, newName, testOrgSlug, testPlanPro)
	reslugged := newTestOrg(testOrgID, testOrgULID, newName, newSlug, testPlanPro)

	tests := []struct {
		name           string
		orgID          string
		updateReq      *dotenv.OrganizationUpdateRequest
		mockOrg        *dotenv.Organization
		mockStatusCode int
		wantErr        bool
		checkError     func(t *testing.T, err error)
	}{
		{
			name:           "successful update - name only",
			orgID:          testOrgID,
			updateReq:      &dotenv.OrganizationUpdateRequest{Name: &newName},
			mockOrg:        renamed,
			mockStatusCode: http.StatusOK,
		},
		{
			name:           "successful update - both name and slug",
			orgID:          testOrgID,
			updateReq:      &dotenv.OrganizationUpdateRequest{Name: &newName, Slug: &newSlug},
			mockOrg:        reslugged,
			mockStatusCode: http.StatusOK,
		},
		{
			name:           testCaseNotFound,
			orgID:          testMissingSlug,
			updateReq:      &dotenv.OrganizationUpdateRequest{Name: &newName},
			mockStatusCode: http.StatusNotFound,
			wantErr:        true,
			checkError: func(t *testing.T, err error) {
				assert.True(t, dotenv.IsNotFound(err))
			},
		},
		{
			name:           testCaseForbiddenNoPermission,
			orgID:          testOtherOrgID,
			updateReq:      &dotenv.OrganizationUpdateRequest{Name: &newName},
			mockStatusCode: http.StatusForbidden,
			wantErr:        true,
			checkError: func(t *testing.T, err error) {
				assert.True(t, dotenv.IsForbidden(err))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var data interface{}
			if tt.mockOrg != nil {
				data = orgResource(tt.mockOrg)
			}
			checkRequest := func(r *http.Request) {
				var reqBody dotenv.OrganizationUpdateRequest
				assert.NoError(t, json.NewDecoder(r.Body).Decode(&reqBody))
				if tt.updateReq.Name != nil && assert.NotNil(t, reqBody.Name) {
					assert.Equal(t, *tt.updateReq.Name, *reqBody.Name)
				}
				if tt.updateReq.Slug != nil && assert.NotNil(t, reqBody.Slug) {
					assert.Equal(t, *tt.updateReq.Slug, *reqBody.Slug)
				}
			}
			path := fmt.Sprintf(testOrgPathFormat, tt.orgID)
			server := newOrgServer(t, http.MethodPatch, path, tt.mockStatusCode, data, checkRequest)
			defer server.Close()

			org, resp, err := newTestClient(server).Organizations.Update(context.Background(), tt.orgID, tt.updateReq)
			defer closeBody(resp)

			if tt.wantErr {
				assertOrgError(t, err, org, tt.checkError)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, org)
			require.NotNil(t, resp)

			assert.Equal(t, tt.mockOrg.ID, org.ID)
			assert.Equal(t, tt.mockOrg.Name, org.Name)
			assert.Equal(t, tt.mockOrg.Slug, org.Slug)
		})
	}
}

func TestOrganizationsService_Delete(t *testing.T) {
	tests := []struct {
		name           string
		orgID          string
		mockStatusCode int
		wantErr        bool
		checkError     func(t *testing.T, err error)
	}{
		{
			name:           "successful delete",
			orgID:          testOrgID,
			mockStatusCode: http.StatusNoContent,
		},
		{
			name:           testCaseNotFound,
			orgID:          testMissingSlug,
			mockStatusCode: http.StatusNotFound,
			wantErr:        true,
			checkError: func(t *testing.T, err error) {
				assert.True(t, dotenv.IsNotFound(err))
			},
		},
		{
			name:           testCaseForbiddenNoPermission,
			orgID:          testOtherOrgID,
			mockStatusCode: http.StatusForbidden,
			wantErr:        true,
			checkError: func(t *testing.T, err error) {
				assert.True(t, dotenv.IsForbidden(err))
			},
		},
		{
			name:           testCaseUnauthorized,
			orgID:          "org-789",
			mockStatusCode: http.StatusUnauthorized,
			wantErr:        true,
			checkError: func(t *testing.T, err error) {
				assert.True(t, dotenv.IsUnauthorized(err))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := fmt.Sprintf(testOrgPathFormat, tt.orgID)
			server := newOrgServer(t, http.MethodDelete, path, tt.mockStatusCode, nil, nil)
			defer server.Close()

			resp, err := newTestClient(server).Organizations.Delete(context.Background(), tt.orgID)
			defer closeBody(resp)

			if tt.wantErr {
				assert.Error(t, err)
				if tt.checkError != nil {
					tt.checkError(t, err)
				}
				return
			}
			require.NoError(t, err)
			require.NotNil(t, resp)
			assert.Equal(t, http.StatusNoContent, resp.StatusCode)
		})
	}
}

func TestOrganizationsService_ContextCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()

	client := newTestClient(server)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	orgs, resp, err := client.Organizations.List(ctx, nil)
	closeBody(resp)
	assert.Error(t, err)
	assert.Nil(t, orgs)
	assert.Contains(t, err.Error(), "context canceled")

	org, resp, err := client.Organizations.Get(ctx, testOrgSlug)
	closeBody(resp)
	assert.Error(t, err)
	assert.Nil(t, org)

	createReq := &dotenv.OrganizationCreateRequest{Name: "Test"}
	org, resp, err = client.Organizations.Create(ctx, createReq)
	closeBody(resp)
	assert.Error(t, err)
	assert.Nil(t, org)

	updateReq := &dotenv.OrganizationUpdateRequest{Name: &createReq.Name}
	org, resp, err = client.Organizations.Update(ctx, testOrgID, updateReq)
	closeBody(resp)
	assert.Error(t, err)
	assert.Nil(t, org)

	resp, err = client.Organizations.Delete(ctx, testOrgID)
	closeBody(resp)
	assert.Error(t, err)
}
