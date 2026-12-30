package replayapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNginxUpstreamMarksOnlyTheOriginalPath(t *testing.T) {
	const marker = "this-run"
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/api/health", http.StatusOK},
		{"GET", "/health", http.StatusNotFound},
		{"GET", "/api/health/", http.StatusNotFound},
		{"GET", "/api%2fhealth", http.StatusNotFound},
		{"POST", "/api/health", http.StatusNotFound},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		w := httptest.NewRecorder()
		nginxHealth(marker).ServeHTTP(w, req)
		if w.Code != tc.status || (w.Header().Get("X-Allstack-Probe") == marker) != (tc.status == 200) {
			t.Fatalf("%s %s: got %d with headers %+v", tc.method, tc.path, w.Code, w.Header())
		}
		if tc.status == 200 && w.Body.String() != `{"status":"ok"}` {
			t.Fatalf("got %s", w.Body.String())
		}
	}
}
