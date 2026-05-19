package detector

import (
	"net/http"
	"strings"
)

// CDNProvider identifies which CDN (if any) is serving the response.
type CDNProvider string

const (
	CDNCloudflare CDNProvider = "Cloudflare"
	CDNCloudFront CDNProvider = "AWS CloudFront"
	CDNFastly     CDNProvider = "Fastly"
	CDNAkamai     CDNProvider = "Akamai"
	CDNVercel     CDNProvider = "Vercel"
	CDNUnknown    CDNProvider = "Unknown"
	CDNNone       CDNProvider = ""
)

// CacheStatus is a normalized cache hit/miss status across all CDN providers.
type CacheStatus string

const (
	StatusHIT         CacheStatus = "HIT"
	StatusMISS        CacheStatus = "MISS"
	StatusBYPASS      CacheStatus = "BYPASS"
	StatusEXPIRED     CacheStatus = "EXPIRED"
	StatusSTALE       CacheStatus = "STALE"
	StatusREVALIDATED CacheStatus = "REVALIDATED"
	StatusDYNAMIC     CacheStatus = "DYNAMIC"
	StatusUNKNOWN     CacheStatus = "UNKNOWN"
)

// DetectionResult holds which CDN was found and its normalized cache status.
type DetectionResult struct {
	CDN    CDNProvider
	Status CacheStatus
	Raw    string // raw CDN-specific status value before normalization
}

// Detect inspects response headers and identifies the CDN and cache status.
func Detect(headers http.Header) DetectionResult {
	server := headers.Get("Server")
	via := headers.Get("Via")

	switch {
	case strings.Contains(strings.ToLower(server), "cloudflare"):
		raw := headers.Get("CF-Cache-Status")
		return DetectionResult{
			CDN:    CDNCloudflare,
			Status: normalizeCloudflare(raw),
			Raw:    raw,
		}

	case strings.Contains(via, "CloudFront"):
		raw := headers.Get("X-Cache")
		return DetectionResult{
			CDN:    CDNCloudFront,
			Status: normalizeCloudFront(raw),
			Raw:    raw,
		}

	case headers.Get("X-Served-By") != "":
		raw := headers.Get("X-Cache")
		return DetectionResult{
			CDN:    CDNFastly,
			Status: normalizeFastly(raw),
			Raw:    raw,
		}

	case headers.Get("X-Check-Cacheable") != "":
		raw := headers.Get("X-Cache-Remote")
		return DetectionResult{
			CDN:    CDNAkamai,
			Status: normalizeSimple(raw),
			Raw:    raw,
		}

	case headers.Get("X-Vercel-Cache") != "":
		raw := headers.Get("X-Vercel-Cache")
		return DetectionResult{
			CDN:    CDNVercel,
			Status: normalizeSimple(raw),
			Raw:    raw,
		}

	default:
		// Fallback: a non-zero Age header strongly implies an upstream cache hit.
		age := headers.Get("Age")
		if age != "" && age != "0" {
			return DetectionResult{CDN: CDNUnknown, Status: StatusHIT, Raw: age}
		}
		return DetectionResult{CDN: CDNUnknown, Status: StatusUNKNOWN, Raw: ""}
	}
}

func normalizeCloudflare(raw string) CacheStatus {
	switch strings.ToUpper(raw) {
	case "HIT":
		return StatusHIT
	case "MISS":
		return StatusMISS
	case "BYPASS":
		return StatusBYPASS
	case "EXPIRED":
		return StatusEXPIRED
	case "STALE":
		return StatusSTALE
	case "REVALIDATED":
		return StatusREVALIDATED
	case "DYNAMIC":
		return StatusDYNAMIC
	default:
		return StatusUNKNOWN
	}
}

func normalizeCloudFront(raw string) CacheStatus {
	lower := strings.ToLower(raw)
	if strings.Contains(lower, "hit") {
		return StatusHIT
	}
	if strings.Contains(lower, "miss") {
		return StatusMISS
	}
	return StatusUNKNOWN
}

func normalizeFastly(raw string) CacheStatus {
	switch strings.ToUpper(raw) {
	case "HIT":
		return StatusHIT
	case "MISS":
		return StatusMISS
	default:
		return StatusUNKNOWN
	}
}

func normalizeSimple(raw string) CacheStatus {
	switch strings.ToUpper(raw) {
	case "HIT":
		return StatusHIT
	case "MISS":
		return StatusMISS
	case "BYPASS":
		return StatusBYPASS
	default:
		return StatusUNKNOWN
	}
}
