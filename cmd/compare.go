package cmd

import (
	"fmt"
	"os"
	"sync"

	"github.com/spf13/cobra"

	"github.com/cachelens/cachelens/internal/detector"
	"github.com/cachelens/cachelens/internal/diagnosis"
	"github.com/cachelens/cachelens/internal/fetcher"
	"github.com/cachelens/cachelens/internal/output"
	"github.com/cachelens/cachelens/internal/prober"
)

var compareCmd = &cobra.Command{
	Use:   "compare <url1> <url2>",
	Short: "Compare cache headers between two URLs side by side",
	Long: `Fetches two URLs concurrently and displays a side-by-side comparison of their
CDN detection, cache status, TTL, and cacheability diagnosis. Useful for
diffing a cached vs. uncached variant of the same resource.`,
	Args: cobra.ExactArgs(2),
	RunE: runCompare,
}

func init() {
	rootCmd.AddCommand(compareCmd)
}

func runCompare(cmd *cobra.Command, args []string) error {
	url1, url2 := args[0], args[1]

	type fetchOutcome struct {
		result diagnosis.DiagnosisResult
		err    error
	}

	ch1 := make(chan fetchOutcome, 1)
	ch2 := make(chan fetchOutcome, 1)

	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		r, err := diagnoseURL(url1)
		ch1 <- fetchOutcome{r, err}
	}()
	go func() {
		defer wg.Done()
		r, err := diagnoseURL(url2)
		ch2 <- fetchOutcome{r, err}
	}()

	wg.Wait()

	o1 := <-ch1
	o2 := <-ch2

	if o1.err != nil {
		fmt.Fprintf(os.Stderr, "error fetching %s: %v\n", url1, o1.err)
		return o1.err
	}
	if o2.err != nil {
		fmt.Fprintf(os.Stderr, "error fetching %s: %v\n", url2, o2.err)
		return o2.err
	}

	output.PrintCompare(o1.result, o2.result, url1, url2)
	return nil
}

func diagnoseURL(rawURL string) (diagnosis.DiagnosisResult, error) {
	fetchResult, err := fetcher.FetchWithRedirects(rawURL)
	if err != nil {
		return diagnosis.DiagnosisResult{}, err
	}
	det := detector.Detect(fetchResult.FinalHop.Headers)
	return diagnosis.Diagnose(fetchResult, det, []prober.RegionResult{}), nil
}
