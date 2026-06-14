package gateio

import (
	"testing"
)

// These tests are offline: they exercise the domain metadata and wiring,
// which need no network. HTTP behaviour is covered in gateio_test.go.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "gateio" {
		t.Errorf("Scheme = %q, want gateio", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "gateio" {
		t.Errorf("Identity.Binary = %q, want gateio", info.Identity.Binary)
	}
}

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.BaseURL != BaseURL {
		t.Errorf("BaseURL = %q, want %q", cfg.BaseURL, BaseURL)
	}
	if cfg.Retries <= 0 {
		t.Errorf("Retries = %d, want > 0", cfg.Retries)
	}
	if cfg.Rate <= 0 {
		t.Errorf("Rate = %v, want > 0", cfg.Rate)
	}
}
