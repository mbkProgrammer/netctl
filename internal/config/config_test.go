package config

import (
	"path/filepath"
	"testing"
)

func TestValidateDNSItem(t *testing.T) {
	valid := []DNSItem{
		{Name: "Cloudflare", Primary: "1.1.1.1", Secondary: "1.0.0.1"},
		{Name: "Single", Primary: "8.8.8.8"},
	}
	for _, item := range valid {
		if err := ValidateDNSItem(item); err != nil {
			t.Errorf("expected valid item %+v, got err: %v", item, err)
		}
	}

	invalid := []DNSItem{
		{Name: "", Primary: "1.1.1.1"},
		{Name: "BadPrimary", Primary: "999.1.1.1"},
		{Name: "IPv6Primary", Primary: "2606:4700:4700::1111"},
		{Name: "BadSecondary", Primary: "1.1.1.1", Secondary: "not-an-ip"},
	}
	for _, item := range invalid {
		if err := ValidateDNSItem(item); err == nil {
			t.Errorf("expected invalid item %+v to fail validation", item)
		}
	}
}

func TestConfigAndDNSListRoundTrip(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	dnsPath := filepath.Join(dir, "dns-list.json")

	// Auto-create defaults when missing.
	cfg, err := LoadProxyConfig(cfgPath)
	if err != nil {
		t.Fatalf("LoadProxyConfig failed: %v", err)
	}
	if cfg.HTTPProxy != "http://127.0.0.1:10808" {
		t.Fatalf("unexpected default HTTPProxy: %q", cfg.HTTPProxy)
	}

	cfg.HTTPProxy = "http://127.0.0.1:7890"
	cfg.SelectedAdapter = "Wi-Fi"
	if err := SaveProxyConfig(cfgPath, cfg); err != nil {
		t.Fatalf("SaveProxyConfig failed: %v", err)
	}

	reloadedCfg, err := LoadProxyConfig(cfgPath)
	if err != nil {
		t.Fatalf("reload config failed: %v", err)
	}
	if reloadedCfg.HTTPProxy != "http://127.0.0.1:7890" || reloadedCfg.SelectedAdapter != "Wi-Fi" {
		t.Fatalf("unexpected reloaded config: %+v", reloadedCfg)
	}

	// DNS list auto-create and save round trip.
	list, err := LoadDNSList(dnsPath)
	if err != nil {
		t.Fatalf("LoadDNSList failed: %v", err)
	}
	if len(list) == 0 {
		t.Fatal("expected non-empty default DNS list")
	}

	list = append(list, DNSItem{Name: "Custom", Primary: "4.2.2.4", Secondary: "4.2.2.2", Note: "Test"})
	if err := SaveDNSList(dnsPath, list); err != nil {
		t.Fatalf("SaveDNSList failed: %v", err)
	}

	reloadedList, err := LoadDNSList(dnsPath)
	if err != nil {
		t.Fatalf("reload DNS list failed: %v", err)
	}
	if len(reloadedList) != len(list) || reloadedList[len(reloadedList)-1].Name != "Custom" {
		t.Fatalf("unexpected reloaded DNS list: %+v", reloadedList)
	}
}
