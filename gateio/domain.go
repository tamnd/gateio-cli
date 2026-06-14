package gateio

import (
	"context"

	"github.com/tamnd/any-cli/kit"
)

// domain.go exposes Gate.io as a kit Domain: a driver that a multi-domain host
// (ant) enables with a single blank import,
//
//	import _ "github.com/tamnd/gateio-cli/gateio"
//
// exactly as a database/sql program enables a driver with `import _
// "github.com/lib/pq"`. The init below registers it; the host then dereferences
// gateio:// URIs by routing to the operations Register installs. The same Domain
// also builds the standalone gateio binary (see cli.NewApp).
func init() { kit.Register(Domain{}) }

// Domain is the Gate.io driver. It carries no state; the per-run client is
// built by the factory Register hands kit.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against, and
// the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "gateio",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "gateio",
			Short:  "Gate.io public market data from the command line",
			Long: `Gate.io public market data from the command line.

gateio reads live spot prices, candlesticks, order book depth, and currency
pair listings from the Gate.io public API over plain HTTPS. No API key, no
authentication, nothing to run alongside it.`,
			Site: Host,
			Repo: "https://github.com/tamnd/gateio-cli",
		},
	}
}

// Register installs the client factory and every Gate.io operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{Name: "ticker", Group: "market", Single: true,
		Summary: "Current price and 24h stats for a currency pair",
		Args:    []kit.Arg{{Name: "pair", Help: "currency pair (e.g. BTC_USDT)"}}}, getTicker)

	kit.Handle(app, kit.OpMeta{Name: "candles", Group: "market", List: true,
		Summary: "Candlestick (OHLCV) history for a currency pair",
		Args:    []kit.Arg{{Name: "pair", Help: "currency pair (e.g. BTC_USDT)"}}}, getCandles)

	kit.Handle(app, kit.OpMeta{Name: "orderbook", Group: "market", List: true,
		Summary: "Order book depth (bids and asks) for a currency pair",
		Args:    []kit.Arg{{Name: "pair", Help: "currency pair (e.g. BTC_USDT)"}}}, getOrderbook)

	kit.Handle(app, kit.OpMeta{Name: "pairs", Group: "market", List: true,
		Summary: "List available spot currency pairs"},
		getPairs)
}

// newClient builds the Gate.io client from the host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := DefaultConfig()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.Timeout = cfg.Timeout
	}
	return newClientFromConfig(c), nil
}

// --- input structs ---

type tickerIn struct {
	Pair   string  `kit:"arg" help:"currency pair (e.g. BTC_USDT)"`
	Client *Client `kit:"inject"`
}

type candlesIn struct {
	Pair     string  `kit:"arg" help:"currency pair (e.g. BTC_USDT)"`
	Interval string  `kit:"flag" help:"candle interval (10s/1m/5m/15m/30m/1h/4h/8h/1d/7d/30d)" default:"1d"`
	Limit    int     `kit:"flag,inherit" help:"max candles to return"`
	Client   *Client `kit:"inject"`
}

type orderbookIn struct {
	Pair   string  `kit:"arg" help:"currency pair (e.g. BTC_USDT)"`
	Depth  int     `kit:"flag" help:"max entries per side" default:"10"`
	Client *Client `kit:"inject"`
}

type pairsIn struct {
	Quote  string  `kit:"flag" help:"filter by quote currency (e.g. USDT)"`
	Limit  int     `kit:"flag,inherit" help:"max pairs to return"`
	Client *Client `kit:"inject"`
}

// --- handlers ---

func getTicker(ctx context.Context, in tickerIn, emit func(*Ticker) error) error {
	t, err := in.Client.Ticker(ctx, in.Pair)
	if err != nil {
		return err
	}
	return emit(t)
}

func getCandles(ctx context.Context, in candlesIn, emit func(*Candle) error) error {
	limit := in.Limit
	if limit <= 0 {
		limit = 30
	}
	interval := in.Interval
	if interval == "" {
		interval = "1d"
	}
	candles, err := in.Client.Candles(ctx, in.Pair, interval, limit)
	if err != nil {
		return err
	}
	for _, c := range candles {
		if err := emit(c); err != nil {
			return err
		}
	}
	return nil
}

func getOrderbook(ctx context.Context, in orderbookIn, emit func(*Order) error) error {
	depth := in.Depth
	if depth <= 0 {
		depth = 10
	}
	orders, err := in.Client.Orderbook(ctx, in.Pair, depth)
	if err != nil {
		return err
	}
	for _, o := range orders {
		if err := emit(o); err != nil {
			return err
		}
	}
	return nil
}

func getPairs(ctx context.Context, in pairsIn, emit func(*Pair) error) error {
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	pairs, err := in.Client.Pairs(ctx, in.Quote, limit)
	if err != nil {
		return err
	}
	for _, p := range pairs {
		if err := emit(p); err != nil {
			return err
		}
	}
	return nil
}
