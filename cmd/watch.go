package cmd

import (
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/spf13/cobra"

	"github.com/cachelens/cachelens/internal/detector"
	"github.com/cachelens/cachelens/internal/diagnosis"
	"github.com/cachelens/cachelens/internal/fetcher"
	"github.com/cachelens/cachelens/internal/output"
)

var intervalFlag string

var watchCmd = &cobra.Command{
	Use:   "watch <url>",
	Short: "Poll a URL repeatedly and show cache status over time",
	Long: `Polls a URL on a fixed interval and prints a compact cache status line each
time. Useful for watching a cache warm up after a deploy or a TTL expire.

Press Ctrl+C to stop.`,
	Args: cobra.ExactArgs(1),
	RunE: runWatch,
}

func init() {
	watchCmd.Flags().StringVar(&intervalFlag, "interval", "5s",
		"How often to poll the URL (e.g. 5s, 30s, 1m)")
	rootCmd.AddCommand(watchCmd)
}

func runWatch(cmd *cobra.Command, args []string) error {
	rawURL := args[0]

	interval, err := time.ParseDuration(intervalFlag)
	if err != nil {
		return fmt.Errorf("invalid interval %q: %w", intervalFlag, err)
	}

	fmt.Printf("Watching %s every %s — press Ctrl+C to stop\n\n", rawURL, interval)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	poll := func() {
		ts := time.Now().Format("15:04:05")
		fetchResult, err := fetcher.FetchWithRedirects(rawURL)
		if err != nil {
			fmt.Printf("[%s]  error: %v\n", ts, err)
			return
		}
		det := detector.Detect(fetchResult.FinalHop.Headers)
		result := diagnosis.Diagnose(fetchResult, det, nil)
		output.PrintWatch(result, ts)
	}

	poll() // fire immediately on start

	for {
		select {
		case <-ticker.C:
			poll()
		case <-sig:
			fmt.Println("\nStopped.")
			return nil
		}
	}
}
