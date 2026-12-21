package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	t.Setenv("YDNS_HOST", "env.example")
	t.Setenv("YDNS_USERNAME", "env-user")
	t.Setenv("YDNS_API_KEY", "env-key")
	dir := t.TempDir()
	path := filepath.Join(dir, "client.conf")
	key := filepath.Join(dir, "client.key")
	full := "# example\r\n\r\nhost = file.example\r\napi=v1\nip=both\nusername=file-user\nkey-file=client.key\n"
	for _, tt := range []struct {
		name, file, key string
		args            []string
		want            config
	}{
		{"defaults with environment", "", "", nil, config{hosts: []string{"env.example"}, api: "v2", family: "4", username: "env-user", key: "env-key"}},
		{"file overrides environment", full, "file-key\r\n", []string{"-config", path}, config{hosts: []string{"file.example"}, api: "v1", family: "both", username: "file-user", key: "file-key"}},
		{"CLI overrides file", full + "# comment", "cli-key\n", []string{"-api", "v2", "-username", "cli-user", "-config", path, "-ip", "6", "-host", "cli.example"}, config{hosts: []string{"cli.example"}, api: "v2", family: "6", username: "cli-user", key: "cli-key"}},
		{"CLI key overrides missing file", "key-file=missing", "cli-key", []string{"-config", path, "-key-file", key}, config{hosts: []string{"env.example"}, api: "v2", family: "4", username: "env-user", key: "cli-key"}},
		{"legacy CLI", "", "legacy", []string{"-api", "v1", "-username", "bob", "-key-file", key}, config{hosts: []string{"env.example"}, api: "v1", family: "4", username: "bob", key: "legacy"}},
		{"missing config", "", "", []string{"-config", path + ".missing"}, config{}},
		{"missing key", "key-file=missing", "", []string{"-config", path}, config{}},
		{"empty key", full, "\n", []string{"-config", path}, config{}},
		{"multiline key", full, "secret\nsecond", []string{"-config", path}, config{}},
		{"inline key rejected", "api-key=secret", "", []string{"-config", path}, config{}},
		{"CLI raw key rejected", "", "", []string{"-api-key", "secret"}, config{}},
		{"duplicate", "ip=4\nip=6", "", []string{"-config", path}, config{}},
		{"missing value", "host=", "", []string{"-config", path}, config{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for file, data := range map[string]string{path: tt.file, key: tt.key} {
				if err := os.WriteFile(file, []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			got, err := loadConfig(t.Context(), tt.args)
			if (err != nil) != (tt.want.hosts == nil) || !reflect.DeepEqual(got, tt.want) {
				t.Fatal("unexpected configuration or error")
			}
			if err != nil && strings.Contains(err.Error(), "secret") {
				t.Fatal("error disclosed key")
			}
		})
	}
}
