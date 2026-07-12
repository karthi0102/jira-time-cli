package jira

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func TestMyself(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/api/3/myself" {
			t.Errorf("path = %q, want /rest/api/3/myself", r.URL.Path)
		}
		user, pass, ok := r.BasicAuth()
		if !ok || user != "me@example.com" || pass != "tok" {
			t.Errorf("bad basic auth: %q %q %v", user, pass, ok)
		}
		json.NewEncoder(w).Encode(map[string]string{"accountId": "abc123", "displayName": "Me"})
	}))
	defer srv.Close()

	c := New(srv.URL, "me@example.com", "tok")
	me, err := c.Myself(context.Background())
	if err != nil {
		t.Fatalf("Myself: %v", err)
	}
	if me.AccountID != "abc123" {
		t.Errorf("AccountID = %q, want abc123", me.AccountID)
	}
}

func TestUnauthorized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	c := New(srv.URL, "me@example.com", "bad-token")
	_, err := c.Myself(context.Background())
	if err == nil {
		t.Fatal("expected error for 401, got nil")
	}
}

func TestRetryOnServerError(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		w.Header().Set("Retry-After", "0")
		if n < 2 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"accountId": "ok"})
	}))
	defer srv.Close()

	c := New(srv.URL, "me@example.com", "tok")
	me, err := c.Myself(context.Background())
	if err != nil {
		t.Fatalf("Myself after retry: %v", err)
	}
	if me.AccountID != "ok" {
		t.Errorf("AccountID = %q, want ok", me.AccountID)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2 (one failure + one success)", calls)
	}
}

func TestRetriesExhausted(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	c := New(srv.URL, "me@example.com", "tok")
	_, err := c.Myself(context.Background())
	if err == nil {
		t.Fatal("expected error after exhausting retries, got nil")
	}
	if want := int32(maxRetries + 1); calls != want {
		t.Errorf("calls = %d, want %d (initial attempt + %d retries)", calls, want, maxRetries)
	}
}

func TestAddWorklog(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/rest/api/3/issue/FLAS-1/worklog" {
			t.Errorf("got %s %s, want POST /rest/api/3/issue/FLAS-1/worklog", r.Method, r.URL.Path)
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if body["timeSpentSeconds"].(float64) != 3600 {
			t.Errorf("timeSpentSeconds = %v, want 3600", body["timeSpentSeconds"])
		}
		if _, ok := body["started"]; !ok {
			t.Error("request body missing started")
		}
		json.NewEncoder(w).Encode(map[string]string{"id": "999"})
	}))
	defer srv.Close()

	c := New(srv.URL, "me@example.com", "tok")
	started := time.Date(2026, 7, 10, 9, 0, 0, 0, time.Local)
	wl, err := c.AddWorklog(context.Background(), "FLAS-1", started, 3600, "test comment")
	if err != nil {
		t.Fatalf("AddWorklog: %v", err)
	}
	if wl.ID != "999" {
		t.Errorf("ID = %q, want 999", wl.ID)
	}
	if wl.IssueKey != "FLAS-1" {
		t.Errorf("IssueKey = %q, want FLAS-1", wl.IssueKey)
	}
}

func TestListWorklogsPaginates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startAt, _ := strconv.Atoi(r.URL.Query().Get("startAt"))
		page := struct {
			StartAt    int       `json:"startAt"`
			MaxResults int       `json:"maxResults"`
			Total      int       `json:"total"`
			Worklogs   []Worklog `json:"worklogs"`
		}{StartAt: startAt, MaxResults: 1, Total: 2}
		if startAt == 0 {
			page.Worklogs = []Worklog{{ID: "1", TimeSpentSeconds: 100}}
		} else {
			page.Worklogs = []Worklog{{ID: "2", TimeSpentSeconds: 200}}
		}
		json.NewEncoder(w).Encode(page)
	}))
	defer srv.Close()

	c := New(srv.URL, "me@example.com", "tok")
	logs, err := c.ListWorklogs(context.Background(), "FLAS-1")
	if err != nil {
		t.Fatalf("ListWorklogs: %v", err)
	}
	if len(logs) != 2 {
		t.Fatalf("len(logs) = %d, want 2", len(logs))
	}
	if logs[0].ID != "1" || logs[1].ID != "2" {
		t.Errorf("logs = %+v, want IDs 1 then 2", logs)
	}
	for _, l := range logs {
		if l.IssueKey != "FLAS-1" {
			t.Errorf("IssueKey = %q, want FLAS-1", l.IssueKey)
		}
	}
}

func TestSearchJQLFollowsNextPageToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := r.URL.Query().Get("nextPageToken")
		if token == "" {
			json.NewEncoder(w).Encode(map[string]any{
				"issues":        []Issue{{Key: "FLAS-1"}},
				"nextPageToken": "page2",
			})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{
			"issues": []Issue{{Key: "FLAS-2"}},
		})
	}))
	defer srv.Close()

	c := New(srv.URL, "me@example.com", "tok")
	issues, err := c.SearchJQL(context.Background(), "assignee = currentUser()")
	if err != nil {
		t.Fatalf("SearchJQL: %v", err)
	}
	if len(issues) != 2 || issues[0].Key != "FLAS-1" || issues[1].Key != "FLAS-2" {
		t.Errorf("issues = %+v, want [FLAS-1 FLAS-2]", issues)
	}
}
