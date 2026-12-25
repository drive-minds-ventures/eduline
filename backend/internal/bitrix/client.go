// Package bitrix is the only code that talks to Bitrix24 REST.
//
//   - Client: POST <webhook>/<method>.json with a rate limiter (Bitrix allows ~2 req/s per portal),
//     retries with backoff on QUERY_LIMIT_EXCEEDED / 5xx / network errors, and a TTL read cache.
//   - fields.go: the field allowlist from docs/BITRIX24_FIELDS.md (Show/Collect/Staff/Never).
//   - mapping.go: pipelines (C3/C5/C7/C9), SPA entity types (1038–1056), side-lane stages.
//   - webhook.go: the outbound-event receiver (ONCRMDEALUPDATE…), which only enqueues a job.
//
// Contract: docs/bitrix-architecture/ (start with bitrix24-dev-dictionary.md; field codes in fields.csv,
// list option ids in enum-options.csv, stage ids in stages.csv, robots in automation-robots.csv).
//
// The webhook URL is a password: never log it.
package bitrix

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/telemetry"
)

var ErrNotConfigured = errors.New("bitrix: BITRIX_WEBHOOK_URL not set")

// APIError is an error body from Bitrix ({"error": "...", "error_description": "..."}).
type APIError struct {
	Method      string
	Status      int
	Code        string
	Description string
}

func (e *APIError) Error() string {
	return strings.TrimSpace(fmt.Sprintf("bitrix %s: %d %s %s", e.Method, e.Status, e.Code, e.Description))
}

// ErrNetwork: Bitrix24 gave no answer at all.
var ErrNetwork = errors.New("network error")

// Unreachable: Bitrix24 is down (no answer, or a server error), as opposed to refusing what was asked.
func Unreachable(err error) bool {
	var apiErr *APIError
	return errors.Is(err, ErrNetwork) || (errors.As(err, &apiErr) && apiErr.Status >= 500)
}

func (e *APIError) retryable() bool {
	return e.Status >= 500 || e.Status == 429 || e.Code == "QUERY_LIMIT_EXCEEDED" || e.Code == "OPERATION_TIME_LIMIT"
}

type Client struct {
	base         string
	http         *http.Client
	limiter      *rate.Limiter
	cacheTTL     time.Duration
	writeEnabled bool
	retryWait    time.Duration
	briefWait    time.Duration

	mu    sync.Mutex
	cache map[string]cacheEntry
}

type cacheEntry struct {
	at   time.Time
	data json.RawMessage
}

type Options struct {
	WebhookURL   string
	RatePerSec   float64
	CacheTTL     time.Duration
	WriteEnabled bool
	// Transport replaces the network, e.g. with the demo portal (internal/bitrix/demo). nil = the real one.
	Transport http.RoundTripper
	// RetryWait is the wait before the second try, doubled for each try after it; BriefWait is how long a Briefly
	// request takes at most. 0 = defaultRetryWait and defaultBriefWait: only tests, whose Bitrix24 is made up, set them.
	RetryWait time.Duration
	BriefWait time.Duration
}

const (
	defaultRetryWait = 500 * time.Millisecond
	defaultBriefWait = 4 * time.Second
)

func New(o Options) *Client {
	if o.RatePerSec <= 0 {
		o.RatePerSec = 2
	}
	if o.RetryWait <= 0 {
		o.RetryWait = defaultRetryWait
	}
	if o.BriefWait <= 0 {
		o.BriefWait = defaultBriefWait
	}
	return &Client{
		base:         strings.TrimRight(o.WebhookURL, "/") + "/",
		http:         &http.Client{Timeout: 20 * time.Second, Transport: o.Transport},
		limiter:      rate.NewLimiter(rate.Limit(o.RatePerSec), 2),
		cacheTTL:     o.CacheTTL,
		writeEnabled: o.WriteEnabled,
		retryWait:    o.RetryWait,
		briefWait:    o.BriefWait,
		cache:        map[string]cacheEntry{},
	}
}

func (c *Client) Configured() bool { return c != nil && c.base != "/" }

