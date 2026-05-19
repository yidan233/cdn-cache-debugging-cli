package diagnosis

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/cachelens/cachelens/internal/detector"
	"github.com/cachelens/cachelens/internal/fetcher"
	"github.com/cachelens/cachelens/internal/prober"
)

// Reason is a single explanation of why content is or is not cached.
type Reason struct {
	Severity string // "error", "warning", or "info"
	Message  string
}

// DiagnosisResult is the full analysis of a URL's cache behaviour.
type DiagnosisResult struct {
	URL          string
	IsCacheable  bool
	CDN          detector.CDNProvider
	CacheStatus  detector.CacheStatus
	Reasons      []Reason
	Suggestions  []string
	Hops         []fetcher.HopResult
	Regions      []prober.RegionResult
	RemainingTTL *int        // seconds; nil if TTL cannot be computed
	Score        ScoreResult // 0-100 cache health score
	CFRule       *CFRuleResult // non-nil only for Cloudflare responses with fixable issues
}

// Diagnose analyses the fetch result, CDN detection, and optional region probes
// to produce a complete cacheability diagnosis. It contains no I/O.
func Diagnose(fetchResult *fetcher.FetchResult, det detector.DetectionResult, regions []prober.RegionResult) DiagnosisResult {
	hop := fetchResult.FinalHop
	cc := fetcher.ParseCacheControl(hop.Headers.Get("Cache-Control"))

	result := DiagnosisResult{
		URL:         hop.URL,
		CDN:         det.CDN,
		CacheStatus: det.Status,
		Hops:        fetchResult.Hops,
		Regions:     regions,
	}

	reasons := runRules(fetchResult.Hops, hop, cc, det)

	ttl := computeTTL(hop.Headers, cc)
	result.RemainingTTL = ttl
	if ttl != nil && *ttl < 0 {
		reasons = append(reasons, Reason{
			Severity: "error",
			Message:  fmt.Sprintf("Content is STALE — TTL expired %ds ago", -*ttl),
		})
	}

	result.Reasons = reasons
	result.IsCacheable = isCacheable(reasons, det)
	result.Suggestions = generateSuggestions(reasons, det.CDN)
	result.Score = ComputeScore(hop, cc, det)
	if det.CDN == detector.CDNCloudflare {
		result.CFRule = GenerateCFRule(hop.URL, hop, cc, reasons)
	}

	return result
}

func isCacheable(reasons []Reason, det detector.DetectionResult) bool {
	for _, r := range reasons {
		if r.Severity == "error" {
			return false
		}
	}
	switch det.Status {
	case detector.StatusHIT, detector.StatusSTALE, detector.StatusREVALIDATED:
		return true
	}
	return false
}

func computeTTL(headers http.Header, cc fetcher.CacheControlDirectives) *int {
	age := 0
	if a := headers.Get("Age"); a != "" {
		age, _ = strconv.Atoi(a)
	}

	if cc.SMaxAge != nil {
		ttl := *cc.SMaxAge - age
		return &ttl
	}
	if cc.MaxAge != nil {
		ttl := *cc.MaxAge - age
		return &ttl
	}

	// Fall back to Expires - Date when no explicit max-age directive exists.
	expiresStr := headers.Get("Expires")
	dateStr := headers.Get("Date")
	if expiresStr != "" && dateStr != "" {
		expires, err1 := http.ParseTime(expiresStr)
		date, err2 := http.ParseTime(dateStr)
		if err1 == nil && err2 == nil {
			ttl := int(expires.Sub(date).Seconds())
			return &ttl
		}
	}
	return nil
}
