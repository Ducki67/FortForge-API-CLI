package api

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	maxResponseBytes = 64 << 20
	maxErrorBytes    = 1 << 20
	defaultRetries   = 2
	maxRetryWait     = 10 * time.Second
)

var sharedTransport = newTransport()

func newTransport() *http.Transport {
	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		base = &http.Transport{Proxy: http.ProxyFromEnvironment}
	}
	transport := base.Clone()
	transport.MaxIdleConns = 100
	transport.MaxIdleConnsPerHost = 16
	transport.ForceAttemptHTTP2 = true
	if transport.TLSClientConfig == nil {
		transport.TLSClientConfig = &tls.Config{}
	} else {
		transport.TLSClientConfig = transport.TLSClientConfig.Clone()
	}
	transport.TLSClientConfig.ClientSessionCache = tls.NewLRUClientSessionCache(32)
	return transport
}

// Error is a structured API error response.
type Error struct {
	StatusCode int
	Code       string
	Message    string
	RequestID  string
	RetryAfter time.Duration
}

func (e *Error) Error() string {
	msg := e.Message
	if msg == "" {
		msg = http.StatusText(e.StatusCode)
	}
	if e.Code != "" && e.Message != "" {
		msg = e.Code + ": " + e.Message
	} else if e.Code != "" {
		msg = e.Code
	}
	if e.RetryAfter > 0 {
		msg += fmt.Sprintf(" (retry after %s)", e.RetryAfter.Round(time.Second))
	}
	if e.RequestID != "" {
		msg += " (request_id: " + e.RequestID + ")"
	}
	return msg
}

type Client struct {
	BaseURL   string
	APIKey    string
	HTTP      *http.Client
	UserAgent string
	RetryHook func(attempt int, wait time.Duration)
	Logf      func(format string, args ...any)

	maxRetries int
}

func New(baseURL, apiKey string, timeout time.Duration, userAgent string) *Client {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	if userAgent == "" {
		userAgent = "fortforge-cli"
	}
	return &Client{
		BaseURL:    strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		APIKey:     strings.TrimSpace(apiKey),
		HTTP:       &http.Client{Timeout: timeout, Transport: sharedTransport},
		UserAgent:  userAgent,
		maxRetries: defaultRetries,
	}
}

func (c *Client) logf(format string, args ...any) {
	if c.Logf != nil {
		c.Logf(format, args...)
	}
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, body any, out any) error {
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
	}

	endpoint := c.BaseURL + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}

	for attempt := 0; ; attempt++ {
		var reader io.Reader
		if payload != nil {
			reader = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
		if err != nil {
			return fmt.Errorf("create request: %w", err)
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", c.UserAgent)
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if c.APIKey != "" {
			req.Header.Set("Authorization", "Bearer "+c.APIKey)
		}

		c.logf("%s %s", method, endpoint)
		start := time.Now()
		resp, err := c.HTTP.Do(req)
		if err != nil {
			c.logf("%s %s failed after %s: %v", method, endpoint, time.Since(start).Round(time.Millisecond), err)
			return fmt.Errorf("request failed: %w", err)
		}

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			decodeErr := decodeResponse(resp, out)
			c.logf("%s %s -> %d (%s)", method, endpoint, resp.StatusCode, time.Since(start).Round(time.Millisecond))
			return decodeErr
		}

		data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxErrorBytes))
		resp.Body.Close()
		c.logf("%s %s -> %d (%s)", method, endpoint, resp.StatusCode, time.Since(start).Round(time.Millisecond))
		if readErr != nil {
			return fmt.Errorf("read response: %w", readErr)
		}

		apiErr := parseError(resp.StatusCode, resp.Header.Get("Retry-After"), data)
		if resp.StatusCode == http.StatusTooManyRequests && attempt < c.maxRetries && apiErr.RetryAfter <= maxRetryWait {
			if c.RetryHook != nil {
				c.RetryHook(attempt+1, apiErr.RetryAfter)
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(apiErr.RetryAfter):
			}
			continue
		}
		return apiErr
	}
}

func decodeResponse(resp *http.Response, out any) error {
	defer resp.Body.Close()
	if out == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil
	}
	if resp.ContentLength > maxResponseBytes {
		return fmt.Errorf("response too large: %d bytes", resp.ContentLength)
	}
	decoder := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes))
	if err := decoder.Decode(out); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return fmt.Errorf("decode response: %w", err)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return nil
}

func parseError(status int, retryAfterHeader string, data []byte) *Error {
	e := &Error{StatusCode: status}
	var body struct {
		Error      string `json:"error"`
		Message    string `json:"message"`
		RequestID  string `json:"request_id"`
		Title      string `json:"title"`
		Detail     string `json:"detail"`
		ErrorName  string `json:"error_name"`
		RayID      string `json:"ray_id"`
		RetryAfter *int   `json:"retry_after"`
	}
	if json.Unmarshal(data, &body) == nil {
		e.Code = body.Error
		e.Message = body.Message
		e.RequestID = body.RequestID
		if e.Code == "" && e.Message == "" && (body.Title != "" || body.Detail != "") {
			e.Code = body.ErrorName
			e.Message = body.Title
			if e.Message == "" {
				e.Message = body.Detail
			} else if body.Detail != "" {
				e.Message += ": " + body.Detail
			}
			e.RequestID = body.RayID
		}
	}
	if e.Code == "" && e.Message == "" {
		text := strings.TrimSpace(string(data))
		if text == "" {
			text = http.StatusText(status)
		}
		e.Message = text
	}
	if wait, ok := parseRetryAfter(retryAfterHeader); ok {
		e.RetryAfter = wait
	} else if body.RetryAfter != nil && *body.RetryAfter >= 0 {
		e.RetryAfter = time.Duration(*body.RetryAfter) * time.Second
	} else if status == http.StatusTooManyRequests {
		e.RetryAfter = time.Second
	}
	return e
}

