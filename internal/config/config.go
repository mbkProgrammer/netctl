package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
)

// ProxyConfig stores configurable proxy addresses and app preferences.
type ProxyConfig struct {
	HTTPProxy           string `json:"http_proxy"`
	HTTPSProxy          string `json:"https_proxy"`
	AllProxy            string `json:"all_proxy"`
	SystemProxyServer   string `json:"system_proxy_server"`
	SystemProxyOverride string `json:"system_proxy_override"`
	SelectedAdapter     string `json:"selected_adapter"`
}

// DNSItem represents a single DNS preset in dns-list.json.
type DNSItem struct {
	Name      string `json:"name"`
	Primary   string `json:"primary"`
	Secondary string `json:"secondary,omitempty"`
	Note      string `json:"note,omitempty"`
}

// DefaultProxyConfig returns defaults matching proxy-toggle.bat.
func DefaultProxyConfig() ProxyConfig {
	return ProxyConfig{
		HTTPProxy:           "http://127.0.0.1:10808",
		HTTPSProxy:          "http://127.0.0.1:10808",
		AllProxy:            "socks5://127.0.0.1:10808",
		SystemProxyServer:   "127.0.0.1:10808",
		SystemProxyOverride: "localhost;127.*;10.*;172.16.*;172.17.*;172.18.*;172.19.*;172.20.*;172.21.*;172.22.*;172.23.*;172.24.*;172.25.*;172.26.*;172.27.*;172.28.*;172.29.*;172.30.*;172.31.*;192.168.*;<local>",
		SelectedAdapter:     "",
	}
}

// DefaultDNSList returns a curated list of popular DNS servers.
func DefaultDNSList() []DNSItem {
	return []DNSItem{
		{
			Name:      "Cloudflare",
			Primary:   "1.1.1.1",
			Secondary: "1.0.0.1",
			Note:      "Fast, privacy-first DNS",
		},
		{
			Name:      "Google Public DNS",
			Primary:   "8.8.8.8",
			Secondary: "8.8.4.4",
			Note:      "Reliable global DNS",
		},
		{
			Name:      "Quad9",
			Primary:   "9.9.9.9",
			Secondary: "149.112.112.112",
			Note:      "Security & malware blocking",
		},
		{
			Name:      "OpenDNS",
			Primary:   "208.67.222.222",
			Secondary: "208.67.220.220",
			Note:      "Cisco OpenDNS",
		},
		{
			Name:      "AdGuard DNS",
			Primary:   "94.140.14.14",
			Secondary: "94.140.15.15",
			Note:      "Blocks ads and trackers",
		},
		{
			Name:      "Shecan",
			Primary:   "178.22.122.100",
			Secondary: "185.51.200.2",
			Note:      "Anti-sanction DNS",
		},
		{
			Name:      "Electro",
			Primary:   "78.157.42.100",
			Secondary: "78.157.42.101",
			Note:      "Gaming & anti-sanction DNS",
		},
		{
			Name:      "Radar Game",
			Primary:   "10.202.10.10",
			Secondary: "10.202.10.11",
			Note:      "Gaming & anti-sanction DNS",
		},
		{
			Name:      "403.online",
			Primary:   "10.202.10.202",
			Secondary: "10.202.10.102",
			Note:      "Anti-sanction DNS",
		},
		{
			Name:      "Begzar",
			Primary:   "185.55.226.26",
			Secondary: "185.55.225.25",
			Note:      "Anti-sanction DNS",
		},
	}
}

// ResolveBaseDir returns the executable directory, falling back to CWD when running via `go run`.
func ResolveBaseDir() string {
	exe, err := os.Executable()
	if err == nil {
		exeDir := filepath.Dir(exe)
		tempDir := filepath.Clean(os.TempDir())
		if !strings.HasPrefix(strings.ToLower(filepath.Clean(exeDir)), strings.ToLower(tempDir)) {
			return exeDir
		}
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return cwd
}

// ValidateIPv4 validates that s is a valid IPv4 address.
func ValidateIPv4(s string) bool {
	ip := net.ParseIP(strings.TrimSpace(s))
	if ip == nil {
		return false
	}
	return ip.To4() != nil
}

// ValidateDNSItem checks that name and IP fields are valid.
func ValidateDNSItem(item DNSItem) error {
	if strings.TrimSpace(item.Name) == "" {
		return errors.New("DNS name cannot be empty")
	}
	if !ValidateIPv4(item.Primary) {
		return fmt.Errorf("invalid primary IPv4 address: %q", item.Primary)
	}
	if strings.TrimSpace(item.Secondary) != "" && !ValidateIPv4(item.Secondary) {
		return fmt.Errorf("invalid secondary IPv4 address: %q", item.Secondary)
	}
	return nil
}

// LoadProxyConfig loads config.json, creating it with defaults if missing.
func LoadProxyConfig(path string) (ProxyConfig, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		cfg := DefaultProxyConfig()
		if saveErr := SaveProxyConfig(path, cfg); saveErr != nil {
			return cfg, fmt.Errorf("failed creating default config %s: %w", path, saveErr)
		}
		return cfg, nil
	}
	if err != nil {
		return DefaultProxyConfig(), fmt.Errorf("failed reading config %s: %w", path, err)
	}

	cfg := DefaultProxyConfig()
	if err := json.Unmarshal(data, &cfg); err != nil {
		return DefaultProxyConfig(), fmt.Errorf("invalid JSON in %s: %w", path, err)
	}
	return cfg, nil
}

// SaveProxyConfig writes config.json atomically with indentation.
func SaveProxyConfig(path string, cfg ProxyConfig) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, data, 0o644)
}

// LoadDNSList loads dns-list.json, creating it with defaults if missing.
func LoadDNSList(path string) ([]DNSItem, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		items := DefaultDNSList()
		if saveErr := SaveDNSList(path, items); saveErr != nil {
			return items, fmt.Errorf("failed creating default DNS list %s: %w", path, saveErr)
		}
		return items, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed reading DNS list %s: %w", path, err)
	}

	var items []DNSItem
	if err := json.Unmarshal(data, &items); err != nil {
		return nil, fmt.Errorf("invalid JSON in %s: %w", path, err)
	}

	// Normalize whitespace on loaded entries.
	for i := range items {
		items[i].Name = strings.TrimSpace(items[i].Name)
		items[i].Primary = strings.TrimSpace(items[i].Primary)
		items[i].Secondary = strings.TrimSpace(items[i].Secondary)
		items[i].Note = strings.TrimSpace(items[i].Note)
	}
	return items, nil
}

// SaveDNSList writes dns-list.json with readable 2-space indentation.
func SaveDNSList(path string, items []DNSItem) error {
	data, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, data, 0o644)
}
