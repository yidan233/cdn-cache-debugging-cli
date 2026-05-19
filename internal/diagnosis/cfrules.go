package diagnosis

import (
	"fmt"
	"net/url"

	"github.com/cachelens/cachelens/internal/fetcher"
)

// CFRuleResult is a suggested Cloudflare Cache Rule that would fix the detected issues.
type CFRuleResult struct {
	Condition string
	Actions   []CFAction
}

// CFAction is one "Then" clause in a Cloudflare Cache Rule.
type CFAction struct {
	Setting string
	Value   string
}

// GenerateCFRule builds a Cloudflare Cache Rule suggestion based on the diagnosis.
// Returns nil when there are no actionable issues or no clear fix.
func GenerateCFRule(rawURL string, hop fetcher.HopResult, cc fetcher.CacheControlDirectives, reasons []Reason) *CFRuleResult {
	// Only generate a rule if there are actual problems to fix.
	hasBlocker := false
	for _, r := range reasons {
		if r.Severity == "error" || r.Severity == "warning" {
			hasBlocker = true
			break
		}
	}
	if !hasBlocker {
		return nil
	}

	u, err := url.Parse(rawURL)
	if err != nil || u.Path == "" || u.Path == "/" {
		return nil
	}

	// Choose a reasonable TTL: prefer whatever was set, fall back to 300s.
	ttl := 300
	if cc.SMaxAge != nil && *cc.SMaxAge > 0 {
		ttl = *cc.SMaxAge
	} else if cc.MaxAge != nil && *cc.MaxAge > 0 {
		ttl = *cc.MaxAge
	}

	rule := &CFRuleResult{
		Condition: fmt.Sprintf("URL path contains %s", u.Path),
	}

	// If the response is blocked from caching by Cache-Control directives,
	// override it at the CDN edge.
	if cc.Private || cc.NoStore || cc.NoCache || (cc.MaxAge != nil && *cc.MaxAge == 0) {
		rule.Actions = append(rule.Actions, CFAction{
			Setting: "Cache eligibility",
			Value:   "Override → Eligible for cache (Cache Everything)",
		})
		rule.Actions = append(rule.Actions, CFAction{
			Setting: "Edge TTL",
			Value:   fmt.Sprintf("Override → %d seconds", ttl),
		})
	}

	// If s-maxage is absent but caching is otherwise allowed, add an edge TTL.
	if cc.SMaxAge == nil && !cc.Private && !cc.NoStore {
		rule.Actions = append(rule.Actions, CFAction{
			Setting: "Edge TTL",
			Value:   fmt.Sprintf("Override → %d seconds", ttl),
		})
	}

	// Bypass cache for requests carrying a specific session cookie so
	// authenticated users still get fresh responses.
	if setCookie := hop.Headers.Get("Set-Cookie"); setCookie != "" {
		cookieName := extractCookieName(setCookie)
		if cookieName != "" {
			rule.Actions = append(rule.Actions, CFAction{
				Setting: "Bypass Cache on Cookie",
				Value:   cookieName,
			})
		}
	}

	if len(rule.Actions) == 0 {
		return nil
	}
	return rule
}
