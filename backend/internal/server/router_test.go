package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestJSONErrorMiddlewareDispatchesProductPathValues(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/products/{id}", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(r.PathValue("id")))
	})
	mux.HandleFunc("GET /api/products/{id}/offers", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(r.PathValue("id")))
	})

	tests := []struct {
		name string
		path string
		want string
	}{
		{name: "product details", path: "/api/products/42", want: "42"},
		{name: "product offers", path: "/api/products/42/offers", want: "42"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, test.path, nil)

			jsonErrorMiddleware(mux).ServeHTTP(recorder, request)

			if recorder.Code != http.StatusOK {
				t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
			}
			if got := recorder.Body.String(); got != test.want {
				t.Fatalf("expected path value %q, got %q", test.want, got)
			}
		})
	}
}
