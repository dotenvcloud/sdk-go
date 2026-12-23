package dotenv_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	dotenv "github.com/dotenvcloud/sdk-go"
)

const (
	testOAuthClientID     = "test-client"
	testOAuthCode         = "test-code"
	testOAuthVerifier     = "test-verifier"
	testOAuthRefreshToken = "test-refresh-token"
	testTokenTypeBearer   = "Bearer"
	testCancelClientID    = "client"
)

func newOAuthServer(t *testing.T, path string, status int, response interface{}, checkBody func(r *http.Request)) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, path, r.URL.Path)
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, testContentType, r.Header.Get("Content-Type"))
		checkBody(r)

		w.Header().Set("Content-Type", testContentType)
		w.WriteHeader(status)
		if response != nil {
			writeJSON(t, w, response)
		}
	}))
}

func decodeOAuthBody(t *testing.T, r *http.Request, v interface{}) {
	t.Helper()
	assert.NoError(t, json.NewDecoder(r.Body).Decode(v))
}

func assertTokenResult(
	t *testing.T, want *dotenv.OAuthTokenResponse, wantErr bool, checkError func(t *testing.T, err error),
	token *dotenv.OAuthTokenResponse, resp *http.Response, err error,
) {
	t.Helper()
	if wantErr {
		assert.Error(t, err)
		assert.Nil(t, token)
		if checkError != nil {
			checkError(t, err)
		}
		return
	}
	require.NoError(t, err)
	require.NotNil(t, token)
	require.NotNil(t, resp)
	assert.Equal(t, want.AccessToken, token.AccessToken)
	assert.Equal(t, want.RefreshToken, token.RefreshToken)
	assert.Equal(t, want.TokenType, token.TokenType)
	assert.Equal(t, want.ExpiresIn, token.ExpiresIn)
}

func TestOAuthService_ExchangeToken(t *testing.T) {
	tests := []struct {
		name           string
		request        dotenv.OAuthTokenAuthCodeRequest
		mockResponse   *dotenv.OAuthTokenResponse
		mockStatusCode int
		wantErr        bool
		checkError     func(t *testing.T, err error)
	}{
		{
			name: "successful code exchange",
			request: dotenv.OAuthTokenAuthCodeRequest{
				Code:         testOAuthCode,
				RedirectURI:  "http://localhost:43893/callback",
				CodeVerifier: testOAuthVerifier,
				ClientID:     testOAuthClientID,
			},
			mockResponse: &dotenv.OAuthTokenResponse{
				AccessToken:  "test-access-token",
				TokenType:    testTokenTypeBearer,
				ExpiresIn:    3600,
				RefreshToken: testOAuthRefreshToken,
			},
			mockStatusCode: http.StatusOK,
			wantErr:        false,
		},
		{
			name: "invalid code",
			request: dotenv.OAuthTokenAuthCodeRequest{
				Code:         "invalid-code",
				CodeVerifier: testOAuthVerifier,
				ClientID:     testOAuthClientID,
			},
			mockResponse:   nil,
			mockStatusCode: http.StatusBadRequest,
			wantErr:        true,
			checkError: func(t *testing.T, err error) {
				assert.Contains(t, err.Error(), "400")
			},
		},
		{
			name: testServerError,
			request: dotenv.OAuthTokenAuthCodeRequest{
				Code:         testOAuthCode,
				CodeVerifier: testOAuthVerifier,
				ClientID:     testOAuthClientID,
			},
			mockResponse:   nil,
			mockStatusCode: http.StatusInternalServerError,
			wantErr:        true,
			checkError: func(t *testing.T, err error) {
				assert.Contains(t, err.Error(), "500")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var response interface{}
			if tt.mockResponse != nil {
				response = tt.mockResponse
			}
			server := newOAuthServer(t, "/api/oauth/token", tt.mockStatusCode, response, func(r *http.Request) {
				var reqBody dotenv.OAuthTokenAuthCodeRequest
				decodeOAuthBody(t, r, &reqBody)
				assert.Equal(t, "authorization_code", reqBody.GrantType)
				assert.Equal(t, tt.request.Code, reqBody.Code)
				assert.Equal(t, tt.request.ClientID, reqBody.ClientID)
				assert.Equal(t, tt.request.CodeVerifier, reqBody.CodeVerifier)
				// redirect_uri must be forwarded (required by the token endpoint
				// and must match the value used at /oauth/authorize).
				assert.Equal(t, tt.request.RedirectURI, reqBody.RedirectURI)
			})
			defer server.Close()

			client := dotenv.NewClient(
				dotenv.WithBaseURL(server.URL),
			)

			token, resp, err := client.OAuth.ExchangeToken(context.Background(), tt.request)
			defer closeBody(resp)
			assertTokenResult(t, tt.mockResponse, tt.wantErr, tt.checkError, token, resp, err)
		})
	}
}

