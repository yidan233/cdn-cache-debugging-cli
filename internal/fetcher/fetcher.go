package fetcher

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

const maxHops = 10

// HopResult holds the response data for one HTTP hop (including redirect hops).
type HopResult struct {
	URL        string
	StatusCode int
	Headers    http.Header
	IsRedirect bool
}

// FetchResult holds all hops encountered while fetching a URL.
type FetchResult struct {
	Hops     []HopResult
	FinalHop HopResult
}

// FetchWithRedirects fetches a URL, following redirects manually so every hop's
// headers are captured (not just the final destination's).
func FetchWithRedirects(rawURL string) (*FetchResult, error) {
	return FetchWithRedirectsContext(context.Background(), rawURL)
}

// FetchWithRedirectsContext is the context-aware variant of FetchWithRedirects.
func FetchWithRedirectsContext(ctx context.Context, rawURL string) (*FetchResult, error) {
	client := &http.Client{
		Timeout: 15 * time.Second,
		// Return 3xx responses instead of following them automatically.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	result := &FetchResult{}
	currentURL := rawURL

	for i := 0; i < maxHops; i++ {
		req, err := http.NewRequestWithContext(ctx, "GET", currentURL, nil)
		if err != nil {
			return nil, fmt.Errorf("building request for %s: %w", currentURL, err)
		}
		req.Header.Set("User-Agent", "cachelens/1.0")
		req.Header.Set("Accept", "*/*")

		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("fetching %s: %w", currentURL, err)
		}
		resp.Body.Close()

		hop := HopResult{
			URL:        currentURL,
			StatusCode: resp.StatusCode,
			Headers:    resp.Header.Clone(),
			IsRedirect: isRedirectStatus(resp.StatusCode),
		}
		result.Hops = append(result.Hops, hop)

		if !hop.IsRedirect {
			result.FinalHop = hop
			return result, nil
		}

		loc := resp.Header.Get("Location")
		if loc == "" {
			result.FinalHop = hop
			return result, nil
		}

		base, err := url.Parse(currentURL)
		if err != nil {
			return nil, fmt.Errorf("parsing current URL %s: %w", currentURL, err)
		}
		rel, err := url.Parse(loc)
		if err != nil {
			return nil, fmt.Errorf("parsing redirect location %s: %w", loc, err)
		}
		currentURL = base.ResolveReference(rel).String()
	}

	return nil, fmt.Errorf("too many redirects (max %d)", maxHops)
}

func isRedirectStatus(code int) bool {
	return code == 301 || code == 302 || code == 303 || code == 307 || code == 308
}
