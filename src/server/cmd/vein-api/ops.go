package main

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"github.com/ChanatpakornS/Vein/src/server/internal/logging"
)

// version is the build's version, set when a release is built with
// -ldflags "-X main.version=<version>" (src/deploy/build-release.sh); a
// build without it, such as go run, is "dev".
var version = "dev"

// printVersion writes the build's version to w, as vein-api version does.
func printVersion(w io.Writer) error {
	_, err := fmt.Fprintf(w, "vein-api %s\n", version)
	return err
}

// newLogger returns the logger the settings ask for, writing to w:
// VEIN_LOG_FORMAT picks text lines when it is unset or "text", for a
// terminal, or one JSON object per line when it is "json", for a log
// collector; VEIN_LOG_LEVEL the least level logged, "debug", "info" (when
// unset), "warn" or "error"; and VEIN_LOG_REDACT_KEYS, a comma-separated
// list, keys logged as redacted on top of logging.DefaultRedactKeys. It
// returns an error for any other format or level.
func newLogger(getenv func(string) string, w io.Writer) (*slog.Logger, error) {
	format := strings.TrimSpace(getenv("VEIN_LOG_FORMAT"))
	if format != "" && format != "text" && format != "json" {
		return nil, errors.New(`VEIN_LOG_FORMAT must be "text" or "json"`)
	}
	level, err := logging.ParseLevel(getenv("VEIN_LOG_LEVEL"))
	if err != nil {
		return nil, fmt.Errorf("VEIN_LOG_LEVEL: %w", err)
	}
	return logging.New(w, logging.Options{
		Format:     format,
		Level:      level,
		RedactKeys: logging.SplitKeys(getenv("VEIN_LOG_REDACT_KEYS")),
	})
}

// jsonLogs reports whether VEIN_LOG_FORMAT asks for JSON logs, as newLogger
// reads it.
func jsonLogs(getenv func(string) string) bool {
	return strings.TrimSpace(getenv("VEIN_LOG_FORMAT")) == "json"
}
