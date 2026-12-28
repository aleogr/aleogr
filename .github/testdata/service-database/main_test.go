package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTheServiceAnswers(t *testing.T) {
	for _, path := range []string{"/healthz", "/"} {
		answer := httptest.NewRecorder()
		handler().ServeHTTP(answer, httptest.NewRequest(http.MethodGet, path, nil))
		if answer.Code != http.StatusOK {
			t.Errorf("%s answered %d", path, answer.Code)
		}
	}
}
