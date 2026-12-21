package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

func loadConfig(ctx context.Context, args []string) (config, error) {
	var c config
	flags := flag.NewFlagSet("yup", flag.ContinueOnError)
	path := flags.String("config", "", "path to a name=value config file")
	keyFile := flags.String("key-file", "", "path to API key file (otherwise YDNS_API_KEY)")
	flags.Func("host", "YDNS hostname(s), repeatable or comma-separated (otherwise YDNS_HOST)", c.addHosts)
	flags.StringVar(&c.logFile, "log-file", "", "append all messages to this file")
	level := flags.String("log-level", "info", "debug, info, warn or error")
	flags.StringVar(&c.username, "username", "", "v1 username (otherwise YDNS_USERNAME)")
	flags.StringVar(&c.api, "api", "v2", "v1 or v2")
	flags.StringVar(&c.family, "ip", "4", "address family: 4, 6 or both")
	showVersion := flags.Bool("version", false, "print version and exit")
	if err := flags.Parse(args); err != nil {
		return config{}, err
	}
	if *showVersion {
		fmt.Println(version)
		return config{}, flag.ErrHelp
	}
	if flags.NArg() != 0 {
		return config{}, fmt.Errorf("unexpected positional argument")
	}
	if err := ctx.Err(); err != nil {
		return config{}, err
	}
	explicit := make(map[string]bool)
	flags.Visit(func(f *flag.Flag) { explicit[f.Name] = true })
	if explicit["config"] {
		if err := applyFile(ctx, *path, flags, explicit); err != nil {
			return config{}, err
		}
	}
	if hosts := os.Getenv("YDNS_HOST"); len(c.hosts) == 0 && hosts != "" {
		if err := c.addHosts(hosts); err != nil {
			return config{}, fmt.Errorf("YDNS_HOST: %w", err)
		}
	}
	switch strings.ToLower(*level) {
	case "debug":
		c.level = slog.LevelDebug
	case "info":
		c.level = slog.LevelInfo
	case "warn":
		c.level = slog.LevelWarn
	case "error":
		c.level = slog.LevelError
	default:
		return config{}, fmt.Errorf("-log-level must be debug, info, warn or error")
	}
	if !explicit["username"] && c.username == "" {
		c.username = os.Getenv("YDNS_USERNAME")
	}
	if explicit["key-file"] || *keyFile != "" {
		data, err := os.ReadFile(*keyFile)
		if err != nil {
			return config{}, fmt.Errorf("read key file: %w", err)
		}
		c.key = strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
		if c.key == "" || strings.ContainsAny(c.key, " \t\r\n") {
			return config{}, fmt.Errorf("key file must contain one non-empty key without whitespace")
		}
	} else {
		c.key = os.Getenv("YDNS_API_KEY")
	}
	return c, nil
}

func applyFile(ctx context.Context, path string, flags *flag.FlagSet, explicit map[string]bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read config: %w", err)
	}
	seen := make(map[string]bool)
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		switch name {
		case "host", "username", "api", "ip", "key-file", "log-file", "log-level":
		default:
			return fmt.Errorf("config line %d: unknown option", i+1)
		}
		if !ok || value == "" || (seen[name] && name != "host") {
			return fmt.Errorf("config line %d: missing value or duplicate option", i+1)
		}
		seen[name] = true
		if explicit[name] {
			continue
		}
		if (name == "key-file" || name == "log-file") && !filepath.IsAbs(value) {
			value = filepath.Join(filepath.Dir(path), value)
		}
		if err := flags.Set(name, value); err != nil {
			return fmt.Errorf("config line %d: %w", i+1, err)
		}
	}
	return nil
}

func (c *config) addHosts(value string) error {
	for item := range strings.SplitSeq(value, ",") {
		host := strings.TrimSpace(item)
		if host == "" || strings.IndexFunc(host, unicode.IsSpace) >= 0 || strings.IndexFunc(host, unicode.IsControl) >= 0 {
			return fmt.Errorf("invalid or empty hostname")
		}
		if !slices.ContainsFunc(c.hosts, func(existing string) bool { return strings.EqualFold(existing, host) }) {
			c.hosts = append(c.hosts, host)
		}
	}
	return nil
}