// PortalURL is the portal's address without the webhook path, e.g. "https://eduline.bitrix24.com". Links read
// from CRM fields are only followed when they point here.
func (c *Client) PortalURL() string {
	if i := strings.Index(c.base, "/rest/"); i >= 0 {
		return c.base[:i]
	}
	return strings.TrimRight(c.base, "/")
}

// WebhookUserID is the Bitrix24 user the inbound webhook acts as (…/rest/<userID>/<token>/). Records created
// through the webhook get this user as "responsible", so it is never shown to students as a consultant.
func (c *Client) WebhookUserID() string {
	parts := strings.Split(strings.Trim(c.base, "/"), "/")
	for i := 0; i+1 < len(parts); i++ {
		if parts[i] == "rest" {
			return parts[i+1]
		}
	}
	return ""
}

// Transport is the client's network (the demo portal's, in demo mode), for downloads from the portal; nil = the
// real network.
func (c *Client) Transport() http.RoundTripper { return c.http.Transport }

// WriteEnabled guards anything that creates/updates records in the live CRM (robots fire on writes).
func (c *Client) WriteEnabled() bool { return c.Configured() && c.writeEnabled }

// Reader reads the CRM: the Client itself, or our copy of it (crmsync.Sync), which answers what it can and asks
// Bitrix24 for the rest. Student-facing modules read through it; writes and access checks use the Client.
type Reader interface {
	Read(ctx context.Context, method string, params, out any) error
	Batch(ctx context.Context, cmds map[string]Cmd) (BatchResult, error)
}

var _ Reader = (*Client)(nil)

// ReadDeal reads a deal as crm.item.get names it (stageId, contactId, …; custom fields by their UF_CRM_ codes),
// the form our copy keeps.
func ReadDeal(ctx context.Context, r Reader, id int64) (map[string]any, error) {
	var res struct {
		Item map[string]any `json:"item"`
	}
	err := r.Read(ctx, "crm.item.get", map[string]any{"entityTypeId": 2, "id": id, "useOriginalUfNames": "Y"}, &res)
	for k, v := range res.Item {
		// ids come as JSON numbers here (crm.deal.get sent strings): keep them whole, so fmt.Sprint gives 1234567
		// and not 1.234567e+06.
		if f, ok := v.(float64); ok && f == math.Trunc(f) && math.Abs(f) < 1<<53 {
			res.Item[k] = int64(f)
		}
	}
	return res.Item, err
}

