package dotenv

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

const (
	defaultBaseURL = "https://api.dotenv.cloud"
	defaultTimeout = 30 * time.Second
	maxRedirects   = 10

	maxErrorBodyBytes = 1 << 20

	// APIVersion is the contract version the SDK speaks. Sent on every
	// outbound request as `X-API-Version` and echoed back by the server.
	APIVersion = "1"

	modulePath = "github.com/dotenvcloud/sdk-go"
)

var defaultUserAgent = userAgentFor(readBuildInfo())

func readBuildInfo() *debug.BuildInfo {
	info, _ := debug.ReadBuildInfo()
	return info
}

// userAgentFor names the SDK and the version of this module in the build.
func userAgentFor(info *debug.BuildInfo) string {
	version := ""
	if info != nil {
		if info.Main.Path == modulePath {
			version = info.Main.Version
		}
		for _, dep := range info.Deps {
			if dep.Path == modulePath {
				version = dep.Version
			}
		}
	}
	if version == "" || version == "(devel)" {
		return "dotenv-go-sdk/dev"
	}
	return "dotenv-go-sdk/" + strings.TrimPrefix(version, "v")
}

const (
	resourceOrganization = "organization"
	resourceProject      = "project"
	resourceTarget       = "target"
	resourceEnvironment  = "environment"
	resourceSecret       = "secret"
	resourceGeneric      = "resource"

	collectionOrganizations = "organizations"
	collectionProjects      = "projects"
	collectionSecrets       = "secrets"

	fieldName = "name"
)

// resourceCtxKey is the unexported context key carrying the resource type +
// ID a service is acting on. checkResponse reads it back from the request
// context to populate ErrNotFound / ErrForbidden without parsing the URL.
type resourceCtxKey struct{}

type requestedResource struct {
	Resource string
	ID       string
}

// WithRequestResource attaches a resource type + ID to ctx so error mapping
// in checkResponse can report the precise resource. Services call this before
// NewRequest; callers normally don't need to.
func WithRequestResource(ctx context.Context, resource, id string) context.Context {
	return context.WithValue(ctx, resourceCtxKey{}, requestedResource{Resource: resource, ID: id})
}

func resourceFromContext(ctx context.Context) (resource, id string, ok bool) {
	r, ok := ctx.Value(resourceCtxKey{}).(requestedResource)
	return r.Resource, r.ID, ok
}

// AuthType represents the authentication method
type AuthType int

const (
	// AuthTypeAPIKey uses organization API key authentication
	AuthTypeAPIKey AuthType = iota
	// AuthTypeBearer uses OAuth2 bearer token authentication
	AuthTypeBearer
)

// Client manages communication with the DotEnv API
type Client struct {
	baseURL      *url.URL
	baseURLErr   error
	apiKey       string   // Organization API key
	bearerToken  string   // OAuth2 access token
	authType     AuthType // Authentication method
	organization string   // Organization context (ULID)
	httpClient   *http.Client
	userAgent    string

	insecureSkipVerify bool
	tlsSkipActive      bool
	redirectGuarded    bool

	// telemetrySecret HMAC-signs CLI telemetry requests (X-Telemetry-Signature).
	// Embedded in the CLI at build time; empty in normal SDK use, in which case
	// telemetry is sent unsigned.
	telemetrySecret string

	// Service endpoints
	Organizations  *OrganizationsService
	Projects       *ProjectsService
	Targets        *TargetsService
	Environments   *EnvironmentsService
	Secrets        *SecretsService
	SecretVersions *SecretVersionsService
	Encryption     *EncryptionService
	OAuth          *OAuthService
	User           *UserService
	APIKeys        *APIKeysService
	Telemetry      *TelemetryService
}

// ClientOption allows customization of the client
type ClientOption func(*Client)

// WithBaseURL sets a custom base URL
func WithBaseURL(baseURL string) ClientOption {
	return func(c *Client) {
		u, err := url.Parse(baseURL)
		if err == nil && (u.Scheme != "http" && u.Scheme != "https" || u.Host == "") {
			err = errors.New("must be an http or https URL with a host")
		}
		if err != nil {
			c.baseURLErr = fmt.Errorf("invalid base URL %q: %w", baseURL, err)
			return
		}
		c.baseURL = u
	}
}

