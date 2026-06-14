package gateio

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// newTestClient returns a Client pointed at a test server, with pacing disabled.
func newTestClient(srv *httptest.Server) *Client {
	cfg := DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 1
	cfg.Timeout = 5 * time.Second
	return newClientFromConfig(cfg)
}

func TestTicker(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v4/spot/tickers" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("currency_pair") != "BTC_USDT" {
			http.Error(w, "bad pair", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{
			"currency_pair":"BTC_USDT",
			"last":"63801.3",
			"lowest_ask":"63802",
			"highest_bid":"63800",
			"change_percentage":"0.15",
			"base_volume":"5572.3",
			"quote_volume":"355421000",
			"high_24h":"64214",
			"low_24h":"63600"
		}]`))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	tk, err := c.Ticker(context.Background(), "BTC_USDT")
	if err != nil {
		t.Fatal(err)
	}
	if tk.Pair != "BTC_USDT" {
		t.Errorf("Pair = %q, want BTC_USDT", tk.Pair)
	}
	if tk.Last != "63801.3" {
		t.Errorf("Last = %q, want 63801.3", tk.Last)
	}
	if tk.Bid != "63800" {
		t.Errorf("Bid = %q, want 63800", tk.Bid)
	}
	if tk.Ask != "63802" {
		t.Errorf("Ask = %q, want 63802", tk.Ask)
	}
	if tk.ChangePercent != "0.15" {
		t.Errorf("ChangePercent = %q, want 0.15", tk.ChangePercent)
	}
}

func TestCandles(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v4/spot/candlesticks" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		// 7-element wire format: [time, quote_vol, close, high, low, base_vol, window_closed]
		_, _ = w.Write([]byte(`[
			["1781308800","355421000","63818.82","64214.8","63600","5572.3","1"],
			["1781222400","300000000","62000.00","63000.0","61000","4000.0","1"]
		]`))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	candles, err := c.Candles(context.Background(), "BTC_USDT", "1d", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(candles) != 2 {
		t.Fatalf("len(candles) = %d, want 2", len(candles))
	}
	first := candles[0]
	if first.Time != "1781308800" {
		t.Errorf("Time = %q, want 1781308800", first.Time)
	}
	if first.Close != "63818.82" {
		t.Errorf("Close = %q, want 63818.82", first.Close)
	}
	if first.High != "64214.8" {
		t.Errorf("High = %q, want 64214.8", first.High)
	}
	if first.Low != "63600" {
		t.Errorf("Low = %q, want 63600", first.Low)
	}
	if first.BaseVol != "5572.3" {
		t.Errorf("BaseVol = %q, want 5572.3", first.BaseVol)
	}
	if first.QuoteVol != "355421000" {
		t.Errorf("QuoteVol = %q, want 355421000", first.QuoteVol)
	}
}

func TestCandlesEightElement(t *testing.T) {
	// Gate.io returns 8 elements: [time, quote_vol, close, high, low, base_vol, amount, window_closed]
	// The parser should handle 8-element arrays gracefully (ignoring indices 6 and 7).
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			["1781308800","355421000","63818.82","64214.8","63600","5572.3","4419.01","true"]
		]`))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	candles, err := c.Candles(context.Background(), "BTC_USDT", "1d", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(candles) != 1 {
		t.Fatalf("len(candles) = %d, want 1", len(candles))
	}
	// Core fields are correct
	if candles[0].Close != "63818.82" {
		t.Errorf("Close = %q, want 63818.82", candles[0].Close)
	}
	if candles[0].BaseVol != "5572.3" {
		t.Errorf("BaseVol = %q, want 5572.3", candles[0].BaseVol)
	}
}

func TestOrderbook(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v4/spot/order_book" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id": 12345,
			"current": 1781452800000,
			"update": 1781452800000,
			"asks": [["63802","0.5"],["63805","1.0"]],
			"bids": [["63800","1.2"],["63795","2.0"]]
		}`))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	orders, err := c.Orderbook(context.Background(), "BTC_USDT", 5)
	if err != nil {
		t.Fatal(err)
	}
	// 2 bids + 2 asks = 4 orders
	if len(orders) != 4 {
		t.Fatalf("len(orders) = %d, want 4", len(orders))
	}
	// bids come first
	if orders[0].Side != "bid" {
		t.Errorf("orders[0].Side = %q, want bid", orders[0].Side)
	}
	if orders[0].Price != "63800" {
		t.Errorf("orders[0].Price = %q, want 63800", orders[0].Price)
	}
	// asks follow
	if orders[2].Side != "ask" {
		t.Errorf("orders[2].Side = %q, want ask", orders[2].Side)
	}
	if orders[2].Price != "63802" {
		t.Errorf("orders[2].Price = %q, want 63802", orders[2].Price)
	}
}

func TestPairs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v4/spot/currency_pairs" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"id":"BTC_USDT","base":"BTC","quote":"USDT","fee":"0.2","trade_status":"tradable"},
			{"id":"ETH_USDT","base":"ETH","quote":"USDT","fee":"0.2","trade_status":"tradable"},
			{"id":"BTC_ETH","base":"BTC","quote":"ETH","fee":"0.2","trade_status":"tradable"}
		]`))
	}))
	defer srv.Close()

	c := newTestClient(srv)

	// Without filter
	pairs, err := c.Pairs(context.Background(), "", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(pairs) != 3 {
		t.Fatalf("len(pairs) = %d, want 3", len(pairs))
	}

	// With quote filter
	usdtPairs, err := c.Pairs(context.Background(), "USDT", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(usdtPairs) != 2 {
		t.Fatalf("len(usdtPairs) = %d, want 2", len(usdtPairs))
	}
	for _, p := range usdtPairs {
		if p.Quote != "USDT" {
			t.Errorf("pair %q has Quote = %q, want USDT", p.ID, p.Quote)
		}
	}

	// With limit
	limited, err := c.Pairs(context.Background(), "", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(limited) != 2 {
		t.Fatalf("len(limited) = %d, want 2", len(limited))
	}
}

func TestGetRetriesOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("recovered"))
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 5
	cfg.Timeout = 5 * time.Second
	c := newClientFromConfig(cfg)

	_, err := c.get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
}
