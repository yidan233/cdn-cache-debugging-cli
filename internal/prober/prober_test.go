package prober

import (
	"context"
	"net/http"
	"strconv"
	"testing"

	"github.com/cachelens/cachelens/internal/detector"
	"github.com/cachelens/cachelens/internal/fetcher"
)

type mockFetcher struct {
	status detector.CacheStatus
	age    int
	err    error
}

func (m *mockFetcher) Fetch(ctx context.Context, rawURL string) (*fetcher.FetchResult, error) {
	if m.err != nil {
		return nil, m.err
	}
	headers := make(http.Header)
	switch m.status {
	case detector.StatusHIT:
		headers.Set("Server", "cloudflare")
		headers.Set("CF-Cache-Status", "HIT")
	case detector.StatusMISS:
		headers.Set("Server", "cloudflare")
		headers.Set("CF-Cache-Status", "MISS")
	}
	if m.age > 0 {
		headers.Set("Age", strconv.Itoa(m.age))
	}
	hop := fetcher.HopResult{
		URL:        rawURL,
		StatusCode: 200,
		Headers:    headers,
	}
	return &fetcher.FetchResult{Hops: []fetcher.HopResult{hop}, FinalHop: hop}, nil
}

func TestProbeRegionsAllReturn(t *testing.T) {
	regions := []string{"us-east", "eu-west", "ap-south"}
	f := &mockFetcher{status: detector.StatusHIT, age: 100}

	results := probeWithFetcher(f, "https://example.com", regions)

	if len(results) != 3 {
		t.Errorf("expected 3 results, got %d", len(results))
	}
	for _, r := range results {
		if r.Error != nil {
			t.Errorf("unexpected error for region %s: %v", r.Region, r.Error)
		}
		if r.Status != detector.StatusHIT {
			t.Errorf("expected HIT for region %s, got %s", r.Region, r.Status)
		}
	}
}

func TestProbeRegionsEmpty(t *testing.T) {
	f := &mockFetcher{status: detector.StatusMISS}
	results := probeWithFetcher(f, "https://example.com", []string{})
	if len(results) != 0 {
		t.Errorf("expected 0 results for empty regions, got %d", len(results))
	}
}

func TestProbeRegionsAgeSet(t *testing.T) {
	f := &mockFetcher{status: detector.StatusHIT, age: 42}
	results := probeWithFetcher(f, "https://example.com", []string{"us-east"})
	if len(results) != 1 {
		t.Fatalf("expected 1 result")
	}
	if results[0].Age != 42 {
		t.Errorf("expected age 42, got %d", results[0].Age)
	}
}

func TestAddRegionParam(t *testing.T) {
	tests := []struct {
		rawURL   string
		region   string
		contains string
	}{
		{"https://example.com/path", "us-east", "_cachelens_region=us-east"},
		{"https://example.com/path?foo=bar", "eu-west", "_cachelens_region=eu-west"},
	}
	for _, tt := range tests {
		got := addRegionParam(tt.rawURL, tt.region)
		if !containsStr(got, tt.contains) {
			t.Errorf("addRegionParam(%q, %q) = %q, want it to contain %q", tt.rawURL, tt.region, got, tt.contains)
		}
	}
}

func containsStr(s, sub string) bool {
	return len(s) >= len(sub) && func() bool {
		for i := 0; i <= len(s)-len(sub); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	}()
}