// WithHTTPClient sets a custom HTTP client
func WithHTTPClient(httpClient *http.Client) ClientOption {
	return func(c *Client) {
		c.httpClient = httpClient
	}
}

// WithUserAgent sets a custom user agent
func WithUserAgent(userAgent string) ClientOption {
	return func(c *Client) {
		c.userAgent = userAgent
	}
}

// WithInsecureSkipVerify disables TLS certificate verification when the base
// URL is a local host (localhost, loopback, .test, .localhost); it is ignored
// for any other host. While skipping, redirects to other hosts are refused. Mutates the existing httpClient.Transport so
// user-set timeouts and wrapping round-trippers are preserved.
func WithInsecureSkipVerify() ClientOption {
	return func(c *Client) {
		c.insecureSkipVerify = true
	}
}

// WithAPIKey sets the organization API key for authentication
func WithAPIKey(apiKey string) ClientOption {
	return func(c *Client) {
		c.apiKey = apiKey
		c.authType = AuthTypeAPIKey
	}
}

// WithBearerToken sets the OAuth2 bearer token for authentication
func WithBearerToken(token string) ClientOption {
	return func(c *Client) {
		c.bearerToken = token
		c.authType = AuthTypeBearer
	}
}

// WithOrganization sets the organization context for API requests
func WithOrganization(organization string) ClientOption {
	return func(c *Client) {
		c.organization = organization
	}
}

// WithTelemetrySecret sets the shared secret used to HMAC-sign CLI telemetry
// requests. The CLI embeds it at build time (ldflags). NOTE: this is anti-abuse
// hardening, not authentication — a publicly distributed binary's embedded
// secret is extractable, so it only raises the cost of casual forgery. Empty
// secret ⇒ telemetry is sent unsigned.
func WithTelemetrySecret(secret string) ClientOption {
	return func(c *Client) {
		c.telemetrySecret = secret
	}
}

// NewClient creates a new DotEnv API client with options
func NewClient(opts ...ClientOption) *Client {
	baseURL, _ := url.Parse(defaultBaseURL)

	// Create HTTP client with proper defaults
	httpClient := &http.Client{
		Timeout: defaultTimeout,
	}

	c := &Client{
		baseURL:    baseURL,
		httpClient: httpClient,
		userAgent:  defaultUserAgent,
		authType:   AuthTypeAPIKey, // Default to API key auth
	}

	// Apply options
	for _, opt := range opts {
		opt(c)
	}

	if (c.insecureSkipVerify || os.Getenv("DOTENV_TLS_SKIP_VERIFY") == "true") && isLocalHost(c.baseURL) {
		c.setTLSSkip(true)
	}

	// Initialize services
	c.Organizations = &OrganizationsService{client: c}
	c.Projects = &ProjectsService{client: c}
	c.Targets = &TargetsService{client: c}
	c.Environments = &EnvironmentsService{client: c}
	c.Secrets = &SecretsService{client: c}
	c.SecretVersions = &SecretVersionsService{client: c}
	c.Encryption = &EncryptionService{client: c}
	c.OAuth = &OAuthService{client: c}
	c.User = &UserService{client: c}
	c.APIKeys = &APIKeysService{client: c}
	c.Telemetry = &TelemetryService{client: c}

	return c
}

// NewClientWithAPIKey creates a new client with API key authentication (backward compatibility)
func NewClientWithAPIKey(apiKey string, opts ...ClientOption) *Client {
	allOpts := append([]ClientOption{WithAPIKey(apiKey)}, opts...)
	return NewClient(allOpts...)
}

// NewRequest creates an API request
func (c *Client) NewRequest(ctx context.Context, method, urlStr string, body any) (*http.Request, error) {
	if c.baseURLErr != nil {
		return nil, c.baseURLErr
	}
	u, err := c.baseURL.Parse(urlStr)
	if err != nil {
		return nil, err
	}

	var buf io.ReadWriter
	if body != nil {
		buf = new(bytes.Buffer)
		if encErr := json.NewEncoder(buf).Encode(body); encErr != nil {
			return nil, encErr
		}
	}

	req, err := http.NewRequestWithContext(ctx, method, u.String(), buf)
	if err != nil {
		return nil, err
	}

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("X-API-Version", APIVersion)

	// Set authentication header based on auth type
	switch c.authType {
	case AuthTypeBearer:
		if c.bearerToken != "" {
			req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.bearerToken))
		}
	case AuthTypeAPIKey:
		if c.apiKey != "" {
			req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.apiKey))
		}
	}

	return req, nil
}

