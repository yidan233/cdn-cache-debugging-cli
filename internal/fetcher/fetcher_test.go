package fetcher

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchNoRedirects(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=300")
		w.Header().Set("CF-Cache-Status", "HIT")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	result, err := FetchWithRedirects(srv.URL)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.Hops) != 1 {
		t.Errorf("expected 1 hop, got %d", len(result.Hops))
	}
	if result.FinalHop.StatusCode != 200 {
		t.Errorf("expected 200, got %d", result.FinalHop.StatusCode)
	}
	if result.FinalHop.Headers.Get("CF-Cache-Status") != "HIT" {
		t.Error("expected CF-Cache-Status: HIT")
	}
}

func TestFetchWithRedirect(t *testing.T) {
	final := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=60")
		w.WriteHeader(http.StatusOK)
	}))
	defer final.Close()

	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, final.URL, http.StatusMovedPermanently)
	}))
	defer redirector.Close()

	result, err := FetchWithRedirects(redirector.URL)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.Hops) != 2 {
		t.Errorf("expected 2 hops, got %d", len(result.Hops))
	}
	if !result.Hops[0].IsRedirect {
		t.Error("expected first hop to be a redirect")
	}
	if result.FinalHop.StatusCode != 200 {
		t.Errorf("expected final status 200, got %d", result.FinalHop.StatusCode)
	}
}

func TestFetchHeadersPreserved(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Custom", "test-value")
		w.Header().Set("Vary", "Accept-Encoding")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	result, err := FetchWithRedirects(srv.URL)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.FinalHop.Headers.Get("X-Custom") != "test-value" {
		t.Error("expected X-Custom header to be preserved")
	}
}

func TestParseCacheControl(t *testing.T) {
	tests := []struct {
		name   string
		header string
		check  func(CacheControlDirectives) bool
	}{
		{
			"public with max-age",
			"public, max-age=300",
			func(d CacheControlDirectives) bool {
				return d.Public && d.MaxAge != nil && *d.MaxAge == 300
			},
		},
		{
			"private no-cache",
			"private, no-cache",
			func(d CacheControlDirectives) bool {
				return d.Private && d.NoCache
			},
		},
		{
			"s-maxage and max-age",
			"public, s-maxage=3600, max-age=60",
			func(d CacheControlDirectives) bool {
				return d.Public && d.SMaxAge != nil && *d.SMaxAge == 3600 && d.MaxAge != nil && *d.MaxAge == 60
			},
		},
		{
			"no-store",
			"no-store",
			func(d CacheControlDirectives) bool { return d.NoStore },
		},
		{
			"empty header",
			"",
			func(d CacheControlDirectives) bool {
				return !d.Public && !d.Private && d.MaxAge == nil && d.SMaxAge == nil
			},
		},
		{
			"must-revalidate",
			"public, max-age=0, must-revalidate",
			func(d CacheControlDirectives) bool {
				return d.MustRevalidate && d.MaxAge != nil && *d.MaxAge == 0
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := ParseCacheControl(tt.header)
			if !tt.check(d) {
				t.Errorf("ParseCacheControl(%q) failed check", tt.header)
			}
		})
	}
}
