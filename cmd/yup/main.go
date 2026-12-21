package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"runtime/debug"
	"strings"
	"time"
)

// Release builds set version via -ldflags. go install embeds the module version.
var version string

func init() {
	info, _ := debug.ReadBuildInfo()
	version = resolveVersion(version, info)
}

func resolveVersion(release string, info *debug.BuildInfo) string {
	if release != "" {
		return release
	}
	if info != nil && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return strings.TrimPrefix(info.Main.Version, "v")
	}
	return "0.1.0-dev"
}

type config struct {
	hosts                      []string
	api, family, username, key string
	logFile                    string
	level                      slog.Level
}

func (c config) networks() ([]string, error) {
	if len(c.hosts) == 0 || c.key == "" {
		return nil, fmt.Errorf("provide at least one host and a key via -key-file or YDNS_API_KEY")
	}
	switch c.api {
	case "v1":
		if c.username == "" || strings.Contains(c.username, ":") {
			return nil, fmt.Errorf("v1 requires a username without colons")
		}
	case "v2":
	default:
		return nil, fmt.Errorf("-api must be v1 or v2")
	}
	switch c.family {
	case "4":
		return []string{"tcp4"}, nil
	case "6":
		return []string{"tcp6"}, nil
	case "both":
		return []string{"tcp4", "tcp6"}, nil
	default:
		return nil, fmt.Errorf("-ip must be 4, 6 or both")
	}
}

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr, newClient))
}

func run(ctx context.Context, args []string, out, errOut io.Writer, clientFor func(string) *http.Client) int {
	c, err := loadConfig(ctx, args)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	networks, err := c.networks()
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	logs := logger{out: out, errors: errOut, level: c.level}
	var file *os.File
	if c.logFile != "" {
		file, err = os.OpenFile(c.logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			fmt.Fprintf(errOut, "open log file: %v\n", err)
			return 2
		}
		logs.out, logs.errors = file, file
	}
	failed := 0
	for _, host := range c.hosts {
		for _, network := range networks {
			logs.write(ctx, slog.LevelDebug, "%s IPv%s: sending %s update", host, network[3:], c.api)
			result, err := update(ctx, c, host, network, clientFor(network))
			if err != nil {
				logs.write(ctx, slog.LevelError, "%s IPv%s: %v", host, network[3:], err)
				failed++
				continue
			}
			logs.write(ctx, slog.LevelInfo, "%s IPv%s: %s", host, network[3:], result)
		}
	}
	total := len(c.hosts) * len(networks)
	if failed > 0 && failed < total {
		logs.write(ctx, slog.LevelWarn, "%d of %d updates failed", failed, total)
	}
	if file != nil {
		logs.err = errors.Join(logs.err, file.Close())
	}
	if logs.err != nil {
		fmt.Fprintf(errOut, "write log: %v\n", logs.err)
		return 1
	}
	if failed > 0 {
		return 1
	}
	return 0
}

type logger struct {
	out, errors io.Writer
	level       slog.Level
	err         error
}

func (l *logger) write(ctx context.Context, level slog.Level, format string, args ...any) {
	if level < l.level {
		return
	}
	w := l.out
	if level >= slog.LevelError {
		w = l.errors
	}
	if _, err := fmt.Fprintf(w, "%s %s %s\n", time.Now().UTC().Format(time.RFC3339), level, fmt.Sprintf(format, args...)); err != nil {
		l.err = errors.Join(l.err, err)
	}
}
