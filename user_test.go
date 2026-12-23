package dotenv_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	dotenv "github.com/dotenvcloud/sdk-go"
)

type testResourceID struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type testRelationship struct {
	Data []testResourceID `json:"data"`
}

type testUserOrgAttributes struct {
	ULID string `json:"ulid"`
	Name string `json:"name"`
	Slug string `json:"slug"`
	Role string `json:"role"`
}

type testUserAttributes struct {
	Name       string    `json:"name"`
	Email      string    `json:"email"`
	IsVerified bool      `json:"is_verified"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func userResponse(user *dotenv.User, orgs []dotenv.UserOrganization) dotenv.JSONAPIResponse {
	included := make([]interface{}, 0, len(orgs))
	relationships := make([]testResourceID, 0, len(orgs))
	for _, org := range orgs {
		included = append(included, dotenv.JSONAPIData{
			Type:       testTypeOrganizations,
			ID:         org.ID,
			Attributes: testUserOrgAttributes{ULID: org.ULID, Name: org.Name, Slug: org.Slug, Role: org.Role},
		})
		relationships = append(relationships, testResourceID{Type: testTypeOrganizations, ID: org.ID})
	}

	return dotenv.JSONAPIResponse{
		Data: dotenv.JSONAPIData{
			Type: "users",
			ID:   user.ID,
			Attributes: testUserAttributes{
				Name:       user.Name,
				Email:      user.Email,
				IsVerified: user.IsVerified,
				CreatedAt:  user.CreatedAt,
				UpdatedAt:  user.UpdatedAt,
			},
			Relationships: map[string]interface{}{
				testTypeOrganizations: testRelationship{Data: relationships},
			},
		},
		Included: included,
	}
}

func newTestUser(id, email, name string, verified bool) *dotenv.User {
	now := time.Now().UTC().Round(time.Second)
	return &dotenv.User{ID: id, Email: email, Name: name, IsVerified: verified, CreatedAt: now, UpdatedAt: now}
}

func newTestUserOrg(id, ulid, name, slug, role string, joinedAgo time.Duration) dotenv.UserOrganization {
	return dotenv.UserOrganization{
		ID:       id,
		ULID:     ulid,
		Name:     name,
		Slug:     slug,
		Role:     role,
		JoinedAt: time.Now().Add(-joinedAgo).UTC().Round(time.Second),
	}
}

func newUserServer(t *testing.T, status int, user *dotenv.User, orgs []dotenv.UserOrganization) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v1/user", r.URL.Path)
		assert.Equal(t, http.MethodGet, r.Method)
		assert.NotEmpty(t, r.Header.Get("Authorization"))

		w.Header().Set("Content-Type", testContentType)
		w.WriteHeader(status)

		switch {
		case user != nil:
			writeJSON(t, w, userResponse(user, orgs))
		case status >= http.StatusBadRequest:
			writeAPIError(t, w, status)
		}
	}))
}

func TestUserService_GetAuthenticatedUser(t *testing.T) {
	tests := []struct {
		name              string
		mockUser          *dotenv.User
		mockOrganizations []dotenv.UserOrganization
		mockStatusCode    int
		wantErr           bool
		checkError        func(t *testing.T, err error)
	}{
		{
			name:     "successful user retrieval",
			mockUser: newTestUser("user-123", "test@example.com", "Test User", true),
			mockOrganizations: []dotenv.UserOrganization{
				newTestUserOrg(testOrgID, "", testOrgName, testOrgSlug, testRoleOwner, 0),
				newTestUserOrg(testOtherOrgID, "", "Another Org", testOtherOrgSlug, testRoleMember, 0),
			},
			mockStatusCode: http.StatusOK,
		},
		{
			name:           "unauthorized user",
			mockStatusCode: http.StatusUnauthorized,
			wantErr:        true,
			checkError: func(t *testing.T, err error) {
				assert.True(t, dotenv.IsUnauthorized(err))
			},
		},
		{
			name:              "user without organizations",
			mockUser:          newTestUser("user-456", "noorg@example.com", "No Org User", false),
			mockOrganizations: []dotenv.UserOrganization{},
			mockStatusCode:    http.StatusOK,
		},
		{
			name:           "forbidden access",
			mockStatusCode: http.StatusForbidden,
			wantErr:        true,
			checkError: func(t *testing.T, err error) {
				assert.True(t, dotenv.IsForbidden(err))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newUserServer(t, tt.mockStatusCode, tt.mockUser, tt.mockOrganizations)
			defer server.Close()

			user, orgs, resp, err := newTestClient(server).User.GetAuthenticatedUser(context.Background())
			defer closeBody(resp)

			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, user)
				assert.Nil(t, orgs)
				if tt.checkError != nil {
					tt.checkError(t, err)
				}
				return
			}
			require.NoError(t, err)
			require.NotNil(t, user)
			require.NotNil(t, orgs)
			require.NotNil(t, resp)

			assert.Equal(t, tt.mockUser.ID, user.ID)
			assert.Equal(t, tt.mockUser.Email, user.Email)
			assert.Equal(t, tt.mockUser.Name, user.Name)
			assert.Equal(t, tt.mockUser.IsVerified, user.IsVerified)
			assert.WithinDuration(t, tt.mockUser.CreatedAt, user.CreatedAt, time.Second)
			assert.WithinDuration(t, tt.mockUser.UpdatedAt, user.UpdatedAt, time.Second)

			assert.Equal(t, len(tt.mockOrganizations), len(orgs))
			for i, org := range orgs {
				assert.Equal(t, tt.mockOrganizations[i].ID, org.ID)
				assert.Equal(t, tt.mockOrganizations[i].Name, org.Name)
				assert.Equal(t, tt.mockOrganizations[i].Slug, org.Slug)
				assert.Equal(t, tt.mockOrganizations[i].Role, org.Role)
			}
		})
	}
}

func TestUserService_ContextCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	user, orgs, resp, err := newTestClient(server).User.GetAuthenticatedUser(ctx)
	defer closeBody(resp)
	assert.Error(t, err)
	assert.Nil(t, user)
	assert.Nil(t, orgs)
	assert.Contains(t, err.Error(), "context canceled")
}

func TestUserService_WithMultipleOrganizationRoles(t *testing.T) {
	const day = 24 * time.Hour
	mockUser := newTestUser("user-789", "multi@example.com", "Multi Org User", true)
	mockOrganizations := []dotenv.UserOrganization{
		newTestUserOrg("org-001", testOrgULID, "Owner Organization", "owner-org", testRoleOwner, 365*day),
		newTestUserOrg("org-002", "01HQNWK1XQXQY1XQXQY1XQXQY2", "Admin Organization", "admin-org", "admin", 180*day),
		newTestUserOrg("org-003", "01HQNWK1XQXQY1XQXQY1XQXQY3", "Member Organization", "member-org", testRoleMember, 30*day),
		newTestUserOrg("org-004", "01HQNWK1XQXQY1XQXQY1XQXQY4", "Viewer Organization", "viewer-org", "viewer", 7*day),
	}

	server := newUserServer(t, http.StatusOK, mockUser, mockOrganizations)
	defer server.Close()

	user, orgs, resp, err := newTestClient(server).User.GetAuthenticatedUser(context.Background())
	defer closeBody(resp)
	require.NoError(t, err)
	require.NotNil(t, user)
	require.NotNil(t, orgs)
	require.NotNil(t, resp)

	assert.Equal(t, 4, len(orgs))

	roles := make(map[string]string)
	for _, org := range orgs {
		roles[org.Slug] = org.Role
	}

	assert.Equal(t, testRoleOwner, roles["owner-org"])
	assert.Equal(t, "admin", roles["admin-org"])
	assert.Equal(t, testRoleMember, roles["member-org"])
	assert.Equal(t, "viewer", roles["viewer-org"])
}