// signTelemetry attaches X-Telemetry-Timestamp + X-Telemetry-Signature so the
// server can verify the request came from a build carrying the shared secret.
// It signs "{timestamp}.{body}" with HMAC-SHA256 over the exact bytes that go
// on the wire. No-op when no secret is configured. The server's matching check
// lives in the VerifyTelemetrySignature middleware.
func (c *Client) signTelemetry(req *http.Request, body []byte) {
	if c.telemetrySecret == "" {
		return
	}

	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(c.telemetrySecret))
	mac.Write([]byte(ts + "." + string(body)))

	req.Header.Set("X-Telemetry-Timestamp", ts)
	req.Header.Set("X-Telemetry-Signature", hex.EncodeToString(mac.Sum(nil)))
}

// Do executes an API request
func (c *Client) Do(ctx context.Context, req *http.Request, v any) (*http.Response, error) {
	// Apply retry logic
	resp, err := c.doWithRetry(ctx, req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	// Check for API errors
	if apiErr := checkResponse(resp); apiErr != nil {
		return resp, apiErr
	}

	if v != nil && resp.StatusCode != http.StatusNoContent {
		if w, ok := v.(io.Writer); ok {
			_, err = io.Copy(w, resp.Body)
		} else {
			err = json.NewDecoder(resp.Body).Decode(v)
		}
	}

	return resp, err
}

// decodeFieldErrors reads the "errors" object of an error body, where each
// field maps to one message or, as Laravel sends them, a list of messages.
func decodeFieldErrors(data []byte) map[string]string {
	var body struct {
		Errors map[string]json.RawMessage `json:"errors"`
	}
	if json.Unmarshal(data, &body) != nil || len(body.Errors) == 0 {
		return nil
	}

	fields := make(map[string]string, len(body.Errors))
	for field, raw := range body.Errors {
		var message string
		if json.Unmarshal(raw, &message) == nil {
			fields[field] = message
			continue
		}
		var messages []string
		if json.Unmarshal(raw, &messages) == nil {
			fields[field] = strings.Join(messages, "; ")
		}
	}
	return fields
}

// checkResponse checks for API errors
func checkResponse(r *http.Response) error {
	if c := r.StatusCode; 200 <= c && c <= 299 {
		return nil
	}

	errorResponse, extra := decodeErrorBody(r)

	// F-19: if server returned a machine code in the envelope and we know it,
	// wrap with the matching sentinel so callers can use errors.Is.
	if errorResponse.ErrorCode != "" {
		if sentinel, ok := errCodeMap[errorResponse.ErrorCode]; ok {
			return &ErrAPI{Sentinel: sentinel, ErrorResponse: errorResponse}
		}
	}

	// Handle specific error types
	switch r.StatusCode {
	case http.StatusUnauthorized:
		return &ErrUnauthorized{Message: errorResponse.Message, apiResponse: apiResponse{errorResponse}}
	case http.StatusForbidden:
		resource, id := resolveResource(r)
		return &ErrForbidden{
			Resource:           resource,
			ID:                 id,
			Action:             "access",
			RequiredPermission: extra.RequiredPermission,
			apiResponse:        apiResponse{errorResponse},
		}
	case http.StatusPaymentRequired:
		return paymentRequiredError(errorResponse, extra)
	case http.StatusNotFound:
		resource, id := resolveResource(r)
		return &ErrNotFound{Resource: resource, ID: id, apiResponse: apiResponse{errorResponse}}
	case http.StatusTooManyRequests:
		retryAfter := 60 // default to 60 seconds
		if ra, err := strconv.Atoi(strings.TrimSpace(r.Header.Get("Retry-After"))); err == nil {
			retryAfter = ra
		}
		return &ErrRateLimited{RetryAfter: retryAfter, apiResponse: apiResponse{errorResponse}}
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		if errorResponse.Errors != nil {
			return &ErrValidation{Errors: errorResponse.Errors, apiResponse: apiResponse{errorResponse}}
		}
	case http.StatusConflict:
		resource, _ := resolveResource(r)
		return &ErrConflict{Resource: resource, apiResponse: apiResponse{errorResponse}}
	}

	return errorResponse
}

type errorBodyExtras struct {
	Resource           string `json:"resource"`
	UpgradeURL         string `json:"upgrade_url"`
	PayURL             string `json:"pay_url"`
	RequiredPermission string `json:"required_permission"`
}

func decodeErrorBody(r *http.Response) (*ErrorResponse, errorBodyExtras) {
	errorResponse := &ErrorResponse{Response: r}
	var extra errorBodyExtras
	data, err := io.ReadAll(io.LimitReader(r.Body, maxErrorBodyBytes))
	if err == nil && len(data) > 0 {
		_ = json.Unmarshal(data, errorResponse) // a non-JSON body still yields a status-based error
		_ = json.Unmarshal(data, &extra)
		errorResponse.Errors = decodeFieldErrors(data)
	}
	return errorResponse, extra
}

func paymentRequiredError(errorResponse *ErrorResponse, extra errorBodyExtras) error {
	switch errorResponse.ErrorCode {
	case CodePlanLimitExceeded:
		return &ErrPlanLimitExceeded{
			Message: errorResponse.Message, Resource: extra.Resource, UpgradeURL: extra.UpgradeURL, apiResponse: apiResponse{errorResponse},
		}
	case CodePaymentOverdue:
		return &ErrPaymentOverdue{Message: errorResponse.Message, PayURL: extra.PayURL, apiResponse: apiResponse{errorResponse}}
	}
	return errorResponse
}

// resolveResource pulls the resource type/ID first from the request context
// (set explicitly by services — F-18) and falls back to URL parsing for
// callers that haven't migrated yet.
func resolveResource(r *http.Response) (resource, id string) {
	if r != nil && r.Request != nil {
		if res, resID, ok := resourceFromContext(r.Request.Context()); ok {
			return res, resID
		}
		if r.Request.URL != nil {
			return extractResourceFromURL(r.Request.URL)
		}
	}
	return resourceGeneric, ""
}

// APIKey returns the client's API key
func (c *Client) APIKey() string {
	return c.apiKey
}

// BearerToken returns the client's bearer token
func (c *Client) BearerToken() string {
	return c.bearerToken
}

// AuthType returns the client's authentication type
func (c *Client) AuthType() AuthType {
	return c.authType
}

// IsUsingAPIKey returns true if the client is using API key authentication
func (c *Client) IsUsingAPIKey() bool {
	return c.authType == AuthTypeAPIKey
}

// IsUsingBearer returns true if the client is using bearer token authentication
func (c *Client) IsUsingBearer() bool {
	return c.authType == AuthTypeBearer
}

// SetTLSSkipVerify enables or disables TLS certificate verification. Skipping
// is only honored for a local base URL (see WithInsecureSkipVerify). Mutates
// the existing transport so user-set timeouts and wrapping round-trippers
// (e.g. retry decorators) are preserved.
func (c *Client) SetTLSSkipVerify(skip bool) {
	if skip && !isLocalHost(c.baseURL) {
		return
	}
	c.setTLSSkip(skip)
}

func (c *Client) setTLSSkip(skip bool) {
	applyTLSSkipVerify(c.httpClient, skip)
	c.tlsSkipActive = skip
	if skip {
		c.guardRedirects()
	}
}

// guardRedirects refuses redirects to non-local hosts while TLS verification
// is skipped, then defers to the client's own redirect policy.
func (c *Client) guardRedirects() {
	if c.redirectGuarded || c.httpClient == nil {
		return
	}
	c.redirectGuarded = true
	next := c.httpClient.CheckRedirect
	c.httpClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if c.tlsSkipActive && !isLocalHost(req.URL) {
			return fmt.Errorf("refusing redirect to %s: TLS verification is skipped", req.URL.Host)
		}
		if next != nil {
			return next(req, via)
		}
		if len(via) >= maxRedirects {
			return fmt.Errorf("stopped after %d redirects", maxRedirects)
		}
		return nil
	}
}

