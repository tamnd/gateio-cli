// Package gateio is the library behind the gateio command line:
// the HTTP client, request shaping, and typed data models for Gate.io public API.
//
// The Client is the spine every command shares. It sets a real User-Agent, paces
// requests so a busy session stays polite, and retries transient failures (429
// and 5xx). No API key is required — all operations use public endpoints.
package gateio

import (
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

// Host is the Gate.io API host.
const Host = "api.gateio.ws"

// BaseURL is the root every request is built from.
const BaseURL = "https://" + Host

// DefaultUserAgent identifies the client politely.
const DefaultUserAgent = "gateio-cli/0.1 (tamnd87@gmail.com)"

// Config holds all tunable settings for a Client.
type Config struct {
	BaseURL   string
	UserAgent string
	Rate      time.Duration
	Timeout   time.Duration
	Retries   int
}

// DefaultConfig returns safe, polite defaults.
func DefaultConfig() Config {
	return Config{
		BaseURL:   BaseURL,
		UserAgent: DefaultUserAgent,
		Rate:      200 * time.Millisecond,
		Timeout:   15 * time.Second,
		Retries:   3,
	}
}

// Client talks to the Gate.io public REST API.
type Client struct {
	cfg  Config
	http *http.Client
	last time.Time
}

// NewClient returns a Client configured with DefaultConfig.
func NewClient() *Client {
	cfg := DefaultConfig()
	return newClientFromConfig(cfg)
}

// NewClientFromConfig returns a Client from an explicit Config.
func newClientFromConfig(cfg Config) *Client {
	if cfg.BaseURL == "" {
		cfg.BaseURL = BaseURL
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = DefaultUserAgent
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 15 * time.Second
	}
	if cfg.Retries <= 0 {
		cfg.Retries = 3
	}
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

// get fetches rawURL and returns the response body, pacing and retrying.
func (c *Client) get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, rawURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", rawURL, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) ([]byte, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

func (c *Client) pace() {
	if c.cfg.Rate <= 0 {
		return
	}
	if wait := c.cfg.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

// --- API methods ---

// tickerWire is the raw shape Gate.io returns from /spot/tickers.
type tickerWire struct {
	CurrencyPair     string `json:"currency_pair"`
	Last             string `json:"last"`
	LowestAsk        string `json:"lowest_ask"`
	HighestBid       string `json:"highest_bid"`
	ChangePercentage string `json:"change_percentage"`
	BaseVolume       string `json:"base_volume"`
	QuoteVolume      string `json:"quote_volume"`
	High24h          string `json:"high_24h"`
	Low24h           string `json:"low_24h"`
}

// Ticker returns the current price and stats for a currency pair.
func (c *Client) Ticker(ctx context.Context, pair string) (*Ticker, error) {
	u := c.cfg.BaseURL + "/api/v4/spot/tickers?" + url.Values{"currency_pair": {pair}}.Encode()
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var wire []tickerWire
	if err := json.Unmarshal(body, &wire); err != nil {
		return nil, fmt.Errorf("ticker: decode: %w", err)
	}
	if len(wire) == 0 {
		return nil, fmt.Errorf("ticker: no data for %q", pair)
	}
	w := wire[0]
	return &Ticker{
		Pair:          w.CurrencyPair,
		Last:          w.Last,
		Bid:           w.HighestBid,
		Ask:           w.LowestAsk,
		ChangePercent: w.ChangePercentage,
		BaseVol:       w.BaseVolume,
		QuoteVol:      w.QuoteVolume,
		High24h:       w.High24h,
		Low24h:        w.Low24h,
	}, nil
}

// Candles returns OHLCV candlestick data for a currency pair.
func (c *Client) Candles(ctx context.Context, pair, interval string, limit int) ([]*Candle, error) {
	q := url.Values{
		"currency_pair": {pair},
		"interval":      {interval},
		"limit":         {strconv.Itoa(limit)},
	}
	u := c.cfg.BaseURL + "/api/v4/spot/candlesticks?" + q.Encode()
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	// Wire: array of arrays. Each element is:
	// [time, quote_vol, close, high, low, base_vol, window_closed] (7 fields)
	// Some versions return 8 fields with open at index 7.
	var raw [][]string
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("candles: decode: %w", err)
	}
	out := make([]*Candle, 0, len(raw))
	for _, arr := range raw {
		if len(arr) < 6 {
			continue
		}
		// Wire: [time, quote_vol, close, high, low, base_vol, amount?, window_closed?]
		// Gate.io spot/candlesticks does NOT include open price in the public API.
		out = append(out, &Candle{
			Time:     arr[0],
			QuoteVol: arr[1],
			Close:    arr[2],
			High:     arr[3],
			Low:      arr[4],
			BaseVol:  arr[5],
		})
	}
	return out, nil
}

// orderbookWire is the raw shape Gate.io returns from /spot/order_book.
type orderbookWire struct {
	ID      int64      `json:"id"`
	Current int64      `json:"current"`
	Update  int64      `json:"update"`
	Asks    [][]string `json:"asks"`
	Bids    [][]string `json:"bids"`
}

// Orderbook returns the bid and ask depth for a currency pair.
func (c *Client) Orderbook(ctx context.Context, pair string, depth int) ([]*Order, error) {
	q := url.Values{
		"currency_pair": {pair},
		"limit":         {strconv.Itoa(depth)},
	}
	u := c.cfg.BaseURL + "/api/v4/spot/order_book?" + q.Encode()
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var wire orderbookWire
	if err := json.Unmarshal(body, &wire); err != nil {
		return nil, fmt.Errorf("orderbook: decode: %w", err)
	}
	var out []*Order
	for _, b := range wire.Bids {
		if len(b) < 2 {
			continue
		}
		out = append(out, &Order{Side: "bid", Price: b[0], Size: b[1]})
	}
	for _, a := range wire.Asks {
		if len(a) < 2 {
			continue
		}
		out = append(out, &Order{Side: "ask", Price: a[0], Size: a[1]})
	}
	return out, nil
}

// pairWire is the raw shape Gate.io returns from /spot/currency_pairs.
type pairWire struct {
	ID          string `json:"id"`
	Base        string `json:"base"`
	Quote       string `json:"quote"`
	Fee         string `json:"fee"`
	TradeStatus string `json:"trade_status"`
}

// Pairs returns available spot currency pairs, optionally filtered by quote currency.
func (c *Client) Pairs(ctx context.Context, quote string, limit int) ([]*Pair, error) {
	u := c.cfg.BaseURL + "/api/v4/spot/currency_pairs"
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var wire []pairWire
	if err := json.Unmarshal(body, &wire); err != nil {
		return nil, fmt.Errorf("pairs: decode: %w", err)
	}
	quote = strings.ToUpper(strings.TrimSpace(quote))
	var out []*Pair
	for _, w := range wire {
		if quote != "" && w.Quote != quote {
			continue
		}
		out = append(out, &Pair{
			ID:     w.ID,
			Base:   w.Base,
			Quote:  w.Quote,
			Fee:    w.Fee,
			Status: w.TradeStatus,
		})
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}
