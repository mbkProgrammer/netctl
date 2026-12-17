package tui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"netctl/internal/config"
	"netctl/internal/syswin"
)

type mockBackend struct {
	isAdmin     bool
	proxyStatus syswin.ProxyStatus
	adapters    []syswin.NetworkAdapter
	flushCount  int
}

func (b *mockBackend) IsAdmin() bool          { return b.isAdmin }
func (b *mockBackend) RelaunchAsAdmin() error { return nil }
func (b *mockBackend) GetProxyStatus() (syswin.ProxyStatus, error) {
	return b.proxyStatus, nil
}
func (b *mockBackend) SetEnvProxy(enable bool, cfg config.ProxyConfig) error {
	b.proxyStatus.EnvEnabled = enable
	if enable {
		b.proxyStatus.HTTPProxy = cfg.HTTPProxy
		b.proxyStatus.HTTPSProxy = cfg.HTTPSProxy
		b.proxyStatus.AllProxy = cfg.AllProxy
		b.proxyStatus.ProxyActive = "1"
	} else {
		b.proxyStatus.HTTPProxy = ""
		b.proxyStatus.HTTPSProxy = ""
		b.proxyStatus.AllProxy = ""
		b.proxyStatus.ProxyActive = ""
	}
	return nil
}
func (b *mockBackend) SetSystemProxy(enable bool, cfg config.ProxyConfig) error {
	b.proxyStatus.SystemEnabled = enable
	if enable {
		b.proxyStatus.SystemServer = cfg.SystemProxyServer
	}
	return nil
}
func (b *mockBackend) SetBothProxies(enable bool, cfg config.ProxyConfig) error {
	_ = b.SetEnvProxy(enable, cfg)
	_ = b.SetSystemProxy(enable, cfg)
	return nil
}
func (b *mockBackend) ListAdapters() ([]syswin.NetworkAdapter, error) {
	out := make([]syswin.NetworkAdapter, len(b.adapters))
	copy(out, b.adapters)
	return out, nil
}
func (b *mockBackend) SetDNS(adapterName, primary, secondary string) error {
	for i := range b.adapters {
		if b.adapters[i].Name == adapterName {
			b.adapters[i].IsDHCP = false
			b.adapters[i].DNSServers = []string{primary}
			if secondary != "" {
				b.adapters[i].DNSServers = append(b.adapters[i].DNSServers, secondary)
			}
		}
	}
	return nil
}
func (b *mockBackend) SetDHCP(adapterName string) error {
	for i := range b.adapters {
		if b.adapters[i].Name == adapterName {
			b.adapters[i].IsDHCP = true
			b.adapters[i].DNSServers = []string{"192.168.1.1"}
		}
	}
	return nil
}
func (b *mockBackend) FlushDNS() error {
	b.flushCount++
	return nil
}
func (b *mockBackend) ProbeDNSLatency(ip string, timeout time.Duration) (time.Duration, error) {
	return 15 * time.Millisecond, nil
}

func runCmd(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	if cmd == nil {
		return m
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, sub := range batch {
			if sub == nil {
				continue
			}
			subMsg := sub()
			// Skip spinner ticks in deterministic tests.
			if _, isTick := subMsg.(tea.Msg); isTick {
				updated, nextCmd := m.Update(subMsg)
				m = updated.(Model)
				if _, isAction := subMsg.(actionDoneMsg); isAction {
					m = runCmd(t, m, nextCmd)
				}
			}
		}
		return m
	}
	updated, nextCmd := m.Update(msg)
	m = updated.(Model)
	if _, isAction := msg.(actionDoneMsg); isAction {
		m = runCmd(t, m, nextCmd)
	}
	return m
}

func TestTUIProxyAndDNSFlow(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	dnsPath := filepath.Join(dir, "dns-list.json")

	backend := &mockBackend{
		isAdmin: true,
		adapters: []syswin.NetworkAdapter{
			{Name: "Wi-Fi", Description: "Intel Wi-Fi 6", Status: "Up", IsUp: true, IsDHCP: true, DNSServers: []string{"192.168.1.1"}},
			{Name: "Ethernet", Description: "Realtek PCIe", Status: "Down", IsUp: false, IsDHCP: true},
		},
	}

	m := NewModel(backend, cfgPath, dnsPath)
	m = runCmd(t, m, m.loadAllCmd(""))

	if len(m.dnsList) == 0 {
		t.Fatal("expected default DNS presets loaded")
	}

	// Toggle Both Proxies ON with 'p'
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	m = runCmd(t, updated.(Model), cmd)
	if !m.proxyStatus.EnvEnabled || !m.proxyStatus.SystemEnabled {
		t.Fatalf("expected both proxies enabled, got %+v", m.proxyStatus)
	}

	// Apply first DNS preset (Cloudflare 1.1.1.1) with Enter
	updated, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = runCmd(t, updated.(Model), cmd)
	if backend.adapters[0].IsDHCP || len(backend.adapters[0].DNSServers) == 0 || backend.adapters[0].DNSServers[0] != "1.1.1.1" {
		t.Fatalf("expected Cloudflare DNS applied to Wi-Fi, got %+v", backend.adapters[0])
	}

	// Reset to DHCP with 'd'
	updated, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = runCmd(t, updated.(Model), cmd)
	if !backend.adapters[0].IsDHCP {
		t.Fatalf("expected DHCP reset, got %+v", backend.adapters[0])
	}

	// Verify View renders key panels without panicking.
	view := m.View()
	for _, want := range []string{"NETCTL", "PROXY CONTROL", "NETWORK ADAPTER", "DNS PRESETS", "Cloudflare"} {
		if !strings.Contains(view, want) {
			t.Errorf("expected rendered View to contain %q", want)
		}
	}
}
