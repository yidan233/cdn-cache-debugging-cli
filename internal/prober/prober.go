package prober

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/cachelens/cachelens/internal/detector"
	"github.com/cachelens/cachelens/internal/fetcher"
)

// RegionResult holds the cache status observed for one simulated region.
type RegionResult struct {
	Region string
	Status detector.CacheStatus
	Age    int
	Error  error
}

// Fetcher is the interface used to make HTTP requests, allowing mocking in tests.
type Fetcher interface {
	Fetch(ctx context.Context, rawURL string) (*fetcher.FetchResult, error)
}

type defaultFetcher struct{}

func (f *defaultFetcher) Fetch(ctx context.Context, rawURL string) (*fetcher.FetchResult, error) {
	return fetcher.FetchWithRedirectsContext(ctx, rawURL)
}

// ProbeRegions fires concurrent requests to simulate cache checks from multiple
// regions. It uses a buffered channel fan-out pattern so goroutines never block.
func ProbeRegions(rawURL string, regions []string) []RegionResult {
	return probeWithFetcher(&defaultFetcher{}, rawURL, regions)
}

func probeWithFetcher(f Fetcher, rawURL string, regions []string) []RegionResult {
	results := make(chan RegionResult, len(regions))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	for _, region := range regions {
		go func(r string) {
			results <- probeOneRegion(ctx, f, rawURL, r)
		}(region)
	}

	out := make([]RegionResult, 0, len(regions))
	for range regions {
		out = append(out, <-results)
	}
	return out
}

func probeOneRegion(ctx context.Context, f Fetcher, rawURL, region string) RegionResult {
	probeURL := addRegionParam(rawURL, region)

	result, err := f.Fetch(ctx, probeURL)
	if err != nil {
		return RegionResult{Region: region, Status: detector.StatusUNKNOWN, Error: err}
	}

	det := detector.Detect(result.FinalHop.Headers)
	age := 0
	if a := result.FinalHop.Headers.Get("Age"); a != "" {
		age, _ = strconv.Atoi(a)
	}

	return RegionResult{
		Region: region,
		Status: det.Status,
		Age:    age,
	}
}

// addRegionParam appends a cache-busting query parameter to simulate different
// cache keys per region. A real implementation would route through regional resolvers.
func addRegionParam(rawURL, region string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Sprintf("%s?_cachelens_region=%s", rawURL, region)
	}
	q := u.Query()
	q.Set("_cachelens_region", region)
	u.RawQuery = q.Encode()
	return u.String()
}
