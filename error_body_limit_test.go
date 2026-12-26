package dotenv

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

func TestErrorBodyReadIsCapped(t *testing.T) {
	body := &countingReader{r: io.MultiReader(
		strings.NewReader(`{"message":"boom"}`),
		strings.NewReader(strings.Repeat(" ", 8*maxErrorBodyBytes)),
	)}
	resp := &http.Response{StatusCode: http.StatusInternalServerError, Body: io.NopCloser(body), Request: &http.Request{}}

	err := checkResponse(resp)

	if body.n > maxErrorBodyBytes {
		t.Fatalf("read %d bytes of the error body, cap is %d", body.n, maxErrorBodyBytes)
	}
	errResp, ok := err.(*ErrorResponse)
	if !ok || errResp.Message != "boom" {
		t.Fatalf("err = %#v", err)
	}
}
