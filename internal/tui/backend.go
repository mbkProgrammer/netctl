package tui

import (
	"time"

	"netctl/internal/config"
	"netctl/internal/syswin"
)

// SystemBackend abstracts OS-level operations so the TUI can be cleanly tested.
type SystemBackend interface {
	IsAdmin() bool
	RelaunchAsAdmin() error
	GetProxyStatus() (syswin.ProxyStatus, error)
	SetEnvProxy(enable bool, cfg config.ProxyConfig) error
	SetSystemProxy(enable bool, cfg config.ProxyConfig) error
	SetBothProxies(enable bool, cfg config.ProxyConfig) error
	ListAdapters() ([]syswin.NetworkAdapter, error)
	SetDNS(adapterName, primary, secondary string) error
	SetDHCP(adapterName string) error
	FlushDNS() error
	ProbeDNSLatency(ip string, timeout time.Duration) (time.Duration, error)
}

// WindowsBackend delegates directly to internal/syswin.
type WindowsBackend struct{}

func (WindowsBackend) IsAdmin() bool { return syswin.IsAdmin() }
func (WindowsBackend) RelaunchAsAdmin() error { return syswin.RelaunchAsAdmin() }
func (WindowsBackend) GetProxyStatus() (syswin.ProxyStatus, error) { return syswin.GetProxyStatus() }
func (WindowsBackend) SetEnvProxy(enable bool, cfg config.ProxyConfig) error {
	return syswin.SetEnvProxy(enable, cfg)
}
func (WindowsBackend) SetSystemProxy(enable bool, cfg config.ProxyConfig) error {
	return syswin.SetSystemProxy(enable, cfg)
}
func (WindowsBackend) SetBothProxies(enable bool, cfg config.ProxyConfig) error {
	return syswin.SetBothProxies(enable, cfg)
}
func (WindowsBackend) ListAdapters() ([]syswin.NetworkAdapter, error) {
	return syswin.ListAdapters()
}
func (WindowsBackend) SetDNS(adapterName, primary, secondary string) error {
	return syswin.SetDNS(adapterName, primary, secondary)
}
func (WindowsBackend) SetDHCP(adapterName string) error { return syswin.SetDHCP(adapterName) }
func (WindowsBackend) FlushDNS() error                  { return syswin.FlushDNS() }
func (WindowsBackend) ProbeDNSLatency(ip string, timeout time.Duration) (time.Duration, error) {
	return syswin.ProbeDNSLatency(ip, timeout)
}
