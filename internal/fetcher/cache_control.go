package fetcher

import (
	"strconv"
	"strings"
)

// CacheControlDirectives is a parsed representation of a Cache-Control header.
type CacheControlDirectives struct {
	Public         bool
	Private        bool
	NoStore        bool
	NoCache        bool
	MaxAge         *int // nil if absent
	SMaxAge        *int // nil if absent; CDNs prefer this over MaxAge
	MustRevalidate bool
}

// ParseCacheControl parses a raw Cache-Control header value into structured directives.
func ParseCacheControl(header string) CacheControlDirectives {
	d := CacheControlDirectives{}
	if header == "" {
		return d
	}

	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		lower := strings.ToLower(part)

		switch {
		case lower == "public":
			d.Public = true
		case lower == "private":
			d.Private = true
		case lower == "no-store":
			d.NoStore = true
		case lower == "no-cache":
			d.NoCache = true
		case lower == "must-revalidate":
			d.MustRevalidate = true
		case strings.HasPrefix(lower, "max-age="):
			if v, err := strconv.Atoi(strings.TrimPrefix(lower, "max-age=")); err == nil {
				d.MaxAge = &v
			}
		case strings.HasPrefix(lower, "s-maxage="):
			if v, err := strconv.Atoi(strings.TrimPrefix(lower, "s-maxage=")); err == nil {
				d.SMaxAge = &v
			}
		}
	}
	return d
}
