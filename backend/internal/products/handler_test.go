package products

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestInvalidProductRequestsReturnJSONErrors(t *testing.T) {
	tests := []struct {
		name      string
		handler   func(*Handler, http.ResponseWriter, *http.Request)
		request   *http.Request
		wantError string
	}{
		{
			name:      "invalid minimum price",
			handler:   (*Handler).GetAll,
			request:   httptest.NewRequest(http.MethodGet, "/api/products?min_price=invalid", nil),
			wantError: "Invalid min_price",
		},
		{
			name:      "invalid product ID",
			handler:   (*Handler).GetByID,
			request:   productRequestWithID("invalid"),
			wantError: "Invalid product ID",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			test.handler(NewHandler(nil), recorder, test.request)

			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("expected status %d, got %d", http.StatusBadRequest, recorder.Code)
			}
			assertProductJSONError(t, recorder, test.wantError)
		})
	}
}

func productRequestWithID(id string) *http.Request {
	request := httptest.NewRequest(http.MethodGet, "/api/products/"+id, nil)
	request.SetPathValue("id", id)
	return request
}

func assertProductJSONError(t *testing.T, recorder *httptest.ResponseRecorder, message string) {
	t.Helper()
	if got := recorder.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("expected application/json, got %q", got)
	}
	var response map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if len(response) != 1 || response["error"] != message {
		t.Fatalf("expected error %q, got %q", message, recorder.Body.String())
	}
}
