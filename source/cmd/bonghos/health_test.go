package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalHealthProbe(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		ok     bool
	}{
		{200, `{"ok":true}`, true}, {200, `{"version":"test"}`, false}, {503, `{"ok":true}`, false}, {200, "invalid", false}, {302, "", false},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/health" {
				t.Error(r.URL.Path)
			}
			if tc.status == 302 {
				w.Header().Set("Location", "/elsewhere")
			}
			w.WriteHeader(tc.status)
			fmt.Fprint(w, tc.body)
		}))
		got := panelHealthy(srv.URL)
		srv.Close()
		if got != tc.ok {
			t.Error(tc)
		}
	}
}
