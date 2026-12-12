package updatecheck

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCompareSemver(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v0.5.0", "0.4.2", 1},
		{"0.4.2", "v0.4.2", 0},
		{"0.4.1", "0.4.2", -1},
		{"1.0.0", "1.0.0-beta", 1},
		{"1.0.0-alpha", "1.0.0-beta", -1},
		{"garbage", "1.0.0", 0},
		{"2", "1.9.9", 1},
	}
	for _, tc := range cases {
		if got := CompareSemver(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareSemver(%q,%q)=%d want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestCheckMockedReleaseAPI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("missing user agent")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v0.5.0","name":"DB Quick-Browser v0.5.0",
			"html_url":"https://github.com/hidecard/db-quick-browser/releases/tag/v0.5.0",
			"published_at":"2026-12-20T00:00:00Z"}`))
	}))
	defer server.Close()
	client := &Client{URL: server.URL, Current: "0.4.2"}
	info, err := client.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !info.UpdateAvailable || info.LatestVersion != "0.5.0" || !info.Checked {
		t.Fatalf("info = %+v", info)
	}
	// Rate-limited/offline responses surface as errors for the app
	// layer to swallow on automatic checks.
	limited := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer limited.Close()
	if _, err := (&Client{URL: limited.URL, Current: "0.4.2"}).Check(context.Background()); err == nil {
		t.Fatal("403 accepted")
	}
}