// applyTLSSkipVerify drills into hc.Transport, walks any wrapping
// http.RoundTripper that exposes `Unwrap() http.RoundTripper` (Go 1.20+
// convention), and toggles InsecureSkipVerify without replacing the client.
//
// Wrappers that do NOT implement Unwrap cannot be drilled into: in that
// case the entire wrapper chain is replaced with a fresh *http.Transport.
// Callers who install custom round-trippers should implement Unwrap to
// preserve their chain.
//
// The leaf transport's TLSClientConfig is cloned before mutation so a
// caller-owned tls.Config shared across other clients is never modified.
func applyTLSSkipVerify(hc *http.Client, skip bool) {
	if hc == nil {
		return
	}
	if hc.Transport == nil {
		hc.Transport = http.DefaultTransport.(*http.Transport).Clone()
	}
	rt := unwrapTransport(hc.Transport)
	if rt == nil {
		// Wrapper doesn't implement Unwrap — chain can't be preserved.
		hc.Transport = &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: skip}, // #nosec G402 -- callers gate skip on isLocalHost
		}
		return
	}
	if rt.TLSClientConfig == nil {
		rt.TLSClientConfig = &tls.Config{InsecureSkipVerify: skip} // #nosec G402 -- callers gate skip on isLocalHost
		return
	}
	// Clone before mutating so we don't silently flip InsecureSkipVerify on
	// a tls.Config the caller shares with other clients.
	cloned := rt.TLSClientConfig.Clone()
	cloned.InsecureSkipVerify = skip // #nosec G402 -- callers gate skip on isLocalHost
	rt.TLSClientConfig = cloned
}

