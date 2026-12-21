package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"runtime"
	"strings"
	"time"
)

func request(ctx context.Context, c config, host string) (*http.Request, error) {
	const base = "https://ydns.io"
	if c.api == "v1" {
		query := url.Values{"host": {host}}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/v1/update/?"+query.Encode(), nil)
		if err != nil {
			return nil, fmt.Errorf("create v1 request: %w", err)
		}
		req.SetBasicAuth(c.username, c.key)
		return req, nil
	}
	body, err := json.Marshal(map[string]string{"host": host, "ip": "auto"})
	if err != nil {
		return nil, fmt.Errorf("encode update: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/v2/update", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create v2 request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

func newClient(network string) *http.Client {
	// YDNS sees the peer address. Dial directly and never switch families.
	var dialer net.Dialer
	return &http.Client{
		Timeout: 15 * time.Second,
		Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, addr)
		}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func update(ctx context.Context, c config, host, network string, client *http.Client) (string, error) {
	req, err := request(ctx, c, host)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", fmt.Sprintf("yup/%s; %s/%s", version, runtime.GOOS, runtime.GOARCH))
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("send update: %w", err)
	}
	const limit = 8192
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	closeErr := resp.Body.Close()
	if readErr != nil {
		return "", fmt.Errorf("read response: %w", readErr)
	}
	if closeErr != nil {
		return "", fmt.Errorf("close response: %w", closeErr)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("update failed: HTTP %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	if len(body) > limit {
		return "", fmt.Errorf("response too large")
	}
	return parseResult(c.api, network, body)
}

func parseResult(api, network string, body []byte) (string, error) {
	var address string
	var changed bool
	if api == "v1" {
		fields := strings.Fields(string(body))
		if len(fields) != 2 || (fields[0] != "good" && fields[0] != "nochg") {
			return "", fmt.Errorf("unexpected v1 response")
		}
		address, changed = fields[1], fields[0] == "good"
	} else {
		var result struct {
			IP      string `json:"ip"`
			Changed *bool  `json:"changed"`
		}
		if err := json.Unmarshal(body, &result); err != nil {
			return "", fmt.Errorf("decode v2 response: %w", err)
		}
		if result.Changed == nil {
			return "", fmt.Errorf("missing changed in v2 response")
		}
		address, changed = result.IP, *result.Changed
	}
	ip, err := netip.ParseAddr(address)
	if err != nil || ip.Zone() != "" || ip.Unmap().Is4() != (network == "tcp4") {
		return "", fmt.Errorf("unexpected IP address in response")
	}
	state := "unchanged"
	if changed {
		state = "updated"
	}
	return state + " " + ip.String(), nil
}
