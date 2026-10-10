package main

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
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

// newLogger returns the logger VEIN_LOG_FORMAT asks for, writing to w: text
// lines when it is unset or "text", for a terminal, and one JSON object per
// line when it is "json", for a log collector. It returns an error for any
// other value.
func newLogger(getenv func(string) string, w io.Writer) (*slog.Logger, error) {
	switch strings.TrimSpace(getenv("VEIN_LOG_FORMAT")) {
	case "", "text":
		return slog.New(slog.NewTextHandler(w, nil)), nil
	case "json":
		return slog.New(slog.NewJSONHandler(w, nil)), nil
	}
	return nil, errors.New(`VEIN_LOG_FORMAT must be "text" or "json"`)
}

// jsonLogs reports whether VEIN_LOG_FORMAT asks for JSON logs, as newLogger
// reads it.
func jsonLogs(getenv func(string) string) bool {
	return strings.TrimSpace(getenv("VEIN_LOG_FORMAT")) == "json"
}
