package history

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Entry is one saved inspection result persisted to ~/.cachelens/history.json.
type Entry struct {
	URL         string    `json:"url"`
	Timestamp   time.Time `json:"timestamp"`
	CacheStatus string    `json:"cache_status"`
	Cacheable   bool      `json:"cacheable"`
	Score       int       `json:"score"`
	Grade       string    `json:"grade"`
	CDN         string    `json:"cdn"`
}

// Save appends one entry to the history file, creating it if necessary.
func Save(e Entry) error {
	path, err := filePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("creating history dir: %w", err)
	}

	entries, _ := loadAll(path) // best-effort; empty slice on first run
	entries = append(entries, e)

	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return fmt.Errorf("serialising history: %w", err)
	}
	return os.WriteFile(path, data, 0o644)
}

// ForURL returns all history entries for a specific URL, oldest first.
func ForURL(rawURL string) ([]Entry, error) {
	path, err := filePath()
	if err != nil {
		return nil, err
	}
	all, err := loadAll(path)
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, e := range all {
		if e.URL == rawURL {
			out = append(out, e)
		}
	}
	return out, nil
}

// All returns every saved entry across all URLs.
func All() ([]Entry, error) {
	path, err := filePath()
	if err != nil {
		return nil, err
	}
	return loadAll(path)
}

func loadAll(path string) ([]Entry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading history: %w", err)
	}
	var entries []Entry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("parsing history: %w", err)
	}
	return entries, nil
}

func filePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("finding home dir: %w", err)
	}
	return filepath.Join(home, ".cachelens", "history.json"), nil
}
