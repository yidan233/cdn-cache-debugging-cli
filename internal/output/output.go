package output

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/fatih/color"

	"github.com/cachelens/cachelens/internal/detector"
	"github.com/cachelens/cachelens/internal/diagnosis"
)

var (
	green  = color.New(color.FgGreen).SprintFunc()
	red    = color.New(color.FgRed).SprintFunc()
	yellow = color.New(color.FgYellow).SprintFunc()
	orange = color.New(color.FgHiYellow).SprintFunc()
	gray   = color.New(color.FgHiBlack).SprintFunc()
	bold   = color.New(color.Bold).SprintFunc()
	cyan   = color.New(color.FgCyan).SprintFunc()
)

// Print renders a full DiagnosisResult to stdout.
func Print(result diagnosis.DiagnosisResult) {
	fmt.Println()
	fmt.Printf("%-14s %s\n", bold("URL:"), result.URL)

	if len(result.Hops) > 0 {
		final := result.Hops[len(result.Hops)-1]
		fmt.Printf("%-14s %d\n", bold("Status:"), final.StatusCode)
	}

	cdnStr := string(result.CDN)
	if cdnStr == "" || cdnStr == string(detector.CDNUnknown) {
		cdnStr = gray("None detected")
	}
	fmt.Printf("%-14s %s\n", bold("CDN detected:"), cdnStr)

	// Cache headers
	fmt.Println()
	printHeader("Cache headers")
	if len(result.Hops) > 0 {
		printCacheHeaders(result.Hops[len(result.Hops)-1].Headers)
	}

	// Redirect chain
	fmt.Println()
	printHeader("Redirect chain")
	printed := 0
	for i, hop := range result.Hops {
		if hop.IsRedirect {
			printed++
			fmt.Printf("  %d. %s → %d\n", i+1, hop.URL, hop.StatusCode)
		}
	}
	if printed == 0 {
		fmt.Printf("  %s\n", gray("No redirects"))
	}

	// Regions
	if len(result.Regions) > 0 {
		fmt.Println()
		printHeader("Regions")
		for _, r := range result.Regions {
			statusStr := colorizeStatus(r.Status)
			extra := ""
			if r.Age > 0 {
				extra = fmt.Sprintf(" (Age: %ds)", r.Age)
			}
			if r.Error != nil {
				extra = fmt.Sprintf(" (%s)", red("error: "+r.Error.Error()))
			}
			fmt.Printf("  %-12s → %s%s\n", r.Region, statusStr, extra)
		}
	}

	// Verdict
	fmt.Println()
	if result.IsCacheable {
		fmt.Printf("%s %s\n", bold("Diagnosis:"), green("CACHEABLE"))
	} else {
		fmt.Printf("%s %s\n", bold("Diagnosis:"), red("NOT cacheable"))
	}

	if result.RemainingTTL != nil {
		ttl := *result.RemainingTTL
		switch {
		case ttl > 0:
			fmt.Printf("%s %ds remaining\n", bold("TTL:"), ttl)
		case ttl < 0:
			fmt.Printf("%s %s (%ds overdue)\n", bold("TTL:"), red("EXPIRED"), -ttl)
		default:
			fmt.Printf("%s %s\n", bold("TTL:"), yellow("0 — expires immediately"))
		}
	}

	// Cache score
	fmt.Println()
	printScore(result.Score)

	// Reasons
	if len(result.Reasons) > 0 {
		fmt.Println()
		printHeader("Reasons")
		for _, r := range result.Reasons {
			switch r.Severity {
			case "error":
				fmt.Printf("  %s %s\n", red("[!]"), r.Message)
			case "warning":
				fmt.Printf("  %s %s\n", yellow("[~]"), r.Message)
			default:
				fmt.Printf("  %s %s\n", gray("[i]"), r.Message)
			}
		}
	}

	// Suggestions
	if len(result.Suggestions) > 0 {
		fmt.Println()
		printHeader("Suggestions")
		for _, s := range result.Suggestions {
			fmt.Printf("  %s %s\n", cyan("→"), s)
		}
	}

	// Cloudflare Cache Rule
	if result.CFRule != nil {
		fmt.Println()
		printCFRule(result.CFRule)
	}

	fmt.Println()
}

// PrintWatch prints a single compact line for use in the watch command.
func PrintWatch(result diagnosis.DiagnosisResult, timestamp string) {
	statusStr := colorizeStatus(result.CacheStatus)
	ttlStr := gray("-")
	if result.RemainingTTL != nil {
		ttlStr = fmt.Sprintf("%ds", *result.RemainingTTL)
	}
	cacheableStr := green("yes")
	if !result.IsCacheable {
		cacheableStr = red("no")
	}
	scoreStr := fmt.Sprintf("%d/%s", result.Score.Total, result.Score.Grade)
	fmt.Printf("[%s]  status=%-14s ttl=%-10s score=%-8s cacheable=%s\n",
		timestamp, statusStr, ttlStr, scoreStr, cacheableStr)
}

