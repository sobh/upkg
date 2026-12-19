package web

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOpen(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != UserAgent {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch {
		case r.Header.Get("If-None-Match") == `"same"`:
			w.WriteHeader(http.StatusNotModified)
		case r.URL.Path == "/missing":
			w.WriteHeader(http.StatusNotFound)
		default:
			w.Write([]byte(`{"name": "upkg"}`))
		}
	}))
	defer server.Close()
	var answer struct{ Name string }
	if err := JSON(server.Client(), server.URL, &answer); err != nil || answer.Name != "upkg" {
		t.Errorf("JSON = %v, %+v", err, answer)
	}
	if _, _, err := Open(server.Client(), server.URL, "If-None-Match", `"same"`); !errors.Is(err, ErrNotModified) {
		t.Errorf("unchanged: %v", err)
	}
	if _, err := Read(server.Client(), server.URL+"/missing"); err == nil {
		t.Error("a 404 was read")
	}
}
