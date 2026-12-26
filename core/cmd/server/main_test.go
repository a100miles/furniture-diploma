package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/planner"
)

func TestRoutes(t *testing.T) {
	k, err := kb.Default()
	if err != nil {
		t.Fatal(err)
	}
	h := routes(planner.New(k, nil))
	const room = `"room":{"width":4,"length":3,"height":2.7}`
	for _, tc := range []struct {
		method, path, body string
		status             int
		want               string
	}{
		{"GET", "/v1/health", "", http.StatusOK, `"products":0`},
		{"POST", "/v1/designs", `{` + room + `,"purpose":"office","budget_kzt":500000}`, http.StatusOK, `"designs":[]`},
		{"POST", "/v1/designs", `{` + room + `,"purpose":"garage","budget_kzt":500000}`, http.StatusUnprocessableEntity, "garage"},
		{"POST", "/v1/designs", `{"rooms":1}`, http.StatusBadRequest, "rooms"},
		{"GET", "/v1/designs", "", http.StatusMethodNotAllowed, ""},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.want) {
			t.Errorf("%s %s %s: got %d %s", tc.method, tc.path, tc.body, w.Code, w.Body)
		}
	}
}