// unwrapTransport returns the underlying *http.Transport if rt is one, or if
// rt implements `Unwrap() http.RoundTripper` walks down to find one.
func unwrapTransport(rt http.RoundTripper) *http.Transport {
	for rt != nil {
		if t, ok := rt.(*http.Transport); ok {
			return t
		}
		type unwrapper interface{ Unwrap() http.RoundTripper }
		if u, ok := rt.(unwrapper); ok {
			rt = u.Unwrap()
			continue
		}
		return nil
	}
	return nil
}

// Organization returns the client's organization context
func (c *Client) Organization() string {
	return c.organization
}

// SetOrganization updates the client's organization context
func (c *Client) SetOrganization(organization string) {
	c.organization = organization
}

func (c *Client) requireOrganization() error {
	if c.organization == "" {
		return &ErrValidation{Errors: map[string]string{resourceOrganization: "organization context is required"}}
	}
	return nil
}

var resourceBySegment = map[string]string{
	collectionOrganizations: resourceOrganization,
	collectionProjects:      resourceProject,
	"targets":               resourceTarget,
	"environments":          resourceEnvironment,
	collectionSecrets:       resourceSecret,
}

// extractResourceFromURL attempts to extract resource type and ID from API URL
func extractResourceFromURL(u *url.URL) (resource, id string) {
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")

	// Common patterns:
	// /api/v1/organizations/{org} -> organization, {org}
	// /api/v1/organizations/{org}/projects/{project} -> project, {project}
	// /api/v1/organizations/{org}/projects/{project}/secrets -> secrets, {project}

	for i := 0; i < len(parts)-1; i++ {
		r, ok := resourceBySegment[parts[i]]
		if !ok {
			continue
		}
		next := parts[i+1]
		if r == resourceSecret && (next == "bulk" || next == "retrieve") {
			continue
		}
		return r, next
	}

	switch last := parts[len(parts)-1]; last {
	case collectionSecrets, collectionProjects, collectionOrganizations:
		return last, ""
	}

	return resourceGeneric, ""
}

func isLocalHost(u *url.URL) bool {
	if u == nil {
		return false
	}
	host := u.Hostname()
	switch host {
	case "localhost", "127.0.0.1", "::1":
		return true
	}

	return strings.HasSuffix(host, ".test") || strings.HasSuffix(host, ".localhost")
}
