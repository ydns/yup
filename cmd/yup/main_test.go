package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	t.Setenv("YDNS_API_KEY", "test-secret")
	t.Setenv("YDNS_USERNAME", "legacy-user")
	for _, tt := range []struct {
		name, level   string
		file, partial bool
		status        int
	}{
		{"default streams", "", false, true, 1},
		{"debug file", "debug", true, true, 1},
		{"only warnings and errors", "warn", false, true, 1},
		{"only errors", "error", false, true, 1},
		{"all successful", "info", false, false, 0},
		{"quiet success", "error", true, false, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			cfg := filepath.Join(dir, "yup.conf")
			data := "api=v1\nhost=a.example\nhost=b.example,A.EXAMPLE\nip=both\n"
			if tt.file {
				data += "log-file=yup.log\n"
			}
			if tt.level != "" {
				data += "log-level=" + tt.level + "\n"
			}
			if err := os.WriteFile(cfg, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			var requests []string
			clientFor := func(network string) *http.Client {
				return &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
					host := r.URL.Query().Get("host")
					requests = append(requests, host+"/"+network)
					ip := "192.0.2.1"
					if network == "tcp6" {
						ip = "2001:db8::1"
					}
					status := 200
					if tt.partial && len(requests) == 1 {
						status = 403
					}
					return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("good " + ip))}, nil
				})}
			}
			var out, errs bytes.Buffer
			status := run(t.Context(), []string{"-config", cfg}, &out, &errs, clientFor)
			if status != tt.status || !slices.Equal(requests, []string{"a.example/tcp4", "a.example/tcp6", "b.example/tcp4", "b.example/tcp6"}) {
				t.Fatalf("status %d requests %v", status, requests)
			}
			logs := out.String() + errs.String()
			if tt.file {
				if logs != "" {
					t.Fatalf("unexpected console output %q", logs)
				}
				content, err := os.ReadFile(filepath.Join(dir, "yup.log"))
				if err != nil {
					t.Fatal(err)
				}
				logs = string(content)
			} else if strings.Contains(out.String(), "ERROR") || strings.Contains(errs.String(), "INFO") || strings.Contains(errs.String(), "WARN") {
				t.Fatal("incorrect log stream")
			}
			for pattern, want := range map[string]bool{
				"DEBUG":                tt.level == "debug",
				"INFO":                 tt.level != "warn" && tt.level != "error",
				"WARN":                 tt.partial && tt.level != "error",
				"ERROR a.example IPv4": tt.partial,
				"test-secret":          false,
			} {
				if strings.Contains(logs, pattern) != want {
					t.Errorf("unexpected output for %q: %s", pattern, logs)
				}
			}
		})
	}
}

func TestHostOptions(t *testing.T) {
	t.Setenv("YDNS_HOST", "env.example,other.example")
	t.Setenv("YDNS_API_KEY", "test-secret")
	path := filepath.Join(t.TempDir(), "yup.conf")
	if err := os.WriteFile(path, []byte("host=file.example\nhost=another.example\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name       string
		args, want []string
	}{
		{"environment", nil, []string{"env.example", "other.example"}},
		{"override", []string{"-host", "foo.example, bar.example", "-config", path, "-host", "baz.example"}, []string{"foo.example", "bar.example", "baz.example"}},
		{"empty entry", []string{"-host", "foo.example,,bar.example"}, nil},
		{"invalid level", []string{"-log-level", "trace"}, nil},
		{"invalid hostname", []string{"-host", "bad name"}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c, err := loadConfig(t.Context(), tt.args)
			if (err != nil) != (tt.want == nil) || !slices.Equal(c.hosts, tt.want) {
				t.Fatalf("hosts %v, error %v", c.hosts, err)
			}
		})
	}
}

func TestLogFile(t *testing.T) {
	t.Setenv("YDNS_API_KEY", "test-secret")
	dir := t.TempDir()
	path := filepath.Join(dir, "test.log")
	if err := os.WriteFile(path, []byte("existing\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, path string
		status     int
	}{
		{"append", path, 1}, {"directory", dir, 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var errs bytes.Buffer
			status := run(t.Context(), []string{"-host", "home.example", "-log-file", tt.path, "-log-level", "ERROR"}, io.Discard, &errs, func(string) *http.Client {
				return &http.Client{Transport: testTransport(func(*http.Request) (*http.Response, error) { return nil, fmt.Errorf("offline") })}
			})
			if status != tt.status {
				t.Fatalf("status %d: %s", status, errs.String())
			}
			if tt.status == 1 {
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if !strings.HasPrefix(string(data), "existing\n") || !strings.Contains(string(data), "offline") {
					t.Fatal("missing log data")
				}
			}
		})
	}
}

func TestResolveVersion(t *testing.T) {
	for _, tt := range []struct{ name, release, module, want string }{
		{"release overrides module", "1.2.3+build", "v1.2.2", "1.2.3+build"},
		{"go install", "", "v1.2.3", "1.2.3"},
		{"prerelease", "", "v0.1.0-rc.1", "0.1.0-rc.1"},
		{"local build", "", "(devel)", "0.1.0-dev"},
		{"empty module version", "", "", "0.1.0-dev"},
		{"no build info", "", "missing", "0.1.0-dev"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			info := &debug.BuildInfo{Main: debug.Module{Version: tt.module}}
			if tt.module == "missing" {
				info = nil
			}
			if got := resolveVersion(tt.release, info); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}
