package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestListBuildsSendsFiltersAndAuth(t *testing.T) {
	var gotAuth, gotPlatform string
	var gotTags []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != "/api/v1/builds" {
			t.Errorf("path = %s", r.URL.Path)
		}
		gotAuth = r.Header.Get("Authorization")
		query := r.URL.Query()
		gotPlatform = query.Get("platform")
		gotTags = query["requireAllTags"]
		if got := query.Get("has_aes"); got != "true" {
			t.Errorf("has_aes = %q, want true", got)
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"data":[{"id":"b1","version":"v7.40","tags":["Chapter 1"],"availability":{"has_aes":true}}],"pagination":{"page":1,"per_page":24,"total_items":1,"total_pages":1,"has_more":false}}`)
	}))
	defer server.Close()

	hasAES := true
	client := New(server.URL, "test-key", 5*time.Second, "test-agent")
	response, err := client.ListBuilds(context.Background(), BuildFilter{
		Platforms:      []string{"pc", "switch"},
		RequireAllTags: []string{"Chapter 1", "Season 7"},
		HasAES:         &hasAES,
		PerPage:        24,
	})
	if err != nil {
		t.Fatalf("ListBuilds: %v", err)
	}

	if gotAuth != "Bearer test-key" {
		t.Errorf("Authorization = %q", gotAuth)
	}
	if gotPlatform != "pc,switch" {
		t.Errorf("platform = %q", gotPlatform)
	}
	if len(gotTags) != 2 || gotTags[0] != "Chapter 1" || gotTags[1] != "Season 7" {
		t.Errorf("requireAllTags = %v", gotTags)
	}
	if len(response.Data) != 1 || response.Data[0].Version != "v7.40" {
		t.Fatalf("unexpected data: %+v", response.Data)
	}
	if !response.Data[0].Availability.HasAES {
		t.Error("expected has_aes to be true")
	}
}

func TestSearchBuildsSendsBody(t *testing.T) {
	var body map[string]any

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q", got)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		io.WriteString(w, `{"data":[],"pagination":{"has_more":false}}`)
	}))
	defer server.Close()

	hasMappings := true
	client := New(server.URL, "", 5*time.Second, "test-agent")
	if _, err := client.SearchBuilds(context.Background(), BuildFilter{
		Search:         "v7.40",
		Platforms:      []string{"pc", "switch"},
		RequireAnyTags: []string{"Chapter 1"},
		HasMappings:    &hasMappings,
		PerPage:        10,
	}); err != nil {
		t.Fatalf("SearchBuilds: %v", err)
	}

	if body["search"] != "v7.40" {
		t.Errorf("search = %v", body["search"])
	}
	platforms, ok := body["platforms"].([]any)
	if !ok || len(platforms) != 2 || platforms[0] != "pc" || platforms[1] != "switch" {
		t.Errorf("platforms = %v", body["platforms"])
	}
	tags, ok := body["requireAnyTags"].([]any)
	if !ok || len(tags) != 1 || tags[0] != "Chapter 1" {
		t.Errorf("requireAnyTags = %v", body["requireAnyTags"])
	}
	if body["has_mappings"] != true {
		t.Errorf("has_mappings = %v", body["has_mappings"])
	}
	if body["per_page"] != float64(10) {
		t.Errorf("per_page = %v", body["per_page"])
	}
}

func TestAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `{"error":"not_found","message":"Build not found.","request_id":"req-1"}`)
	}))
	defer server.Close()

	client := New(server.URL, "", 5*time.Second, "test-agent")
	_, err := client.GetBuild(context.Background(), "missing")
	if err == nil {
		t.Fatal("expected an error")
	}

	var apiErr *Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("error type = %T, want *api.Error", err)
	}
	if apiErr.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d", apiErr.StatusCode)
	}
	if apiErr.Code != "not_found" || apiErr.RequestID != "req-1" {
		t.Errorf("unexpected error: %+v", apiErr)
	}
	if !strings.Contains(err.Error(), "not_found: Build not found.") {
		t.Errorf("message = %q", err.Error())
	}
}

func TestRetryOn429(t *testing.T) {
	attempts := 0
	hooked := 0

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			io.WriteString(w, `{"error":"rate_limited","message":"Too many requests."}`)
			return
		}
		io.WriteString(w, `{"data":[],"pagination":{"has_more":false}}`)
	}))
	defer server.Close()

	client := New(server.URL, "", 5*time.Second, "test-agent")
	client.RetryHook = func(attempt int, wait time.Duration) {
		hooked = attempt
	}
	if _, err := client.ListBuilds(context.Background(), BuildFilter{}); err != nil {
		t.Fatalf("ListBuilds: %v", err)
	}
	if attempts != 2 {
		t.Errorf("attempts = %d, want 2", attempts)
	}
	if hooked != 1 {
		t.Errorf("retry hook = %d, want 1", hooked)
	}
}

func TestEmptySuccessResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	client := New(server.URL, "", 5*time.Second, "test-agent")
	if err := client.do(context.Background(), http.MethodGet, "/empty", nil, nil, nil); err != nil {
		t.Fatalf("do: %v", err)
	}
}

func TestParseCloudflareError(t *testing.T) {
	body := []byte(`{"title":"Error 502: Bad gateway","status":502,"detail":"The origin web server returned an invalid response.","error_code":502,"error_name":"origin_bad_gateway","ray_id":"abc123","retry_after":60}`)
	e := parseError(http.StatusBadGateway, "", body)
	if e.Code != "origin_bad_gateway" {
		t.Errorf("Code = %q", e.Code)
	}
	if !strings.Contains(e.Message, "Error 502: Bad gateway") {
		t.Errorf("Message = %q", e.Message)
	}
	if e.RequestID != "abc123" {
		t.Errorf("RequestID = %q", e.RequestID)
	}
	if e.RetryAfter != 60*time.Second {
		t.Errorf("RetryAfter = %s", e.RetryAfter)
	}
}

func BenchmarkParseError(b *testing.B) {
	data := []byte(`{"title":"Error 502: Bad gateway","status":502,"detail":"The origin web server returned an invalid response.","error_code":502,"error_name":"origin_bad_gateway","ray_id":"abc123","retry_after":60}`)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = parseError(http.StatusBadGateway, "", data)
	}
}

func TestLongRetryAfterIsNotRetried(t *testing.T) {
	attempts := 0

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusTooManyRequests)
		io.WriteString(w, `{"error":"rate_limited","message":"Too many requests."}`)
	}))
	defer server.Close()

	client := New(server.URL, "", 5*time.Second, "test-agent")
	_, err := client.ListBuilds(context.Background(), BuildFilter{})
	if err == nil {
		t.Fatal("expected an error")
	}
	if attempts != 1 {
		t.Errorf("attempts = %d, want 1", attempts)
	}

	var apiErr *Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("error type = %T, want *api.Error", err)
	}
	if apiErr.RetryAfter != 60*time.Second {
		t.Errorf("RetryAfter = %s", apiErr.RetryAfter)
	}
}
