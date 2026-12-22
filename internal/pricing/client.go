package pricing

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/kubepulse/kubepulse/internal/retry"
)

// HTTPOptions controls outbound pricing API calls.
type HTTPOptions struct {
	Timeout     time.Duration
	MaxAttempts int
	BaseBackoff time.Duration
	UserAgent   string
	// MinInterval enforces a simple client-side rate limit between requests.
	MinInterval time.Duration
}

func (o HTTPOptions) withDefaults() HTTPOptions {
	if o.Timeout <= 0 {
		o.Timeout = 15 * time.Second
	}
	if o.MaxAttempts <= 0 {
		o.MaxAttempts = 3
	}
	if o.BaseBackoff <= 0 {
		o.BaseBackoff = 200 * time.Millisecond
	}
	if o.UserAgent == "" {
		o.UserAgent = "kubepulse-pricing/0.1 (+https://github.com/kubepulse/kubepulse)"
	}
	if o.MinInterval <= 0 {
		o.MinInterval = 100 * time.Millisecond
	}
	return o
}

// HTTPClient is a rate-limited HTTP client for pricing catalogs only.
// It must never be used to send Kubernetes workload payloads.
type HTTPClient struct {
	opts   HTTPOptions
	client *http.Client
	mu     sync.Mutex
	last   time.Time
}

func NewHTTPClient(opts HTTPOptions) *HTTPClient {
	opts = opts.withDefaults()
	return &HTTPClient{
		opts: opts,
		client: &http.Client{
			Timeout: opts.Timeout,
		},
	}
}

func (c *HTTPClient) Do(ctx context.Context, req *http.Request) (*http.Response, error) {
	if req == nil {
		return nil, fmt.Errorf("nil request")
	}
	req = req.WithContext(ctx)
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", c.opts.UserAgent)
	}
	var resp *http.Response
	err := retry.Do(ctx, c.opts.MaxAttempts, c.opts.BaseBackoff, func() error {
		c.throttle()
		r, err := c.client.Do(req)
		if err != nil {
			return err
		}
		if r.StatusCode == http.StatusTooManyRequests || r.StatusCode >= 500 {
			_, _ = io.Copy(io.Discard, r.Body)
			_ = r.Body.Close()
			return fmt.Errorf("pricing API status %d", r.StatusCode)
		}
		resp = r
		return nil
	})
	return resp, err
}

func (c *HTTPClient) GetJSON(ctx context.Context, url, bearer string) (body []byte, err error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.Do(ctx, req)
	if err != nil {
		return nil, err
	}
	defer func() {
		if cerr := resp.Body.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}()
	body, err = io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("pricing API %s returned %d", sanitizeURL(url), resp.StatusCode)
	}
	return body, nil
}

func (c *HTTPClient) throttle() {
	c.mu.Lock()
	defer c.mu.Unlock()
	wait := c.opts.MinInterval - time.Since(c.last)
	if wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func sanitizeURL(u string) string {
	// Keep host+path only; never include query tokens.
	if i := strings.Index(u, "?"); i >= 0 {
		return u[:i]
	}
	return u
}
