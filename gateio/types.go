package gateio

// Ticker holds current price and 24h stats for a currency pair.
type Ticker struct {
	Pair          string `kit:"id" json:"pair"`
	Last          string `json:"last"`
	Bid           string `json:"bid"`
	Ask           string `json:"ask"`
	ChangePercent string `json:"change_percent"`
	BaseVol       string `json:"base_vol"`
	QuoteVol      string `json:"quote_vol"`
	High24h       string `json:"high_24h"`
	Low24h        string `json:"low_24h"`
}

// Candle holds one OHLCV candlestick record.
// Note: Gate.io's public spot/candlesticks endpoint does not return an open price.
type Candle struct {
	Time     string `kit:"id" json:"time"`
	High     string `json:"high"`
	Low      string `json:"low"`
	Close    string `json:"close"`
	BaseVol  string `json:"base_vol"`
	QuoteVol string `json:"quote_vol"`
}

// Order is a single entry in the order book (one price level on one side).
type Order struct {
	Side  string `kit:"id" json:"side"`
	Price string `json:"price"`
	Size  string `json:"size"`
}

// Pair is a tradable currency pair on Gate.io.
type Pair struct {
	ID     string `kit:"id" json:"id"`
	Base   string `json:"base"`
	Quote  string `json:"quote"`
	Fee    string `json:"fee"`
	Status string `json:"status"`
}
