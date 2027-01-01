package dotenv

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

// ErrorResponse represents an API error response.
//
// `ErrorCode` carries the machine code from the F-19 standardized envelope
// (`{"error":"<code>", "message":..., "details":...}`). SDK callers should
// prefer `errors.Is(err, dotenv.ErrXxx)` over comparing message strings.
type ErrorResponse struct {
	Response  *http.Response
	Message   string            `json:"message"`
	Errors    map[string]string `json:"errors,omitempty"`
	Code      string            `json:"code,omitempty"`
	ErrorCode string            `json:"error,omitempty"`
	Details   json.RawMessage   `json:"details,omitempty"`
}

func (e *ErrorResponse) Error() string {
	if e.Response == nil || e.Response.Request == nil {
		return fmt.Sprintf("api error: %s", e.Message)
	}
	return fmt.Sprintf("%v %v: %d %v",
		e.Response.Request.Method, e.Response.Request.URL,
		e.Response.StatusCode, e.Message)
}

// Sentinel errors for machine codes returned by the F-19 envelope. Use with
// errors.Is — they are also wrapped by typed errors below so existing
// `ErrValidation` / `ErrorResponse` callers continue to work.
var (
	// ErrClientManagedEncryption — server returned `client_managed_encryption`.
	//
	// Deprecated: The API no longer sends this code.
	ErrClientManagedEncryption = errors.New("project uses client-managed encryption")

	// ErrInvalidParameterCombination — server returned
	// `invalid_parameter_combination` (e.g. merge=true without decrypt=true).
	ErrInvalidParameterCombination = errors.New("invalid parameter combination")

	// ErrNoActiveEncryptionKey — server returned `no_active_encryption_key`.
	ErrNoActiveEncryptionKey = errors.New("no active encryption key for project")

	// ErrKeyProofMismatch — server returned `key_proof_mismatch`: the key used to
	// encrypt does not match the project's established key. The write was refused.
	ErrKeyProofMismatch = errors.New("encryption key does not match the project's key")

	// ErrKeyProofRequired — server returned `key_proof_required`: a client-managed
	// project has no key verification configured yet (re-establish its key).
	ErrKeyProofRequired = errors.New("project has no key verification configured")

	// ErrKeyProofClientOutdated — server returned `key_proof_client_outdated`:
	// the project's key uses the v2 proof and none was sent.
	ErrKeyProofClientOutdated = errors.New("project key needs a newer client; update the dotEnv CLI or SDK")

	// ErrKeyVersionConflict — server returned `key_version_conflict`.
	//
	// Deprecated: The API no longer sends this code.
	ErrKeyVersionConflict = errors.New("key version conflict; refetch pending versions and retry")

	// ErrContentRequiredForOldKey — server returned `content_required_for_old_key`:
	// restoring a client-managed old-key version requires the version re-encrypted
	// under the current key plus the current key proof.
	ErrContentRequiredForOldKey = errors.New("client re-encrypted content required to restore this old-key version")

	// ErrVersionProtected — server returned `version_protected`: refusing to delete
	// the only restore snapshot of a deleted secret.
	ErrVersionProtected = errors.New("version is the only restore snapshot of a deleted secret")

	// ErrVersionLocked — server returned `version_locked`: the version is outside
	// the organization plan's history retention window. Its metadata is still
	// listed, but fetching its content or restoring it requires a plan upgrade.
	ErrVersionLocked = errors.New("version is outside the plan's history retention window")
)

// errCodeMap maps server-side machine codes to SDK sentinel errors. Codes
// added here surface to callers via `errors.Is`.
var errCodeMap = map[string]error{
	"client_managed_encryption":     ErrClientManagedEncryption,
	CodeInvalidParameterCombination: ErrInvalidParameterCombination,
	CodeNoActiveEncryptionKey:       ErrNoActiveEncryptionKey,
	CodeKeyProofMismatch:            ErrKeyProofMismatch,
	CodeKeyProofRequired:            ErrKeyProofRequired,
	CodeKeyProofClientOutdated:      ErrKeyProofClientOutdated,
	"key_version_conflict":          ErrKeyVersionConflict,
	CodeContentRequiredForOldKey:    ErrContentRequiredForOldKey,
	CodeVersionProtected:            ErrVersionProtected,
	CodeVersionLocked:               ErrVersionLocked,
}

// ErrAPI wraps an ErrorResponse with a sentinel for `errors.Is` while keeping
// the structured server payload available via `Response`.
type ErrAPI struct {
	Sentinel error
	*ErrorResponse
}

func (e *ErrAPI) Error() string {
	if e.ErrorResponse != nil {
		return e.ErrorResponse.Error()
	}
	if e.Sentinel != nil {
		return e.Sentinel.Error()
	}
	return "api error"
}

func (e *ErrAPI) Unwrap() error { return e.Sentinel }

