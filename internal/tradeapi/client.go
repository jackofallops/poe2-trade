package tradeapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackofallops/poe2-trade/internal/ratelimit"
	"github.com/jackofallops/poe2-trade/internal/version"
)

const (
	DefaultBaseURL = "https://www.pathofexile.com"
	MaxFetchBatch  = 10
)

// Client is a rate-limited HTTP client for the official PoE 2 Trade API.
type Client struct {
	baseURL    string
	userAgent  string
	sessionID  string
	httpClient *http.Client
	limiter    *ratelimit.Limiter
}

// Option configures a Client.
type Option func(*Client)

func WithBaseURL(raw string) Option {
	return func(c *Client) {
		c.baseURL = strings.TrimRight(raw, "/")
	}
}

func WithUserAgent(ua string) Option {
	return func(c *Client) {
		if strings.TrimSpace(ua) != "" {
			c.userAgent = ua
		}
	}
}

func WithSessionID(poesessid string) Option {
	return func(c *Client) {
		c.sessionID = strings.TrimSpace(poesessid)
	}
}

func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.httpClient = hc
		}
	}
}

func WithLimiter(l *ratelimit.Limiter) Option {
	return func(c *Client) {
		if l != nil {
			c.limiter = l
		}
	}
}

// NewClient constructs a PoE 2 Trade API client with pooled HTTP/2 keep-alive connections.
func NewClient(opts ...Option) *Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = 16
	transport.MaxIdleConnsPerHost = 8
	transport.IdleConnTimeout = 90 * time.Second
	transport.ForceAttemptHTTP2 = true

	c := &Client{
		baseURL:   DefaultBaseURL,
		userAgent: version.UserAgent(),
		httpClient: &http.Client{
			Timeout:   15 * time.Second,
			Transport: transport,
		},
		limiter: ratelimit.New(),
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// APIError captures non-2xx responses from GGG endpoints.
type APIError struct {
	StatusCode int
	Body       string
	Endpoint   string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("tradeapi %s returned HTTP %d: %s", e.Endpoint, e.StatusCode, e.Body)
}

func (c *Client) doJSON(ctx context.Context, policy, method, path string, reqBody any, out any) error {
	var payload []byte
	if reqBody != nil {
		var err error
		payload, err = json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
	}

	endpoint := c.baseURL + path

	// Allow one automatic retry if we encounter a 429 and context permits.
	for attempt := 0; attempt < 2; attempt++ {
		if err := c.limiter.Wait(ctx, policy); err != nil {
			return err
		}

		var bodyReader io.Reader
		if payload != nil {
			bodyReader = bytes.NewReader(payload)
		}

		req, err := http.NewRequestWithContext(ctx, method, endpoint, bodyReader)
		if err != nil {
			return fmt.Errorf("build request: %w", err)
		}
		req.Header.Set("User-Agent", c.userAgent)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if c.sessionID != "" {
			req.AddCookie(&http.Cookie{Name: "POESESSID", Value: c.sessionID})
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return fmt.Errorf("http %s %s: %w", method, path, err)
		}

		c.limiter.Update(policy, resp.Header, resp.StatusCode)

		respBytes, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			return fmt.Errorf("read response %s: %w", path, readErr)
		}

		if resp.StatusCode == http.StatusTooManyRequests && attempt == 0 {
			continue
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			msg := strings.TrimSpace(string(respBytes))
			if len(msg) > 300 {
				msg = msg[:300] + "..."
			}
			return &APIError{
				StatusCode: resp.StatusCode,
				Body:       msg,
				Endpoint:   path,
			}
		}

		if out != nil {
			if err := json.Unmarshal(respBytes, out); err != nil {
				return fmt.Errorf("decode response %s: %w", path, err)
			}
		}
		return nil
	}

	return fmt.Errorf("tradeapi %s exceeded retry attempts", path)
}

type dataEnvelope[T any] struct {
	Result T `json:"result"`
}

