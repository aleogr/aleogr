package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWithNothingToldTheProgramSaysSo(t *testing.T) {
	t.Setenv("DATABASE_HOST", "")
	if said := database(context.Background()); !strings.Contains(said, "not told") {
		t.Errorf("said %q", said)
	}
}

func TestThePassIsAskedAsTheCloudWants(t *testing.T) {
	cloud := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Metadata-Flavor") != "Google" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		fmt.Fprint(w, `{"access_token":"a-pass"}`)
	}))
	defer cloud.Close()
	if got, err := pass(context.Background(), cloud.URL); err != nil || got != "a-pass" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestWithNoPassNothingIsOpened(t *testing.T) {
	cloud := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer cloud.Close()
	if conn, err := connect(context.Background(), "127.0.0.1", "a", "b", cloud.URL); err == nil {
		conn.Close(context.Background())
		t.Error("connected with no pass")
	}
}
