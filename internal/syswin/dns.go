//go:build windows

package syswin

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand"
	"net"
	"os/exec"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const tcpipInterfacesPath = `SYSTEM\CurrentControlSet\Services\Tcpip\Parameters\Interfaces`

// NetworkAdapter describes a Windows network interface and its IPv4 DNS configuration.
type NetworkAdapter struct {
	Name        string   // Friendly name (e.g. "Wi-Fi", "Ethernet") used by netsh
	Description string   // Hardware/driver description
	GUID        string   // Adapter GUID used in Registry
	Status      string   // "Up", "Down", etc.
	IsUp        bool
	IsDHCP      bool
	DNSServers  []string // IPv4 DNS servers currently active or configured
}

// ListAdapters enumerates Windows IPv4 network adapters and their DNS settings via native Win32 APIs.
func ListAdapters() ([]NetworkAdapter, error) {
	flags := uint32(windows.GAA_FLAG_SKIP_ANYCAST | windows.GAA_FLAG_SKIP_MULTICAST)
	var size uint32 = 16 * 1024
	buf := make([]byte, size)

	for attempt := 0; attempt < 3; attempt++ {
		err := windows.GetAdaptersAddresses(
			windows.AF_UNSPEC,
			flags,
			0,
			(*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])),
			&size,
		)
		if err == nil {
			break
		}
		if errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) {
			buf = make([]byte, size)
			continue
		}
		return nil, fmt.Errorf("GetAdaptersAddresses failed: %w", err)
	}

	var adapters []NetworkAdapter
	for aa := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])); aa != nil; aa = aa.Next {
		if aa.IfType == windows.IF_TYPE_SOFTWARE_LOOPBACK {
			continue
		}
		friendly := strings.TrimSpace(windows.UTF16PtrToString(aa.FriendlyName))
		if friendly == "" {
			continue
		}
		desc := strings.TrimSpace(windows.UTF16PtrToString(aa.Description))
		guid := strings.TrimSpace(windows.BytePtrToString(aa.AdapterName))

		var ipv4DNS []string
		for dns := aa.FirstDnsServerAddress; dns != nil; dns = dns.Next {
			if dns.Address.Sockaddr == nil {
				continue
			}
			if dns.Address.Sockaddr.Addr.Family == windows.AF_INET {
				sa := (*windows.RawSockaddrInet4)(unsafe.Pointer(dns.Address.Sockaddr))
				ip := net.IPv4(sa.Addr[0], sa.Addr[1], sa.Addr[2], sa.Addr[3]).String()
				ipv4DNS = appendUnique(ipv4DNS, ip)
			}
		}

		isDHCP, regStaticDNS := readInterfaceDNSMode(guid)
		if len(ipv4DNS) == 0 && len(regStaticDNS) > 0 {
			ipv4DNS = regStaticDNS
		}

		isUp := aa.OperStatus == windows.IfOperStatusUp
		adapters = append(adapters, NetworkAdapter{
			Name:        friendly,
			Description: desc,
			GUID:        guid,
			Status:      operStatusString(aa.OperStatus),
			IsUp:        isUp,
			IsDHCP:      isDHCP,
			DNSServers:  ipv4DNS,
		})
	}

	sort.Slice(adapters, func(i, j int) bool {
		if adapters[i].IsUp != adapters[j].IsUp {
			return adapters[i].IsUp
		}
		vi, vj := isVirtualAdapter(adapters[i]), isVirtualAdapter(adapters[j])
		if vi != vj {
			return !vi
		}
		hi, hj := len(adapters[i].DNSServers) > 0, len(adapters[j].DNSServers) > 0
		if hi != hj {
			return hi
		}
		return strings.ToLower(adapters[i].Name) < strings.ToLower(adapters[j].Name)
	})

	return adapters, nil
}

func isVirtualAdapter(a NetworkAdapter) bool {
	name := strings.ToLower(a.Name)
	desc := strings.ToLower(a.Description)
	for _, kw := range []string{"vethernet", "hyper-v", "wsl", "vmware", "virtualbox", "docker", "loopback"} {
		if strings.Contains(name, kw) || strings.Contains(desc, kw) {
			return true
		}
	}
	return false
}

