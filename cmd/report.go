package cmd

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/fatih/color"
	"github.com/spf13/cobra"

	"github.com/cachelens/cachelens/internal/detector"
	"github.com/cachelens/cachelens/internal/diagnosis"
	"github.com/cachelens/cachelens/internal/fetcher"
	"github.com/cachelens/cachelens/internal/history"
)

var (
	reportConcurrency int
	reportJSON        bool
)

var reportCmd = &cobra.Command{
	Use:   "report <file>",
	Short: "Audit every URL in a file and print a summary table",
	Long: `Reads URLs from a plain-text file (one per line, # lines are ignored) and
runs a cache diagnosis on each one concurrently using goroutines. Prints a
compact table showing status, score, and the primary issues found.`,
	Args: cobra.ExactArgs(1),
	RunE: runReport,
}

func init() {
	reportCmd.Flags().IntVar(&reportConcurrency, "concurrency", 10,
		"Maximum number of URLs to fetch at the same time")
	reportCmd.Flags().BoolVar(&reportJSON, "json", false,
		"Output raw JSON instead of a table")
	rootCmd.AddCommand(reportCmd)
}

type reportEntry struct {
	URL    string
	Result diagnosis.DiagnosisResult
	Err    error
}

func runReport(cmd *cobra.Command, args []string) error {
	urls, err := readURLsFile(args[0])
	if err != nil {
		return fmt.Errorf("reading file: %w", err)
	}
	if len(urls) == 0 {
		fmt.Fprintln(os.Stderr, "no URLs found in file")
		return nil
	}

	fmt.Fprintf(os.Stderr, "Scanning %d URL(s) with %d concurrent workers...\n\n",
		len(urls), minInt(reportConcurrency, len(urls)))

	results := make([]reportEntry, len(urls))
	sem := make(chan struct{}, reportConcurrency)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	for i, u := range urls {
		wg.Add(1)
		go func(idx int, rawURL string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			fetchResult, err := fetcher.FetchWithRedirectsContext(ctx, rawURL)
			if err != nil {
				results[idx] = reportEntry{URL: rawURL, Err: err}
				return
			}
			det := detector.Detect(fetchResult.FinalHop.Headers)
			r := diagnosis.Diagnose(fetchResult, det, nil)
			results[idx] = reportEntry{URL: rawURL, Result: r}

			// Save to history silently.
			_ = history.Save(history.Entry{
				URL:         rawURL,
				Timestamp:   time.Now(),
				CacheStatus: string(r.CacheStatus),
				Cacheable:   r.IsCacheable,
				Score:       r.Score.Total,
				Grade:       r.Score.Grade,
				CDN:         string(r.CDN),
			})
		}(i, u)
	}
	wg.Wait()

	printReportTable(results)
	return nil
}

func printReportTable(results []reportEntry) {
	green := color.New(color.FgGreen).SprintFunc()
	red := color.New(color.FgRed).SprintFunc()
	yellow := color.New(color.FgYellow).SprintFunc()
	gray := color.New(color.FgHiBlack).SprintFunc()
	bold := color.New(color.Bold).SprintFunc()

	const urlWidth = 45
	fmt.Printf("%-*s  %-10s  %-8s  %s\n", urlWidth, bold("URL"), bold("STATUS"), bold("SCORE"), bold("ISSUES"))
	fmt.Println(gray(strings.Repeat("─", urlWidth+50)))

	cacheable, notCacheable, totalScore := 0, 0, 0
	for _, e := range results {
		urlStr := truncateStr(e.URL, urlWidth)

		if e.Err != nil {
			fmt.Printf("%-*s  %-10s  %-8s  %s\n",
				urlWidth, urlStr, gray("ERROR"), gray("-"), red(e.Err.Error()))
			notCacheable++
			continue
		}

		r := e.Result
		statusRaw := string(r.CacheStatus)
		statusColored := colorStatus(statusRaw, green, red, yellow, gray)
		// Pad based on raw (uncolored) length so columns stay aligned.
		statusPadded := statusColored + strings.Repeat(" ", max(0, 10-len(statusRaw)))
		scoreStr := fmt.Sprintf("%d/%s", r.Score.Total, r.Score.Grade)

		issues := summariseIssues(r)

		check := green("✓")
		if !r.IsCacheable {
			check = red("✗")
			notCacheable++
		} else {
			cacheable++
		}
		totalScore += r.Score.Total

		fmt.Printf("%-*s  %s  %-8s  %s  %s\n",
			urlWidth, urlStr, statusPadded, scoreStr, check, gray(issues))
	}

	fmt.Println(gray(strings.Repeat("─", urlWidth+50)))

	avg := 0
	if len(results) > 0 {
		avg = totalScore / len(results)
	}
	fmt.Printf("\n%d URLs  │  %s cacheable  │  %s not cacheable  │  avg score: %d\n",
		len(results), green(fmt.Sprintf("%d", cacheable)), red(fmt.Sprintf("%d", notCacheable)), avg)
	fmt.Println()
}

func summariseIssues(r diagnosis.DiagnosisResult) string {
	var parts []string
	for _, reason := range r.Reasons {
		if reason.Severity == "error" {
			// Extract a short label from the message.
			msg := reason.Message
			if len(msg) > 35 {
				msg = msg[:35] + "…"
			}
			parts = append(parts, msg)
			if len(parts) >= 2 {
				break
			}
		}
	}
	return strings.Join(parts, ", ")
}

func colorStatus(s string, green, red, yellow, gray func(...interface{}) string) string {
	switch s {
	case "HIT":
		return green(s)
	case "MISS":
		return red(s)
	case "DYNAMIC", "BYPASS":
		return yellow(s)
	default:
		return gray(s)
	}
}

func readURLsFile(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var urls []string
	sc := bufio.NewScanner(f)
	first := true
	for sc.Scan() {
		line := sc.Text()
		if first {
			// Strip UTF-8 BOM that PowerShell / some editors prepend.
			line = strings.TrimPrefix(line, "\xef\xbb\xbf")
			first = false
		}
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		urls = append(urls, line)
	}
	return urls, sc.Err()
}

func truncateStr(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