// GetLeagues fetches active PoE 2 leagues.
func (c *Client) GetLeagues(ctx context.Context) ([]League, error) {
	var env dataEnvelope[[]League]
	if err := c.doJSON(ctx, "trade-data", http.MethodGet, "/api/trade2/data/leagues", nil, &env); err != nil {
		return nil, err
	}
	return env.Result, nil
}

// GetStats fetches all searchable stat groups and entries.
func (c *Client) GetStats(ctx context.Context) ([]StatGroup, error) {
	var env dataEnvelope[[]StatGroup]
	if err := c.doJSON(ctx, "trade-data", http.MethodGet, "/api/trade2/data/stats", nil, &env); err != nil {
		return nil, err
	}
	return env.Result, nil
}

// GetItems fetches base item types and unique items.
func (c *Client) GetItems(ctx context.Context) ([]ItemGroup, error) {
	var env dataEnvelope[[]ItemGroup]
	if err := c.doJSON(ctx, "trade-data", http.MethodGet, "/api/trade2/data/items", nil, &env); err != nil {
		return nil, err
	}
	return env.Result, nil
}

// GetStatic fetches static categories (currencies, icons, etc.).
func (c *Client) GetStatic(ctx context.Context) ([]StaticGroup, error) {
	var env dataEnvelope[[]StaticGroup]
	if err := c.doJSON(ctx, "trade-data", http.MethodGet, "/api/trade2/data/static", nil, &env); err != nil {
		return nil, err
	}
	return env.Result, nil
}

// Search executes a PoE 2 trade search query for a given league.
func (c *Client) Search(ctx context.Context, league string, req *SearchRequest) (*SearchResponse, error) {
	if strings.TrimSpace(league) == "" {
		return nil, fmt.Errorf("league is required")
	}
	path := "/api/trade2/search/poe2/" + url.PathEscape(league)
	var resp SearchResponse
	if err := c.doJSON(ctx, "trade-search-request-limit", http.MethodPost, path, req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// Fetch retrieves detailed listing records for the given item IDs, automatically
// chunking into batches of at most MaxFetchBatch (10) IDs per request.
func (c *Client) Fetch(ctx context.Context, queryID string, ids []string) ([]ListingResult, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	results := make([]ListingResult, 0, len(ids))
	for start := 0; start < len(ids); start += MaxFetchBatch {
		end := start + MaxFetchBatch
		if end > len(ids) {
			end = len(ids)
		}
		chunk := ids[start:end]
		path := fmt.Sprintf("/api/trade2/fetch/%s?query=%s",
			strings.Join(chunk, ","),
			url.QueryEscape(queryID),
		)
		var resp FetchResponse
		if err := c.doJSON(ctx, "trade-fetch-request-limit", http.MethodGet, path, nil, &resp); err != nil {
			return nil, err
		}
		results = append(results, resp.Result...)
	}
	return results, nil
}

// TradeURL returns the browser URL for a PoE 2 trade search result.
func (c *Client) TradeURL(league, queryID string) string {
	return fmt.Sprintf("%s/trade2/search/poe2/%s/%s",
		c.baseURL,
		url.PathEscape(league),
		url.PathEscape(queryID),
	)
}

// HasSession reports whether the client is configured with a POESESSID cookie.
func (c *Client) HasSession() bool {
	return c.sessionID != ""
}

// TravelToHideout triggers GGG's asynchronous Instant Buyout hideout travel
// using the listing's hideout_token. Requires an authenticated POESESSID session.
func (c *Client) TravelToHideout(ctx context.Context, hideoutToken string) error {
	if strings.TrimSpace(hideoutToken) == "" {
		return fmt.Errorf("missing hideout_token")
	}
	if c.sessionID == "" {
		return fmt.Errorf("POESESSID is required for direct Travel to Hideout")
	}
	body := struct {
		Token string `json:"token"`
	}{Token: hideoutToken}
	return c.doJSON(ctx, "trade-whisper-request-limit", http.MethodPost, "/api/trade2/whisper", body, nil)
}
