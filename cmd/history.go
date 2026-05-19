package cmd

import (
	"fmt"
	"os"

	"github.com/fatih/color"
	"github.com/spf13/cobra"

	"github.com/cachelens/cachelens/internal/history"
)

var historyCmd = &cobra.Command{
	Use:   "history <url>",
	Short: "Show past inspection results for a URL",
	Long: `Displays the cached inspection history for a URL saved by previous
'cachelens inspect' runs. Results are stored in ~/.cachelens/history.json.`,
	Args: cobra.ExactArgs(1),
	RunE: runHistory,
}

func init() {
	rootCmd.AddCommand(historyCmd)
}

func runHistory(cmd *cobra.Command, args []string) error {
	rawURL := args[0]

	entries, err := history.ForURL(rawURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error reading history: %v\n", err)
		return err
	}

	if len(entries) == 0 {
		fmt.Printf("No history found for %s\n", rawURL)
		fmt.Println("Run 'cachelens inspect <url>' to start recording.")
		return nil
	}

	bold := color.New(color.Bold).SprintFunc()
	green := color.New(color.FgGreen).SprintFunc()
	red := color.New(color.FgRed).SprintFunc()
	yellow := color.New(color.FgYellow).SprintFunc()
	gray := color.New(color.FgHiBlack).SprintFunc()

	fmt.Println()
	fmt.Printf("%s\n", bold(rawURL))
	fmt.Printf("%-12s  %-12s  %-10s  %-10s  %s\n",
		bold("Date"), bold("Status"), bold("Score"), bold("Grade"), bold("CDN"))
	fmt.Println(gray("─────────────────────────────────────────────────────"))

	for _, e := range entries {
		date := e.Timestamp.Format("2006-01-02")
		scoreStr := fmt.Sprintf("%d/100", e.Score)

		statusStr := e.CacheStatus
		switch e.CacheStatus {
		case "HIT":
			statusStr = green(e.CacheStatus)
		case "MISS":
			statusStr = red(e.CacheStatus)
		case "DYNAMIC", "BYPASS":
			statusStr = yellow(e.CacheStatus)
		default:
			statusStr = gray(e.CacheStatus)
		}

		gradeStr := e.Grade
		switch e.Grade {
		case "A":
			gradeStr = green(e.Grade)
		case "B":
			gradeStr = green(e.Grade)
		case "C":
			gradeStr = yellow(e.Grade)
		case "D", "F":
			gradeStr = red(e.Grade)
		}

		fmt.Printf("%-12s  %-21s  %-10s  %-19s  %s\n",
			date, statusStr, scoreStr, gradeStr, e.CDN)
	}
	fmt.Println()
	return nil
}