// PrintCompare renders a side-by-side comparison of two DiagnosisResults.
func PrintCompare(r1, r2 diagnosis.DiagnosisResult, url1, url2 string) {
	sep := strings.Repeat("─", 80)
	fmt.Println()
	fmt.Printf("  %-22s  %-35s  %s\n", "", truncate(url1, 35), truncate(url2, 35))
	fmt.Println("  " + sep)

	row := func(label, v1, v2 string) {
		fmt.Printf("  %-22s  %-35s  %s\n", label, v1, v2)
	}

	row("CDN", string(r1.CDN), string(r2.CDN))

	row("Cache status",
		string(colorizeStatus(r1.CacheStatus)),
		string(colorizeStatus(r2.CacheStatus)))

	c1 := green("YES")
	if !r1.IsCacheable {
		c1 = red("NO")
	}
	c2 := green("YES")
	if !r2.IsCacheable {
		c2 = red("NO")
	}
	row("Cacheable", c1, c2)

	ttl1, ttl2 := gray("-"), gray("-")
	if r1.RemainingTTL != nil {
		ttl1 = fmt.Sprintf("%ds", *r1.RemainingTTL)
	}
	if r2.RemainingTTL != nil {
		ttl2 = fmt.Sprintf("%ds", *r2.RemainingTTL)
	}
	row("Remaining TTL", ttl1, ttl2)

	row("Score",
		fmt.Sprintf("%d/100  Grade: %s", r1.Score.Total, r1.Score.Grade),
		fmt.Sprintf("%d/100  Grade: %s", r2.Score.Total, r2.Score.Grade))
	row("Reasons", fmt.Sprintf("%d", len(r1.Reasons)), fmt.Sprintf("%d", len(r2.Reasons)))

	fmt.Println("  " + sep)

	// Print unique reasons per URL
	if len(r1.Reasons) > 0 {
		fmt.Printf("\n  Reasons for %s\n", truncate(url1, 60))
		for _, r := range r1.Reasons {
			printReason(r)
		}
	}
	if len(r2.Reasons) > 0 {
		fmt.Printf("\n  Reasons for %s\n", truncate(url2, 60))
		for _, r := range r2.Reasons {
			printReason(r)
		}
	}
	fmt.Println()
}

func printCacheHeaders(headers http.Header) {
	interesting := []string{
		"CF-Cache-Status", "X-Cache", "X-Vercel-Cache", "X-Served-By",
		"Cache-Control", "CDN-Cache-Control", "Surrogate-Control",
		"Set-Cookie", "Vary", "Age", "ETag", "Last-Modified",
		"Expires", "Pragma",
	}
	found := false
	for _, h := range interesting {
		if v := headers.Get(h); v != "" {
			fmt.Printf("  %-22s %s\n", h, v)
			found = true
		}
	}
	if !found {
		fmt.Printf("  %s\n", gray("No cache-related headers found"))
	}
}

func printHeader(title string) {
	fmt.Printf("%s\n", bold(title))
}

func printReason(r diagnosis.Reason) {
	switch r.Severity {
	case "error":
		fmt.Printf("    %s %s\n", red("[!]"), r.Message)
	case "warning":
		fmt.Printf("    %s %s\n", yellow("[~]"), r.Message)
	default:
		fmt.Printf("    %s %s\n", gray("[i]"), r.Message)
	}
}

func colorizeStatus(s detector.CacheStatus) string {
	switch s {
	case detector.StatusHIT:
		return green(string(s))
	case detector.StatusMISS:
		return red(string(s))
	case detector.StatusBYPASS, detector.StatusDYNAMIC:
		return orange(string(s))
	case detector.StatusEXPIRED, detector.StatusSTALE:
		return yellow(string(s))
	case detector.StatusREVALIDATED:
		return cyan(string(s))
	default:
		return gray(string(s))
	}
}

func printScore(s diagnosis.ScoreResult) {
	gradeColor := green
	switch s.Grade {
	case "C":
		gradeColor = yellow
	case "D", "F":
		gradeColor = red
	}

	printHeader(fmt.Sprintf("Cache score: %s/100  Grade: %s",
		bold(fmt.Sprintf("%d", s.Total)), gradeColor(s.Grade)))

	for _, f := range s.Factors {
		sign := "+"
		col := green
		if f.Delta < 0 {
			sign = "-"
			col = red
		}
		abs := f.Delta
		if abs < 0 {
			abs = -abs
		}
		fmt.Printf("  %s  %s\n", col(fmt.Sprintf("(%s%d)", sign, abs)), f.Description)
	}
}

func printCFRule(rule *diagnosis.CFRuleResult) {
	printHeader("Suggested Cloudflare Cache Rule")
	fmt.Printf("  %-26s %s\n", bold("If:"), rule.Condition)
	for i, action := range rule.Actions {
		label := "Then:"
		if i > 0 {
			label = ""
		}
		fmt.Printf("  %-26s %-28s → %s\n", bold(label), action.Setting, action.Value)
	}
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}
