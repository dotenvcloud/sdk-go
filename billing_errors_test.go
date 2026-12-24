package dotenv

import (
	"errors"
	"net/http"
	"testing"
)

func TestPlanLimitExceededCarriesUpgradeURL(t *testing.T) {
	resp := validationResponse(http.StatusPaymentRequired,
		`{"message":"Your organization has exceeded its project limit. Please upgrade your plan to continue.",`+
			`"error":"plan_limit_exceeded","resource":"projects","usage":{"used":3,"limit":2},`+
			`"upgrade_url":"https://dotenv.cloud/o/abc/billing"}`)
	defer resp.Body.Close()

	err := checkResponse(resp)

	var perr *ErrPlanLimitExceeded
	if !errors.As(err, &perr) {
		t.Fatalf("got %T (%v), want *ErrPlanLimitExceeded", err, err)
	}
	if perr.UpgradeURL != "https://dotenv.cloud/o/abc/billing" || perr.Resource != "projects" {
		t.Errorf("got %+v", perr)
	}
	if perr.Error() != "Your organization has exceeded its project limit. Please upgrade your plan to continue." {
		t.Errorf("Error() = %q", perr.Error())
	}
	if !IsPlanLimitExceeded(err) {
		t.Error("IsPlanLimitExceeded = false")
	}
}

func TestPlanLimitExceededWithoutUpgradeURL(t *testing.T) {
	resp := validationResponse(http.StatusPaymentRequired,
		`{"error":"plan_limit_exceeded","message":"Project limit reached","resource":"projects","limit":2}`)
	defer resp.Body.Close()

	var perr *ErrPlanLimitExceeded
	if !errors.As(checkResponse(resp), &perr) || perr.UpgradeURL != "" || perr.Message != "Project limit reached" {
		t.Fatalf("got %+v", perr)
	}
}

func TestPaymentOverdueCarriesPayURL(t *testing.T) {
	resp := validationResponse(http.StatusPaymentRequired, `{"error":"payment_overdue",`+
		`"message":"This organization is suspended until its overdue invoices are paid.","pay_url":"https://dotenv.cloud/pay/inv_1"}`)
	defer resp.Body.Close()

	err := checkResponse(resp)

	var perr *ErrPaymentOverdue
	if !errors.As(err, &perr) {
		t.Fatalf("got %T (%v), want *ErrPaymentOverdue", err, err)
	}
	if perr.PayURL != "https://dotenv.cloud/pay/inv_1" {
		t.Errorf("PayURL = %q", perr.PayURL)
	}
	if perr.Error() != "This organization is suspended until its overdue invoices are paid." {
		t.Errorf("Error() = %q", perr.Error())
	}
	if !IsPaymentOverdue(err) {
		t.Error("IsPaymentOverdue = false")
	}
}

func TestUnknownPaymentRequiredCodeFallsThrough(t *testing.T) {
	resp := validationResponse(http.StatusPaymentRequired, `{"error":"something_else","message":"nope"}`)
	defer resp.Body.Close()

	var eresp *ErrorResponse
	if !errors.As(checkResponse(resp), &eresp) || eresp.ErrorCode != "something_else" {
		t.Fatalf("want *ErrorResponse with the server code, got %v", eresp)
	}
}

func TestForbiddenCarriesRequiredPermission(t *testing.T) {
	resp := validationResponse(http.StatusForbidden,
		`{"error":"insufficient_permissions","message":"Insufficient permissions","required_permission":"secret:decrypt"}`)
	defer resp.Body.Close()

	var ferr *ErrForbidden
	if !errors.As(checkResponse(resp), &ferr) || ferr.RequiredPermission != "secret:decrypt" {
		t.Fatalf("got %+v", ferr)
	}
}

func TestForbiddenWithoutRequiredPermission(t *testing.T) {
	resp := validationResponse(http.StatusForbidden, `{"message":"Your organization has been suspended.","reason":"Terms violation"}`)
	defer resp.Body.Close()

	var ferr *ErrForbidden
	if !errors.As(checkResponse(resp), &ferr) || ferr.RequiredPermission != "" {
		t.Fatalf("got %+v", ferr)
	}
}
