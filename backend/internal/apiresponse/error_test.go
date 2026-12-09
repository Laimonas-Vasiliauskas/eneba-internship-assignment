package apiresponse

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWriteErrorReturnsJSONAndPreservesStatus(t *testing.T) {
	recorder := httptest.NewRecorder()
	WriteError(recorder, http.StatusConflict, "Email already registered")

	if recorder.Code != http.StatusConflict {
		t.Fatalf("expected status %d, got %d", http.StatusConflict, recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("expected application/json, got %q", got)
	}
	var response map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if len(response) != 1 || response["error"] != "Email already registered" {
		t.Fatalf("unexpected error response %q", strings.TrimSpace(recorder.Body.String()))
	}
}
