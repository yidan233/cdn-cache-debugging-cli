package cmd

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/cachelens/cachelens/internal/detector"
	"github.com/cachelens/cachelens/internal/diagnosis"
	"github.com/cachelens/cachelens/internal/fetcher"
	"github.com/cachelens/cachelens/internal/history"
	"github.com/cachelens/cachelens/internal/output"
	"github.com/cachelens/cachelens/internal/prober"
)

var regionsFlag string

var inspectCmd = &cobra.Command{
	Use:   "inspect <url>",
	Short: "Full cache diagnosis of a single URL",
	Long: `Fetches a URL, reads all cache-related headers, detects which CDN is serving
the response, and explains in plain English why the content is or is not cached.

With --regions, concurrent requests are fired to simulate different geographic
regions and compare cache status across them.`,
	Args: cobra.ExactArgs(1),
	RunE: runInspect,
}

func init() {
	inspectCmd.Flags().StringVar(&regionsFlag, "regions", "",
		"Comma-separated regions to probe concurrently (e.g. us-east,eu-west,ap-south)")
	rootCmd.AddCommand(inspectCmd)
}

func runInspect(cmd *cobra.Command, args []string) error {
	rawURL := args[0]

	fetchResult, err := fetcher.FetchWithRedirects(rawURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return err
	}

	det := detector.Detect(fetchResult.FinalHop.Headers)

	var regionResults []prober.RegionResult
	if regionsFlag != "" {
		regions := splitTrim(regionsFlag, ",")
		fmt.Fprintf(os.Stderr, "Probing %d region(s)...\n", len(regions))
		regionResults = prober.ProbeRegions(rawURL, regions)
	}

	result := diagnosis.Diagnose(fetchResult, det, regionResults)
	output.Print(result)

	// Persist to history silently — don't fail the command if it errors.
	_ = history.Save(history.Entry{
		URL:         rawURL,
		Timestamp:   time.Now(),
		CacheStatus: string(result.CacheStatus),
		Cacheable:   result.IsCacheable,
		Score:       result.Score.Total,
		Grade:       result.Score.Grade,
		CDN:         string(result.CDN),
	})

	return nil
}

func splitTrim(s, sep string) []string {
	parts := strings.Split(s, sep)
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}