func readInterfaceDNSMode(guid string) (isDHCP bool, staticServers []string) {
	if guid == "" {
		return true, nil
	}
	keyPath := tcpipInterfacesPath + `\` + guid
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, keyPath, registry.QUERY_VALUE)
	if err != nil {
		return true, nil
	}
	defer key.Close()

	ns := readRegString(key, "NameServer")
	if ns == "" {
		return true, nil
	}
	parts := strings.FieldsFunc(ns, func(r rune) bool {
		return r == ',' || r == ' ' || r == ';'
	})
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if ip := net.ParseIP(p); ip != nil && ip.To4() != nil {
			staticServers = appendUnique(staticServers, ip.To4().String())
		}
	}
	return len(staticServers) == 0, staticServers
}

func operStatusString(status uint32) string {
	switch status {
	case windows.IfOperStatusUp:
		return "Up"
	case windows.IfOperStatusDown:
		return "Down"
	case windows.IfOperStatusDormant:
		return "Dormant"
	case windows.IfOperStatusNotPresent:
		return "NotPresent"
	default:
		return "Other"
	}
}

func appendUnique(list []string, item string) []string {
	for _, existing := range list {
		if existing == item {
			return list
		}
	}
	return append(list, item)
}

// SetDNS configures static IPv4 DNS servers on the given adapter using netsh.
// Requires Administrator privileges on Windows.
func SetDNS(adapterName, primary, secondary string) error {
	if !IsAdmin() {
		return errors.New("changing DNS requires Administrator privileges (press 'u' to relaunch as Admin)")
	}
	adapterName = strings.TrimSpace(adapterName)
	primary = strings.TrimSpace(primary)
	secondary = strings.TrimSpace(secondary)

	if adapterName == "" {
		return errors.New("no network adapter selected")
	}
	if primary == "" {
		return errors.New("primary DNS cannot be empty")
	}

	out, err := runHiddenCmd(
		"netsh",
		"interface", "ipv4", "set", "dnsservers",
		"name="+adapterName,
		"source=static",
		"address="+primary,
		"validate=no",
	)
	if err != nil {
		return formatNetshError("set primary DNS", out, err)
	}

	if secondary != "" {
		out, err = runHiddenCmd(
			"netsh",
			"interface", "ipv4", "add", "dnsservers",
			"name="+adapterName,
			"address="+secondary,
			"index=2",
			"validate=no",
		)
		if err != nil {
			return formatNetshError("add secondary DNS", out, err)
		}
	}

	return nil
}

// SetDHCP resets IPv4 DNS servers on the given adapter back to Automatic (DHCP).
// Requires Administrator privileges on Windows.
func SetDHCP(adapterName string) error {
	if !IsAdmin() {
		return errors.New("changing DNS requires Administrator privileges (press 'u' to relaunch as Admin)")
	}
	adapterName = strings.TrimSpace(adapterName)
	if adapterName == "" {
		return errors.New("no network adapter selected")
	}

	out, err := runHiddenCmd(
		"netsh",
		"interface", "ipv4", "set", "dnsservers",
		"name="+adapterName,
		"source=dhcp",
	)
	if err != nil {
		return formatNetshError("reset DNS to DHCP", out, err)
	}
	return nil
}

// FlushDNS runs ipconfig /flushdns to clear the local Windows DNS resolver cache.
func FlushDNS() error {
	out, err := runHiddenCmd("ipconfig", "/flushdns")
	if err != nil {
		return formatNetshError("flush DNS cache", out, err)
	}
	return nil
}

// ProbeDNSLatency sends a lightweight UDP DNS query (example.com A record) to ip:53 and measures RTT.
func ProbeDNSLatency(ip string, timeout time.Duration) (time.Duration, error) {
	conn, err := net.DialTimeout("udp", net.JoinHostPort(ip, "53"), timeout)
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	_ = conn.SetDeadline(time.Now().Add(timeout))

	txID := uint16(rand.Intn(65535))
	query := buildDNSQuery(txID)

	start := time.Now()
	if _, err := conn.Write(query); err != nil {
		return 0, err
	}

	resp := make([]byte, 512)
	n, err := conn.Read(resp)
	elapsed := time.Since(start)
	if err != nil {
		return 0, err
	}
	if n < 12 || binary.BigEndian.Uint16(resp[:2]) != txID {
		return 0, errors.New("invalid DNS response")
	}
	return elapsed, nil
}

func buildDNSQuery(txID uint16) []byte {
	var buf bytes.Buffer
	// Header: ID, Flags (RD=1 -> 0x0100), QDCOUNT=1, ANCOUNT=0, NSCOUNT=0, ARCOUNT=0
	_ = binary.Write(&buf, binary.BigEndian, txID)
	_ = binary.Write(&buf, binary.BigEndian, uint16(0x0100))
	_ = binary.Write(&buf, binary.BigEndian, uint16(1))
	_ = binary.Write(&buf, binary.BigEndian, uint16(0))
	_ = binary.Write(&buf, binary.BigEndian, uint16(0))
	_ = binary.Write(&buf, binary.BigEndian, uint16(0))
	// Question: example.com
	buf.Write([]byte{7})
	buf.WriteString("example")
	buf.Write([]byte{3})
	buf.WriteString("com")
	buf.WriteByte(0)
	// QTYPE=A (1), QCLASS=IN (1)
	_ = binary.Write(&buf, binary.BigEndian, uint16(1))
	_ = binary.Write(&buf, binary.BigEndian, uint16(1))
	return buf.Bytes()
}

func runHiddenCmd(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func formatNetshError(action, output string, err error) error {
	cleaned := strings.TrimSpace(strings.ReplaceAll(output, "\r\n", " "))
	if cleaned != "" {
		return fmt.Errorf("%s failed: %s", action, cleaned)
	}
	return fmt.Errorf("%s failed: %w", action, err)
}
