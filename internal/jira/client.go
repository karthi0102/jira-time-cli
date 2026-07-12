// Package jira is a minimal Jira Cloud REST v3 + Agile 1.0 client.
// Only documented fields are mapped (Atlassian churns undocumented ones).
package jira

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Client struct {
	baseURL string
	email   string
	token   string
	http    *http.Client
}

func New(site, email, token string) *Client {
	// Default transport caps MaxIdleConnsPerHost at 2, which serializes the
	// concurrent per-issue worklog fetches in ListWorklogs callers (see
	// myWorklogs). Raising it lets those goroutines reuse pooled keep-alive
	// connections to the same host instead of opening fresh ones.
	transport := &http.Transport{
		MaxIdleConns:        20,
		MaxIdleConnsPerHost: 10,
		IdleConnTimeout:     90 * time.Second,
	}
	return &Client{
		baseURL: strings.TrimRight(site, "/"),
		email:   email,
		token:   token,
		http:    &http.Client{Timeout: 30 * time.Second, Transport: transport},
	}
}

const maxRetries = 3

// do performs one API call with basic auth, JSON body/response, and 429/5xx retry.
func (c *Client) do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	u := c.baseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}

	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, u, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.SetBasicAuth(c.email, c.token)
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}

		resp, err := c.http.Do(req)
		if err != nil {
			return err
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if err != nil {
			return err
		}

		switch {
		case resp.StatusCode >= 200 && resp.StatusCode < 300:
			if out != nil && len(data) > 0 {
				return json.Unmarshal(data, out)
			}
			return nil
		case (resp.StatusCode == 429 || resp.StatusCode >= 500) && attempt < maxRetries:
			wait := time.Duration(1<<attempt) * time.Second
			if ra := resp.Header.Get("Retry-After"); ra != "" {
				if secs, err := strconv.Atoi(ra); err == nil {
					wait = time.Duration(secs) * time.Second
				}
			}
			select {
			case <-time.After(wait):
				continue
			case <-ctx.Done():
				return ctx.Err()
			}
		case resp.StatusCode == 401:
			return fmt.Errorf("jira %s %s: 401 unauthorized — token expired or wrong email? re-run `jt auth`", method, path)
		default:
			return fmt.Errorf("jira %s %s: %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(data)))
		}
	}
}
