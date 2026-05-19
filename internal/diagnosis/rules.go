package diagnosis

import (
	"fmt"
	"strings"

	"github.com/cachelens/cachelens/internal/detector"
	"github.com/cachelens/cachelens/internal/fetcher"
)

func runRules(hops []fetcher.HopResult, finalHop fetcher.HopResult, cc fetcher.CacheControlDirectives, det detector.DetectionResult) []Reason {
	var reasons []Reason

	if cc.Private {
		reasons = append(reasons, Reason{
			Severity: "error",
			Message:  "Cache-Control is private — CDNs will not cache this",
		})
	}

	if cc.NoStore {
		reasons = append(reasons, Reason{
			Severity: "error",
			Message:  "Cache-Control: no-store — response must never be cached",
		})
	}

	if cc.NoCache {
		reasons = append(reasons, Reason{
			Severity: "warning",
			Message:  "Cache-Control: no-cache — CDN must revalidate on every request",
		})
	}

	// max-age=0 is only meaningful as a standalone blocking directive when it
	// isn't already blocked by private/no-store.
	if cc.MaxAge != nil && *cc.MaxAge == 0 && !cc.NoStore && !cc.Private {
		reasons = append(reasons, Reason{
			Severity: "error",
			Message:  "max-age=0 — content expires immediately",
		})
	}

	if cc.SMaxAge == nil && !cc.Private && !cc.NoStore {
		reasons = append(reasons, Reason{
			Severity: "warning",
			Message:  "s-maxage not set — CDNs fall back to max-age or heuristic caching",
		})
	}

	if setCookie := finalHop.Headers.Get("Set-Cookie"); setCookie != "" {
		cookieName := extractCookieName(setCookie)
		msg := "Response sets a cookie"
		if cookieName != "" {
			msg = fmt.Sprintf("Response sets a cookie (%s)", cookieName)
		}
		if det.CDN == detector.CDNCloudflare {
			msg += " — Cloudflare bypasses cache"
		} else {
			msg += " — many CDNs will not cache responses with Set-Cookie"
		}
		reasons = append(reasons, Reason{Severity: "error", Message: msg})
	}

	vary := finalHop.Headers.Get("Vary")
	if strings.Contains(vary, "Authorization") {
		reasons = append(reasons, Reason{
			Severity: "error",
			Message:  "Vary: Authorization — fragments cache per user, effectively uncacheable",
		})
	}
	if vary == "*" {
		reasons = append(reasons, Reason{
			Severity: "error",
			Message:  "Vary: * — response is uncacheable per HTTP spec",
		})
	}

	redirectCount := 0
	for _, h := range hops {
		if h.IsRedirect {
			redirectCount++
		}
	}
	if redirectCount > 0 {
		reasons = append(reasons, Reason{
			Severity: "info",
			Message:  fmt.Sprintf("Response passes through %d redirect(s) before the final URL", redirectCount),
		})
	}

	if det.CDN == detector.CDNCloudflare && det.Status == detector.StatusDYNAMIC {
		contentType := finalHop.Headers.Get("Content-Type")
		if strings.Contains(contentType, "application/json") {
			reasons = append(reasons, Reason{
				Severity: "warning",
				Message:  "Cloudflare DYNAMIC on a JSON route — needs an explicit CDN Cache Rule to enable caching",
			})
		} else {
			reasons = append(reasons, Reason{
				Severity: "warning",
				Message:  "Cloudflare CF-Cache-Status is DYNAMIC — this response is not being cached by Cloudflare",
			})
		}
	}

	if len(reasons) == 0 && (det.Status == detector.StatusUNKNOWN || det.Status == "") {
		reasons = append(reasons, Reason{
			Severity: "info",
			Message:  "No CDN cache headers found — cannot determine cacheability definitively",
		})
	}

	return reasons
}

func generateSuggestions(reasons []Reason, cdn detector.CDNProvider) []string {
	var suggestions []string
	for _, r := range reasons {
		msg := r.Message
		switch {
		case strings.Contains(msg, "private"):
			suggestions = append(suggestions, "Use Cache-Control: public, s-maxage=300 if the response is safe to share across users")
		case strings.Contains(msg, "Set-Cookie"):
			suggestions = append(suggestions, "Remove Set-Cookie from cacheable responses or move authentication to a separate endpoint")
		case strings.Contains(msg, "Vary: Authorization"):
			suggestions = append(suggestions, "Separate public and authenticated endpoints so the public one can be cached freely")
		case strings.Contains(msg, "no-store"):
			suggestions = append(suggestions, "Remove Cache-Control: no-store if this response can be safely cached")
		case strings.Contains(msg, "s-maxage not set"):
			suggestions = append(suggestions, "Add s-maxage to explicitly control CDN TTL, e.g. Cache-Control: public, s-maxage=300, max-age=60")
		case strings.Contains(msg, "DYNAMIC") && cdn == detector.CDNCloudflare:
			suggestions = append(suggestions, "Add a Cloudflare Cache Rule to override caching for this path")
		case strings.Contains(msg, "max-age=0"):
			suggestions = append(suggestions, "Increase max-age to a positive value, e.g. Cache-Control: public, s-maxage=300")
		case strings.Contains(msg, "no-cache"):
			suggestions = append(suggestions, "Replace no-cache with a proper s-maxage if the content does not change on every request")
		case strings.Contains(msg, "Vary: *"):
			suggestions = append(suggestions, "Replace Vary: * with specific header names or remove the Vary header if content is not header-dependent")
		}
	}
	return dedup(suggestions)
}

func extractCookieName(setCookie string) string {
	parts := strings.SplitN(setCookie, "=", 2)
	if len(parts) > 0 {
		return strings.TrimSpace(parts[0])
	}
	return ""
}

func dedup(s []string) []string {
	seen := make(map[string]bool, len(s))
	out := make([]string, 0, len(s))
	for _, v := range s {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}
