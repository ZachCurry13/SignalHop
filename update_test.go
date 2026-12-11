package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUpdateCheck(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"1.9.0", "v1.10.0", true}, {"1.10.0", "v1.10.0", false}, {"1.10.1", "v1.10.0", false}, {"2.0.0", "v10.0.0", true}, {"dev", "v1.0.0", false}, {"1.0.0", "v1.1.0-rc1", false}} {
		if got := newer(c.a, c.b); got != c.want {
			t.Errorf("newer(%s, %s) = %v", c.a, c.b, got)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"tag_name":"v1.12.0","body":"notes"}`))
	}))
	defer srv.Close()
	if tag, err := latestRelease(context.Background(), srv.URL); err != nil || tag != "v1.12.0" {
		t.Fatalf("latestRelease: %q %v", tag, err)
	}
}