func TestOAuthService_RefreshToken(t *testing.T) {
	tests := []struct {
		name           string
		refreshToken   string
		clientID       string
		mockResponse   *dotenv.OAuthTokenResponse
		mockStatusCode int
		wantErr        bool
		checkError     func(t *testing.T, err error)
	}{
		{
			name:         "successful token refresh",
			refreshToken: testOAuthRefreshToken,
			clientID:     testOAuthClientID,
			mockResponse: &dotenv.OAuthTokenResponse{
				AccessToken:  "new-access-token",
				TokenType:    testTokenTypeBearer,
				ExpiresIn:    3600,
				RefreshToken: "new-refresh-token",
			},
			mockStatusCode: http.StatusOK,
			wantErr:        false,
		},
		{
			name:           "invalid refresh token",
			refreshToken:   "invalid-refresh-token",
			clientID:       testOAuthClientID,
			mockResponse:   nil,
			mockStatusCode: http.StatusUnauthorized,
			wantErr:        true,
			checkError: func(t *testing.T, err error) {
				assert.True(t, dotenv.IsUnauthorized(err))
			},
		},
		{
			name:           "expired refresh token",
			refreshToken:   "expired-refresh-token",
			clientID:       testOAuthClientID,
			mockResponse:   nil,
			mockStatusCode: http.StatusBadRequest,
			wantErr:        true,
			checkError: func(t *testing.T, err error) {
				assert.Contains(t, err.Error(), "400")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var response interface{}
			if tt.mockResponse != nil {
				response = tt.mockResponse
			}
			server := newOAuthServer(t, "/api/oauth/token", tt.mockStatusCode, response, func(r *http.Request) {
				var reqBody dotenv.OAuthTokenRefreshRequest
				decodeOAuthBody(t, r, &reqBody)
				assert.Equal(t, "refresh_token", reqBody.GrantType)
				assert.Equal(t, tt.refreshToken, reqBody.RefreshToken)
				assert.Equal(t, tt.clientID, reqBody.ClientID)
			})
			defer server.Close()

			client := dotenv.NewClient(
				dotenv.WithBaseURL(server.URL),
			)

			token, resp, err := client.OAuth.RefreshToken(context.Background(), tt.refreshToken, tt.clientID)
			defer closeBody(resp)
			assertTokenResult(t, tt.mockResponse, tt.wantErr, tt.checkError, token, resp, err)
		})
	}
}

func TestOAuthService_RevokeToken(t *testing.T) {
	tests := []struct {
		name           string
		refreshToken   string
		clientID       string
		mockStatusCode int
		wantErr        bool
		checkError     func(t *testing.T, err error)
	}{
		{
			name:           "successful revoke",
			refreshToken:   testOAuthRefreshToken,
			clientID:       testOAuthClientID,
			mockStatusCode: http.StatusOK,
			wantErr:        false,
		},
		{
			name:           "unknown token still 200",
			refreshToken:   "unknown-refresh-token",
			clientID:       testOAuthClientID,
			mockStatusCode: http.StatusOK,
			wantErr:        false,
		},
		{
			name:           "invalid request returns error",
			refreshToken:   testOAuthRefreshToken,
			clientID:       "bad-client",
			mockStatusCode: http.StatusBadRequest,
			wantErr:        true,
			checkError: func(t *testing.T, err error) {
				assert.Contains(t, err.Error(), "400")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newOAuthServer(t, "/api/oauth/revoke", tt.mockStatusCode, nil, func(r *http.Request) {
				var reqBody dotenv.OAuthTokenRevokeRequest
				decodeOAuthBody(t, r, &reqBody)
				assert.Equal(t, tt.refreshToken, reqBody.Token)
				assert.Equal(t, tt.clientID, reqBody.ClientID)
			})
			defer server.Close()

			client := dotenv.NewClient(
				dotenv.WithBaseURL(server.URL),
			)

			resp, err := client.OAuth.RevokeToken(context.Background(), tt.refreshToken, tt.clientID)
			defer closeBody(resp)

			if tt.wantErr {
				assert.Error(t, err)
				if tt.checkError != nil {
					tt.checkError(t, err)
				}
			} else {
				require.NoError(t, err)
				require.NotNil(t, resp)
				assert.Equal(t, http.StatusOK, resp.StatusCode)
			}
		})
	}
}

func TestOAuthService_ContextCancellation(t *testing.T) {
	// Test context cancellation for ExchangeToken
	t.Run("ExchangeToken context cancellation", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			// Simulate slow response
			<-r.Context().Done()
		}))
		defer server.Close()

		client := dotenv.NewClient(
			dotenv.WithBaseURL(server.URL),
		)

		ctx, cancel := context.WithCancel(context.Background())
		cancel() // Cancel immediately

		req := dotenv.OAuthTokenAuthCodeRequest{
			Code:         "code",
			CodeVerifier: "verifier",
			ClientID:     testCancelClientID,
		}
		token, resp, err := client.OAuth.ExchangeToken(ctx, req)
		defer closeBody(resp)
		assert.Error(t, err)
		assert.Nil(t, token)
		assert.Contains(t, err.Error(), "context canceled")
	})

	// Test context cancellation for RefreshToken
	t.Run("RefreshToken context cancellation", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			// Simulate slow response
			<-r.Context().Done()
		}))
		defer server.Close()

		client := dotenv.NewClient(
			dotenv.WithBaseURL(server.URL),
		)

		ctx, cancel := context.WithCancel(context.Background())
		cancel() // Cancel immediately

		token, resp, err := client.OAuth.RefreshToken(ctx, "refresh-token", testCancelClientID)
		defer closeBody(resp)
		assert.Error(t, err)
		assert.Nil(t, token)
		assert.Contains(t, err.Error(), "context canceled")
	})
}
