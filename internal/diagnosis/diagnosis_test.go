package diagnosis

import (
	"net/http"
	"strings"
	"testing"

	"github.com/cachelens/cachelens/internal/detector"
	"github.com/cachelens/cachelens/internal/fetcher"
)

func makeHop(headers map[string]string) fetcher.HopResult {
	h := make(http.Header)
	for k, v := range headers {
		h.Set(k, v)
	}
	return fetcher.HopResult{URL: "https://example.com", StatusCode: 200, Headers: h}
}

func makeFetchResult(hop fetcher.HopResult) *fetcher.FetchResult {
	return &fetcher.FetchResult{Hops: []fetcher.HopResult{hop}, FinalHop: hop}
}

func hasReason(reasons []Reason, severity, substr string) bool {
	for _, r := range reasons {
		if r.Severity == severity && strings.Contains(r.Message, substr) {
			return true
		}
	}
	return false
}

func TestDiagnosePrivate(t *testing.T) {
	hop := makeHop(map[string]string{"Cache-Control": "private, max-age=0"})
	result := Diagnose(
		makeFetchResult(hop),
		detector.DetectionResult{CDN: detector.CDNUnknown, Status: detector.StatusUNKNOWN},
		nil,
	)
	if result.IsCacheable {
		t.Error("expected not cacheable for private Cache-Control")
	}
	if !hasReason(result.Reasons, "error", "private") {
		t.Error("expected an error reason about private directive")
	}
}

func TestDiagnoseNoStore(t *testing.T) {
	hop := makeHop(map[string]string{"Cache-Control": "no-store"})
	result := Diagnose(
		makeFetchResult(hop),
		detector.DetectionResult{CDN: detector.CDNUnknown, Status: detector.StatusUNKNOWN},
		nil,
	)
	if result.IsCacheable {
		t.Error("expected not cacheable for no-store")
	}
	if !hasReason(result.Reasons, "error", "no-store") {
		t.Error("expected an error reason about no-store directive")
	}
}

func TestDiagnoseHit(t *testing.T) {
	hop := makeHop(map[string]string{
		"Cache-Control":   "public, s-maxage=300",
		"CF-Cache-Status": "HIT",
		"Server":          "cloudflare",
		"Age":             "100",
	})
	result := Diagnose(
		makeFetchResult(hop),
		detector.DetectionResult{CDN: detector.CDNCloudflare, Status: detector.StatusHIT},
		nil,
	)
	if !result.IsCacheable {
		t.Errorf("expected cacheable for HIT, reasons: %+v", result.Reasons)
	}
	if result.RemainingTTL == nil {
		t.Fatal("expected remaining TTL to be set")
	}
	if *result.RemainingTTL != 200 {
		t.Errorf("expected TTL 200 (300-100), got %d", *result.RemainingTTL)
	}
}

func TestDiagnoseVaryWildcard(t *testing.T) {
	hop := makeHop(map[string]string{
		"Cache-Control": "public, max-age=300",
		"Vary":          "*",
	})
	result := Diagnose(
		makeFetchResult(hop),
		detector.DetectionResult{CDN: detector.CDNUnknown, Status: detector.StatusMISS},
		nil,
	)
	if result.IsCacheable {
		t.Error("expected not cacheable with Vary: *")
	}
	if !hasReason(result.Reasons, "error", "Vary: *") {
		t.Error("expected an error reason about Vary: *")
	}
}

func TestDiagnoseVaryAuthorization(t *testing.T) {
	hop := makeHop(map[string]string{
		"Cache-Control": "public, max-age=300",
		"Vary":          "Authorization",
	})
	result := Diagnose(
		makeFetchResult(hop),
		detector.DetectionResult{CDN: detector.CDNUnknown, Status: detector.StatusMISS},
		nil,
	)
	if result.IsCacheable {
		t.Error("expected not cacheable with Vary: Authorization")
	}
}

func TestDiagnoseSetCookie(t *testing.T) {
	hop := makeHop(map[string]string{
		"Cache-Control": "public, max-age=300",
		"Set-Cookie":    "session_id=abc123; Path=/; HttpOnly",
	})
	result := Diagnose(
		makeFetchResult(hop),
		detector.DetectionResult{CDN: detector.CDNCloudflare, Status: detector.StatusBYPASS},
		nil,
	)
	if result.IsCacheable {
		t.Error("expected not cacheable when Set-Cookie is present")
	}
	if !hasReason(result.Reasons, "error", "session_id") {
		t.Error("expected cookie name in error reason")
	}
}

func TestDiagnoseStale(t *testing.T) {
	hop := makeHop(map[string]string{
		"Cache-Control": "public, s-maxage=60",
		"Age":           "120",
	})
	result := Diagnose(
		makeFetchResult(hop),
		detector.DetectionResult{CDN: detector.CDNCloudflare, Status: detector.StatusSTALE},
		nil,
	)
	if result.RemainingTTL == nil {
		t.Fatal("expected TTL to be set")
	}
	if *result.RemainingTTL != -60 {
		t.Errorf("expected TTL -60, got %d", *result.RemainingTTL)
	}
	if !hasReason(result.Reasons, "error", "STALE") {
		t.Error("expected stale error reason")
	}
}

func TestDiagnoseSMaxAgeWarning(t *testing.T) {
	hop := makeHop(map[string]string{
		"Cache-Control": "public, max-age=300",
	})
	result := Diagnose(
		makeFetchResult(hop),
		detector.DetectionResult{CDN: detector.CDNUnknown, Status: detector.StatusUNKNOWN},
		nil,
	)
	if !hasReason(result.Reasons, "warning", "s-maxage") {
		t.Error("expected warning about missing s-maxage")
	}
}

func TestDiagnoseCloudflareJson(t *testing.T) {
	hop := makeHop(map[string]string{
		"Cache-Control":   "public, max-age=60",
		"CF-Cache-Status": "DYNAMIC",
		"Server":          "cloudflare",
		"Content-Type":    "application/json",
	})
	result := Diagnose(
		makeFetchResult(hop),
		detector.DetectionResult{CDN: detector.CDNCloudflare, Status: detector.StatusDYNAMIC},
		nil,
	)
	if !hasReason(result.Reasons, "warning", "JSON route") {
		t.Error("expected warning about JSON route and DYNAMIC status")
	}
}

func TestSuggestionsGenerated(t *testing.T) {
	hop := makeHop(map[string]string{"Cache-Control": "private, max-age=0"})
	result := Diagnose(
		makeFetchResult(hop),
		detector.DetectionResult{CDN: detector.CDNUnknown, Status: detector.StatusUNKNOWN},
		nil,
	)
	if len(result.Suggestions) == 0 {
		t.Error("expected at least one suggestion for private response")
	}
}
