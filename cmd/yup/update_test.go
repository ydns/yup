package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"testing"
)

func TestNetworks(t *testing.T) {
	for _, tt := range []struct {
		name string
		c    config
		want []string
	}{
		{"IPv4", config{hosts: []string{"home.example"}, api: "v2", family: "4", username: "", key: "key"}, []string{"tcp4"}},
		{"IPv6", config{hosts: []string{"home.example"}, api: "v1", family: "6", username: "user", key: "key"}, []string{"tcp6"}},
		{"dual stack", config{hosts: []string{"home.example"}, api: "v2", family: "both", username: "", key: "key"}, []string{"tcp4", "tcp6"}},
		{"missing host", config{api: "v2", family: "4", username: "", key: "key"}, nil},
		{"missing key", config{hosts: []string{"home.example"}, api: "v2", family: "4", username: "", key: ""}, nil},
		{"missing username", config{hosts: []string{"home.example"}, api: "v1", family: "4", username: "", key: "key"}, nil},
		{"invalid username", config{hosts: []string{"home.example"}, api: "v1", family: "4", username: "a:b", key: "key"}, nil},
		{"invalid family", config{hosts: []string{"home.example"}, api: "v2", family: "all", username: "", key: "key"}, nil},
		{"invalid api", config{hosts: []string{"home.example"}, api: "v3", family: "4", username: "", key: "key"}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.c.networks()
			if !slices.Equal(got, tt.want) || (err != nil) != (tt.want == nil) {
				t.Fatalf("networks = %v, %v", got, err)
			}
		})
	}
}

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestUpdate(t *testing.T) {
	for _, tt := range []struct {
		name, api, network string
		status             int
		body, want         string
	}{
		{"legacy changed", "v1", "tcp4", 200, "good 192.0.2.1\n", "updated 192.0.2.1"},
		{"legacy unchanged", "v1", "tcp6", 200, "nochg 2001:db8::1", "unchanged 2001:db8::1"},
		{"changed", "v2", "tcp6", 200, `{"ip":"2001:db8::1","changed":true}`, "updated 2001:db8::1"},
		{"unchanged", "v2", "tcp4", 200, `{"ip":"192.0.2.1","changed":false}`, "unchanged 192.0.2.1"},
		{"unauthorized", "v2", "tcp4", 401, `{"ip":"192.0.2.1","changed":false}`, ""},
		{"redirect", "v1", "tcp4", 302, "good 192.0.2.1", ""},
		{"legacy error", "v1", "tcp4", 200, "badauth", ""},
		{"wrong family", "v1", "tcp4", 200, "good 2001:db8::1", ""},
		{"malformed", "v2", "tcp4", 200, "<html>", ""},
		{"missing changed", "v2", "tcp4", 200, `{"ip":"192.0.2.1"}`, ""},
		{"invalid ip", "v2", "tcp4", 200, `{"ip":"oops","changed":true}`, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := config{api: tt.api, username: "user", key: "test-key"}
			client := newClient(tt.network)
			client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
				w := httptest.NewRecorder()
				wantUA := "yup/" + version + "; " + runtime.GOOS + "/" + runtime.GOARCH
				if got := r.Header.Get("User-Agent"); got != wantUA {
					t.Errorf("User-Agent = %q, want %q", got, wantUA)
				}
				if r.URL.Scheme != "https" || r.URL.Host != "ydns.io" {
					t.Error("wrong endpoint")
				}
				if tt.api == "v1" {
					u, k, ok := r.BasicAuth()
					if !ok || u != c.username || k != c.key || r.Method != "GET" || r.URL.RequestURI() != "/api/v1/update/?host=home.example" {
						t.Error("unexpected legacy request")
					}
				} else {
					var body map[string]string
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Errorf("decode JSON: %v", err)
					}
					if r.Method != "POST" || r.URL.RequestURI() != "/api/v2/update" || r.Header.Get("Authorization") != "Bearer "+c.key || r.Header.Get("Content-Type") != "application/json" || body["ip"] != "auto" || body["host"] != "home.example" {
						t.Error("unexpected v2 request")
					}
				}
				if tt.status == 302 {
					w.Header().Set("Location", "/unexpected")
				}
				w.WriteHeader(tt.status)
				if _, err := fmt.Fprint(w, tt.body); err != nil {
					t.Error(err)
				}
				return w.Result(), nil
			})
			got, err := update(t.Context(), c, "home.example", tt.network, client)
			if got != tt.want || (err != nil) != (tt.want == "") {
				t.Fatalf("update = %q, %v", got, err)
			}
		})
	}
}

func TestCancelled(t *testing.T) {
	for _, api := range []string{"v1", "v2"} {
		t.Run(api, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if _, err := update(ctx, config{api: api}, "home.example", "tcp4", newClient("tcp4")); !errors.Is(err, context.Canceled) {
				t.Fatal("expected cancellation")
			}
		})
	}
}