// Call runs a method and decodes `result` into out. No caching.
func (c *Client) Call(ctx context.Context, method string, params, out any) error {
	raw, err := c.do(ctx, method, params)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

// Read is Call with the TTL cache, for read-only methods (crm.*.get/list, crm.status.list, *.fields).
func (c *Client) Read(ctx context.Context, method string, params, out any) error {
	key := method + ":" + mustJSON(params)
	c.mu.Lock()
	e, ok := c.cache[key]
	c.mu.Unlock()
	if ok && time.Since(e.at) < c.cacheTTL {
		return json.Unmarshal(e.data, out)
	}
	raw, err := c.do(ctx, method, params)
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.cache[key] = cacheEntry{at: time.Now(), data: raw}
	c.mu.Unlock()
	return json.Unmarshal(raw, out)
}

// Invalidate drops cached reads whose key contains substr (e.g. a deal id after a webhook event).
// Empty substr clears everything.
func (c *Client) Invalidate(substr string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.cache {
		if substr == "" || strings.Contains(k, substr) {
			delete(c.cache, k)
		}
	}
}

func (c *Client) do(ctx context.Context, method string, params any) (json.RawMessage, error) {
	r, err := c.doFull(ctx, method, params)
	return r.Result, err
}

// Response is a whole Bitrix24 answer: result, plus total and next for list methods.
type Response struct {
	Result json.RawMessage `json:"result"`
	Total  *int            `json:"total"`
	Next   *int            `json:"next"`
}

// CallFull runs a method and returns the whole answer (lists need total to page). No caching.
func (c *Client) CallFull(ctx context.Context, method string, params any) (Response, error) {
	return c.doFull(ctx, method, params)
}

// CallAs runs a method as a person, with their OAuth access token (staff who signed in with Bitrix24), so
// Bitrix24 shows them as the author and applies their own permissions. It shares the webhook's rate limit.
// No caching.
func (c *Client) CallAs(ctx context.Context, accessToken, method string, params, out any) error {
	if accessToken == "" {
		return c.Call(ctx, method, params, out)
	}
	if !c.Configured() {
		return ErrNotConfigured
	}
	body := map[string]any{}
	if params != nil {
		b, err := json.Marshal(withAllSystemFields(method, params))
		if err != nil {
			return err
		}
		if err := json.Unmarshal(b, &body); err != nil {
			return fmt.Errorf("bitrix %s: params must be an object", method)
		}
	}
	body["auth"] = accessToken
	r, err := c.send(ctx, c.restBase()+method+".json", method, []byte(mustJSON(body)))
	if err != nil || out == nil {
		return err
	}
	return json.Unmarshal(r.Result, out)
}

// restBase is the portal's REST root for OAuth calls: https://<portal>/rest/ (the webhook URL without
// "<userID>/<secret>/").
func (c *Client) restBase() string {
	if i := strings.Index(c.base, "/rest/"); i >= 0 {
		return c.base[:i] + "/rest/"
	}
	return c.base
}

func (c *Client) doFull(ctx context.Context, method string, params any) (Response, error) {
	if !c.Configured() {
		return Response{}, ErrNotConfigured
	}
	return c.send(ctx, c.base+method+".json", method, []byte(mustJSON(withAllSystemFields(method, params))))
}

type onceKey struct{}

// Once makes calls with this context try a single time. For a caller that checks whether a change arrived before it
// sends it again: a retry in here couldn't.
func Once(ctx context.Context) context.Context { return context.WithValue(ctx, onceKey{}, true) }

type brieflyKey struct{}

// Briefly makes each request with this context give up after BriefWait, tries and rate limit included, instead of four tries of 20 seconds. For a page
// that can be shown without Bitrix24's answer. Only the request is cut short, not the caller's own database reads.
func Briefly(ctx context.Context) context.Context { return context.WithValue(ctx, brieflyKey{}, true) }

// send posts with retries (network errors, 5xx, rate limits) under the shared limiter.
func (c *Client) send(ctx context.Context, url, method string, body []byte) (_ Response, err error) {
	if ctx.Value(brieflyKey{}) != nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.briefWait)
		defer cancel()
	}
	ctx, span := telemetry.StartDependency(ctx, "Bitrix24 REST")
	defer func() { telemetry.EndDependency(span, err != nil) }()
	var last error
	for attempt := range 4 {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return Response{}, ctx.Err()
			case <-time.After(c.retryWait << (attempt - 1)):
			}
		}
		if err := c.limiter.Wait(ctx); err != nil {
			return Response{}, err
		}
		res, err := c.once(ctx, url, method, body)
		if err == nil {
			return res, nil
		}
		last = err
		var apiErr *APIError
		if errors.As(err, &apiErr) && !apiErr.retryable() {
			return Response{}, err
		}
		if ctx.Value(onceKey{}) != nil {
			return Response{}, err
		}
	}
	telemetry.CaptureError(ctx, "Bitrix24 request exhausted retries", "bitrix")
	return Response{}, last
}

func (c *Client) once(ctx context.Context, url, method string, body []byte) (Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return Response{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		// Strip the URL (it contains the webhook secret) from network errors.
		return Response{}, fmt.Errorf("bitrix %s: %w", method, ErrNetwork)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 20<<20))
	var env struct {
		Response
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	_ = json.Unmarshal(b, &env)
	if res.StatusCode >= 300 || env.Error != "" {
		return Response{}, &APIError{Method: method, Status: res.StatusCode, Code: env.Error, Description: env.Description}
	}
	return env.Response, nil
}

func mustJSON(v any) string {
	if v == nil {
		return "{}"
	}
	b, _ := json.Marshal(v)
	return string(b)
}
