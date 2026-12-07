package release

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Files in the data directory.
const (
	// CacheFile keeps the last release lookup.
	CacheFile = "update-check.json"
	// ErrorFile holds one line, "vX.Y.Z reason", while an update has failed.
	// The plugin launcher writes it and the plugin's band reads it.
	ErrorFile = "update-error"
	// PendingFile marks a binary swap that has not finished.
	PendingFile = "update-pending"
	// LogFile collects the plugin launcher's background upgrade output.
	LogFile = "update.log"
)

// Interval is the least time between release lookups.
const Interval = 24 * time.Hour

type cached struct {
	CheckedAt time.Time `json:"checked_at"`
	Latest    string    `json:"latest,omitempty"`
}

func readCache(dir string) cached {
	var c cached
	raw, err := os.ReadFile(filepath.Join(dir, CacheFile))
	if err == nil {
		_ = json.Unmarshal(raw, &c)
	}
	if !stable(c.Latest) {
		c.Latest = ""
	}
	return c
}

// Cached returns the newest release the last lookups found, or "".
func Cached(dir string) string { return readCache(dir).Latest }

// Check looks up the newest release unless the last attempt is under a day
// old. The attempt is recorded before the request, so an offline machine or a
// restarting server still asks at most once a day. Failures are silent.
func Check(ctx context.Context, dir string, source Source, now time.Time) {
	c := readCache(dir)
	if age := now.Sub(c.CheckedAt); age >= 0 && age < Interval {
		return
	}
	c.CheckedAt = now.UTC()
	if writeCache(dir, c) != nil {
		return // without a record the interval cannot be kept
	}
	if latest, err := source.LatestVersion(ctx); err == nil {
		c.Latest = latest
		_ = writeCache(dir, c)
	}
}

func writeCache(dir string, c cached) error {
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return writeFile(dir, CacheFile, string(raw)+"\n")
}

func writeFile(dir, name, body string) error {
	file, err := os.CreateTemp(dir, "."+name+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.WriteString(body)
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(dir, name))
}

// RecordFailure keeps the one line that the band and Decide show.
func RecordFailure(dir, version, reason string) error {
	return writeFile(dir, ErrorFile, version+" "+strings.Join(strings.Fields(reason), " ")+"\n")
}

// Failure returns the release that failed to install and why.
func Failure(dir string) (version, reason string) {
	raw, err := os.ReadFile(filepath.Join(dir, ErrorFile))
	if err != nil {
		return "", ""
	}
	line, _, _ := strings.Cut(string(raw), "\n")
	version, reason, _ = strings.Cut(line, " ")
	if !stable(version) || reason == "" {
		return "", ""
	}
	return version, reason
}

// ClearFailure forgets a failed update.
func ClearFailure(dir string) { _ = os.Remove(filepath.Join(dir, ErrorFile)) }

// Notice is what a person should hear about releases.
type Notice struct {
	Current string `json:"current"`
	// Latest is set when a newer release than Current is known.
	Latest string `json:"latest,omitempty"`
	// Error says why installing Latest failed.
	Error   string `json:"error,omitempty"`
	Command string `json:"command,omitempty"`
}

// NoticeFor reads the data directory. A failed install is reported even with
// the release check off, because the user asked for that update.
func NoticeFor(dir, current, command string, check bool) Notice {
	n := Notice{Current: current}
	if version, reason := Failure(dir); Newer(version, current) {
		n.Latest, n.Error = version, reason
	}
	if latest := Cached(dir); check && Newer(latest, current) && (n.Latest == "" || Newer(latest, n.Latest)) {
		n.Latest, n.Error = latest, ""
	}
	if n.Latest != "" {
		n.Command = command
	}
	return n
}