// As lets errors.As reach the *ErrorResponse behind the sentinel.
func (e *ErrAPI) As(target any) bool {
	if t, ok := target.(**ErrorResponse); ok && e.ErrorResponse != nil {
		*t = e.ErrorResponse
		return true
	}
	return false
}

// IsClientManagedEncryption reports whether err (or any wrapped error) is
// the server's `client_managed_encryption` response.
//
// Deprecated: The API no longer sends this code.
func IsClientManagedEncryption(err error) bool {
	return errors.Is(err, ErrClientManagedEncryption)
}

// IsInvalidParameterCombination reports whether err (or any wrapped error) is
// the server's `invalid_parameter_combination` response.
func IsInvalidParameterCombination(err error) bool {
	return errors.Is(err, ErrInvalidParameterCombination)
}

// apiResponse lets a typed error unwrap to the response it came from, so
// errors.As(err, &*ErrorResponse) reaches the server's error code.
type apiResponse struct{ response *ErrorResponse }

func (r apiResponse) Unwrap() error {
	if r.response == nil {
		return nil
	}
	return r.response
}

// Common error types
type (
	// ErrNotFound indicates a resource was not found
	ErrNotFound struct {
		apiResponse
		Resource string
		ID       string
	}

	// ErrUnauthorized indicates authentication failed
	ErrUnauthorized struct {
		apiResponse
		Message string
	}

	// ErrForbidden indicates access is denied to a resource
	ErrForbidden struct {
		apiResponse
		Resource           string
		ID                 string
		Action             string // e.g., "access", "modify", "delete"
		RequiredPermission string
	}

	// ErrRateLimited indicates rate limit exceeded
	ErrRateLimited struct {
		apiResponse
		RetryAfter int
	}

	// ErrValidation indicates validation failed
	ErrValidation struct {
		apiResponse
		Errors map[string]string
	}

	// ErrConflict indicates a resource conflict (e.g., duplicate)
	ErrConflict struct {
		apiResponse
		Resource string
		Field    string
		Value    string
	}

	// ErrPlanLimitExceeded indicates the organization is over a plan limit or
	// its metered API allowance. UpgradeURL is empty when the server sends none.
	ErrPlanLimitExceeded struct {
		apiResponse
		Message    string
		Resource   string
		UpgradeURL string
	}

	// ErrPaymentOverdue indicates the organization is suspended for an overdue invoice.
	ErrPaymentOverdue struct {
		apiResponse
		Message string
		PayURL  string
	}
)

func (e ErrNotFound) Error() string {
	if e.ID != "" {
		return fmt.Sprintf("%s '%s' not found", e.Resource, e.ID)
	}
	return fmt.Sprintf("%s not found", e.Resource)
}

func (e ErrUnauthorized) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return "unauthorized"
}

func (e ErrForbidden) Error() string {
	if e.Action != "" && e.ID != "" {
		return fmt.Sprintf("forbidden: cannot %s %s '%s'", e.Action, e.Resource, e.ID)
	}
	if e.ID != "" {
		return fmt.Sprintf("access denied to %s '%s'", e.Resource, e.ID)
	}
	return fmt.Sprintf("access denied to %s", e.Resource)
}

func (e ErrRateLimited) Error() string {
	return fmt.Sprintf("rate limited, retry after %d seconds", e.RetryAfter)
}

func (e ErrValidation) Error() string {
	return fmt.Sprintf("validation failed: %v", e.Errors)
}

func (e ErrConflict) Error() string {
	if e.Field != "" && e.Value != "" {
		return fmt.Sprintf("%s already exists with %s '%s'", e.Resource, e.Field, e.Value)
	}
	return fmt.Sprintf("%s already exists", e.Resource)
}

func (e ErrPlanLimitExceeded) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return "plan limit exceeded"
}

func (e ErrPaymentOverdue) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return "payment overdue"
}

// IsNotFound checks if error is a not found error
func IsNotFound(err error) bool {
	_, ok := err.(*ErrNotFound)
	return ok
}

// IsUnauthorized checks if error is unauthorized
func IsUnauthorized(err error) bool {
	_, ok := err.(*ErrUnauthorized)
	return ok
}

// IsForbidden checks if error is forbidden
func IsForbidden(err error) bool {
	_, ok := err.(*ErrForbidden)
	return ok
}

// IsRateLimited checks if error is rate limited
func IsRateLimited(err error) bool {
	_, ok := err.(*ErrRateLimited)
	return ok
}

// IsValidation checks if error is validation error
func IsValidation(err error) bool {
	_, ok := err.(*ErrValidation)
	return ok
}

// IsConflict checks if error is conflict error
func IsConflict(err error) bool {
	_, ok := err.(*ErrConflict)
	return ok
}

// IsPlanLimitExceeded checks if error is a plan limit error
func IsPlanLimitExceeded(err error) bool {
	_, ok := err.(*ErrPlanLimitExceeded)
	return ok
}

// IsPaymentOverdue checks if error is a payment overdue error
func IsPaymentOverdue(err error) bool {
	_, ok := err.(*ErrPaymentOverdue)
	return ok
}