func parseRetryAfter(value string) (time.Duration, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	if seconds, err := strconv.Atoi(value); err == nil && seconds >= 0 {
		return time.Duration(seconds) * time.Second, true
	}
	if t, err := http.ParseTime(value); err == nil {
		wait := time.Until(t)
		if wait < 0 {
			wait = 0
		}
		return wait, true
	}
	return 0, false
}

func getJSON[T any](c *Client, ctx context.Context, path string, query url.Values) (*T, error) {
	var out T
	if err := c.do(ctx, http.MethodGet, path, query, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func postJSON[T any](c *Client, ctx context.Context, path string, body any) (*T, error) {
	var out T
	if err := c.do(ctx, http.MethodPost, path, nil, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) ListBuilds(ctx context.Context, f BuildFilter) (*ListResponse[Build], error) {
	return getJSON[ListResponse[Build]](c, ctx, "/api/v1/builds", f.query())
}

func (c *Client) SearchBuilds(ctx context.Context, f BuildFilter) (*ListResponse[Build], error) {
	return postJSON[ListResponse[Build]](c, ctx, "/api/v1/builds", f.searchBody())
}

func (c *Client) GetBuild(ctx context.Context, id string) (*Build, error) {
	return getJSON[Build](c, ctx, "/api/v1/builds/"+url.PathEscape(id), nil)
}

func (c *Client) GetDownload(ctx context.Context, id string) (*DownloadLink, error) {
	return getJSON[DownloadLink](c, ctx, "/api/v1/builds/"+url.PathEscape(id)+"/download", nil)
}

func (c *Client) ListTags(ctx context.Context, f BuildFilter) (*DataResponse[Tag], error) {
	return getJSON[DataResponse[Tag]](c, ctx, "/api/v1/tags", f.filterQuery())
}

func (c *Client) Stats(ctx context.Context, f BuildFilter) (*Stats, error) {
	return getJSON[Stats](c, ctx, "/api/v1/stats", f.filterQuery())
}

func (c *Client) Meta(ctx context.Context) (*json.RawMessage, error) {
	return getJSON[json.RawMessage](c, ctx, "/api/v1/meta", nil)
}

func (c *Client) OpenAPI(ctx context.Context) (*json.RawMessage, error) {
	return getJSON[json.RawMessage](c, ctx, "/api/v1/openapi.json", nil)
}

func (c *Client) ListArchive(ctx context.Context, q ArchiveQuery) (*ArchiveResponse, error) {
	return getJSON[ArchiveResponse](c, ctx, "/api/builds/archive", q.values())
}

func (c *Client) ListFullBuilds(ctx context.Context, f BuildFilter) (*ListResponse[FullBuild], error) {
	return getJSON[ListResponse[FullBuild]](c, ctx, "/api/v1/builds/all", f.query())
}

func (c *Client) GetFullBuild(ctx context.Context, id string, includeInactive bool) (*FullBuild, error) {
	query := url.Values{}
	if includeInactive {
		query.Set("include_inactive", "true")
	}
	return getJSON[FullBuild](c, ctx, "/api/v1/builds/"+url.PathEscape(id)+"/all", query)
}

func (c *Client) ListAES(ctx context.Context, f BuildFilter) (*ListResponse[AESRecord], error) {
	return getJSON[ListResponse[AESRecord]](c, ctx, "/api/v1/builds/aes", f.query())
}

func (c *Client) GetAES(ctx context.Context, id string) (*AESRecord, error) {
	return getJSON[AESRecord](c, ctx, "/api/v1/builds/"+url.PathEscape(id)+"/aes", nil)
}

func (c *Client) Changes(ctx context.Context, cursor string, limit int) (*ChangesResponse, error) {
	if cursor == "" {
		cursor = "0"
	}
	query := url.Values{}
	query.Set("cursor", cursor)
	if limit != 0 {
		query.Set("limit", strconv.Itoa(limit))
	}
	return getJSON[ChangesResponse](c, ctx, "/api/v1/changes", query)
}

func (c *Client) PartnerDownload(ctx context.Context, idOrVersion string) (*PartnerDownload, error) {
	return getJSON[PartnerDownload](c, ctx, "/api/v1/partner/builds/"+url.PathEscape(idOrVersion)+"/download", nil)
}

func (c *Client) Shop(ctx context.Context, date string) (*json.RawMessage, error) {
	return getJSON[json.RawMessage](c, ctx, "/api/v1/shops/"+url.PathEscape(date), nil)
}

func (c *Client) CurrentShop(ctx context.Context) (*json.RawMessage, error) {
	return getJSON[json.RawMessage](c, ctx, "/api/v1/shops/current", nil)
}
