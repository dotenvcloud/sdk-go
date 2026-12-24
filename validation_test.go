package dotenv

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func validationResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestLaravelValidationErrorsAreMapped(t *testing.T) {
	body := `{"message":"The name field is required. (and 1 more error)",` +
		`"errors":{"name":["The name field is required.","The name must be a string."],"slug":["The slug is taken."]}}`
	resp := validationResponse(http.StatusUnprocessableEntity, body)
	defer resp.Body.Close()

	err := checkResponse(resp)

	var verr *ErrValidation
	if !errors.As(err, &verr) {
		t.Fatalf("got %T (%v), want *ErrValidation", err, err)
	}
	if got := verr.Errors["name"]; got != "The name field is required.; The name must be a string." {
		t.Errorf("name = %q", got)
	}
	if got := verr.Errors["slug"]; got != "The slug is taken." {
		t.Errorf("slug = %q", got)
	}
}

func TestSingleMessageValidationErrorsStillMap(t *testing.T) {
	resp := validationResponse(http.StatusBadRequest, `{"message":"bad","errors":{"name":"is required"}}`)
	defer resp.Body.Close()

	var verr *ErrValidation
	if !errors.As(checkResponse(resp), &verr) || verr.Errors["name"] != "is required" {
		t.Fatalf("want ErrValidation with name=is required")
	}
}
