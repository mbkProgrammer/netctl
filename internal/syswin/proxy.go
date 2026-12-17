//go:build windows

package syswin

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"netctl/internal/config"
)

const (
	envRegistryPath      = `Environment`
	internetSettingsPath = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

	hwndBroadcast      = 0xffff
	wmSettingChange    = 0x001a
	smtoAbortIfHung    = 0x0002
	internetOptRefresh = 37
	internetOptChanged = 39
)

var (
	user32                = syscall.NewLazyDLL("user32.dll")
	procSendMessageTimout = user32.NewProc("SendMessageTimeoutW")

	wininet                = syscall.NewLazyDLL("wininet.dll")
	procInternetSetOptionW = wininet.NewProc("InternetSetOptionW")
)

// ProxyStatus captures the live Windows proxy state for both Env vars and WinINET System Proxy.
type ProxyStatus struct {
	// Environment variables (HKCU\Environment)
	EnvEnabled  bool
	HTTPProxy   string
	HTTPSProxy  string
	AllProxy    string
	ProxyActive string

	// Windows System Proxy (WinINET)
	SystemEnabled  bool
	SystemServer   string
	SystemOverride string
}

// GetProxyStatus reads the current environment and WinINET proxy settings from the Windows Registry.
func GetProxyStatus() (ProxyStatus, error) {
	var st ProxyStatus

	// 1. User environment variables (HKCU\Environment)
	envKey, err := registry.OpenKey(registry.CURRENT_USER, envRegistryPath, registry.QUERY_VALUE)
	if err == nil {
		defer envKey.Close()
		st.HTTPProxy = readRegString(envKey, "HTTP_PROXY")
		st.HTTPSProxy = readRegString(envKey, "HTTPS_PROXY")
		st.AllProxy = readRegString(envKey, "ALL_PROXY")
		st.ProxyActive = readRegString(envKey, "PROXY_ACTIVE")

		if st.ProxyActive != "" || st.HTTPProxy != "" || st.HTTPSProxy != "" || st.AllProxy != "" {
			st.EnvEnabled = true
		}
	} else if !errors.Is(err, registry.ErrNotExist) {
		return st, fmt.Errorf("failed reading HKCU\\Environment: %w", err)
	}

	// 2. Windows System Proxy (WinINET)
	inetKey, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsPath, registry.QUERY_VALUE)
	if err == nil {
		defer inetKey.Close()
		if val, _, err := inetKey.GetIntegerValue("ProxyEnable"); err == nil && val != 0 {
			st.SystemEnabled = true
		}
		st.SystemServer = readRegString(inetKey, "ProxyServer")
		st.SystemOverride = readRegString(inetKey, "ProxyOverride")
	} else if !errors.Is(err, registry.ErrNotExist) {
		return st, fmt.Errorf("failed reading Internet Settings: %w", err)
	}

	return st, nil
}

// SetEnvProxy enables or disables the user environment proxy variables (matching proxy-toggle.bat).
func SetEnvProxy(enable bool, cfg config.ProxyConfig) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, envRegistryPath, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return fmt.Errorf("cannot open HKCU\\Environment: %w", err)
	}
	defer key.Close()

	if enable {
		httpProxy := strings.TrimSpace(cfg.HTTPProxy)
		httpsProxy := strings.TrimSpace(cfg.HTTPSProxy)
		allProxy := strings.TrimSpace(cfg.AllProxy)

		if err := setOrDeleteRegString(key, "HTTP_PROXY", httpProxy); err != nil {
			return err
		}
		if err := setOrDeleteRegString(key, "HTTPS_PROXY", httpsProxy); err != nil {
			return err
		}
		if err := setOrDeleteRegString(key, "ALL_PROXY", allProxy); err != nil {
			return err
		}
		if err := key.SetStringValue("PROXY_ACTIVE", "1"); err != nil {
			return err
		}

		// Mirror to current process environment.
		_ = os.Setenv("HTTP_PROXY", httpProxy)
		_ = os.Setenv("HTTPS_PROXY", httpsProxy)
		_ = os.Setenv("ALL_PROXY", allProxy)
		_ = os.Setenv("PROXY_ACTIVE", "1")
	} else {
		for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "PROXY_ACTIVE"} {
			if err := deleteRegValueIfExists(key, name); err != nil {
				return err
			}
			_ = os.Unsetenv(name)
		}
	}

	broadcastEnvChange()
	return nil
}

// SetSystemProxy enables or disables the Windows WinINET system proxy and notifies running apps.
func SetSystemProxy(enable bool, cfg config.ProxyConfig) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, internetSettingsPath, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return fmt.Errorf("cannot open Internet Settings registry key: %w", err)
	}
	defer key.Close()

	if enable {
		server := strings.TrimSpace(cfg.SystemProxyServer)
		if server == "" {
			return errors.New("system proxy server cannot be empty")
		}
		if err := key.SetStringValue("ProxyServer", server); err != nil {
			return fmt.Errorf("failed setting ProxyServer: %w", err)
		}
		override := strings.TrimSpace(cfg.SystemProxyOverride)
		if override != "" {
			if err := key.SetStringValue("ProxyOverride", override); err != nil {
				return fmt.Errorf("failed setting ProxyOverride: %w", err)
			}
		}
		if err := key.SetDWordValue("ProxyEnable", 1); err != nil {
			return fmt.Errorf("failed enabling ProxyEnable: %w", err)
		}
	} else {
		if err := key.SetDWordValue("ProxyEnable", 0); err != nil {
			return fmt.Errorf("failed disabling ProxyEnable: %w", err)
		}
	}

	refreshWinINET()
	return nil
}

// SetBothProxies enables or disables both environment variables and Windows System Proxy.
func SetBothProxies(enable bool, cfg config.ProxyConfig) error {
	if err := SetEnvProxy(enable, cfg); err != nil {
		return err
	}
	if err := SetSystemProxy(enable, cfg); err != nil {
		return err
	}
	return nil
}

func readRegString(k registry.Key, name string) string {
	val, _, err := k.GetStringValue(name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(val)
}

func setOrDeleteRegString(k registry.Key, name, val string) error {
	if val == "" {
		return deleteRegValueIfExists(k, name)
	}
	return k.SetStringValue(name, val)
}

func deleteRegValueIfExists(k registry.Key, name string) error {
	err := k.DeleteValue(name)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}

func broadcastEnvChange() {
	envPtr, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return
	}
	var result uintptr
	_, _, _ = procSendMessageTimout.Call(
		hwndBroadcast,
		wmSettingChange,
		0,
		uintptr(unsafe.Pointer(envPtr)),
		smtoAbortIfHung,
		2000,
		uintptr(unsafe.Pointer(&result)),
	)
}

func refreshWinINET() {
	_, _, _ = procInternetSetOptionW.Call(0, internetOptChanged, 0, 0)
	_, _, _ = procInternetSetOptionW.Call(0, internetOptRefresh, 0, 0)
}
