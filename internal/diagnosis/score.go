package diagnosis

import (
	"strings"

	"github.com/cachelens/cachelens/internal/detector"
	"github.com/cachelens/cachelens/internal/fetcher"
)

// ScoreResult holds the 0-100 cache score and the individual factors.
type ScoreResult struct {
	Total   int
	Grade   string
	Factors []ScoreFactor
}

// ScoreFactor is one contribution (positive or negative) to the cache score.
type ScoreFactor struct {
	Description string
	Delta       int
}

// ComputeScore produces a 0-100 cache health score based on response headers.
// Start at 50; positive best-practices push it up, anti-patterns pull it down.
func ComputeScore(hop fetcher.HopResult, cc fetcher.CacheControlDirectives, det detector.DetectionResult) ScoreResult {
	score := 50
	var factors []ScoreFactor

	add := func(desc string, delta int) {
		score += delta
		factors = append(factors, ScoreFactor{desc, delta})
	}

	// ── Positive factors ──────────────────────────────────────────────────────

	if cc.Public {
		add("Cache-Control: public", +15)
	}
	if cc.SMaxAge != nil && *cc.SMaxAge > 0 {
		add("s-maxage set", +20)
	}
	if hop.Headers.Get("ETag") != "" {
		add("ETag present", +10)
	}
	if hop.Headers.Get("Last-Modified") != "" {
		add("Last-Modified present", +5)
	}
	vary := hop.Headers.Get("Vary")
	if vary != "*" && !strings.Contains(vary, "Authorization") {
		add("No Vary: * issues", +10)
	}
	if det.Status == detector.StatusHIT {
		add("CDN cache HIT", +15)
	}

	// ── Negative factors ──────────────────────────────────────────────────────

	if cc.Private {
		add("Cache-Control: private", -25)
	}
	if cc.NoStore {
		add("Cache-Control: no-store", -40)
	}
	if cc.NoCache {
		add("Cache-Control: no-cache", -15)
	}
	if cc.MaxAge != nil && *cc.MaxAge == 0 && !cc.Private && !cc.NoStore {
		add("max-age=0", -20)
	}
	if cc.SMaxAge == nil && !cc.Private && !cc.NoStore {
		add("No s-maxage set", -20)
	}
	if hop.Headers.Get("Set-Cookie") != "" {
		cookieName := extractCookieName(hop.Headers.Get("Set-Cookie"))
		desc := "Set-Cookie present"
		if cookieName != "" {
			desc = "Set-Cookie present (" + cookieName + ")"
		}
		add(desc, -30)
	}
	if strings.Contains(vary, "Authorization") {
		add("Vary: Authorization", -20)
	}
	if vary == "*" {
		add("Vary: *", -30)
	}
	if det.Status == detector.StatusDYNAMIC || det.Status == detector.StatusBYPASS {
		add("CDN not caching ("+string(det.Status)+")", -10)
	}

	if score > 100 {
		score = 100
	}
	if score < 0 {
		score = 0
	}

	return ScoreResult{
		Total:   score,
		Grade:   letterGrade(score),
		Factors: factors,
	}
}

func letterGrade(score int) string {
	switch {
	case score >= 90:
		return "A"
	case score >= 75:
		return "B"
	case score >= 60:
		return "C"
	case score >= 45:
		return "D"
	default:
		return "F"
	}
}
