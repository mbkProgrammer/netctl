//go:build windows

package syswin

import "testing"

func TestReadOnlySystemInspection(t *testing.T) {
	st, err := GetProxyStatus()
	if err != nil {
		t.Fatalf("GetProxyStatus failed: %v", err)
	}
	t.Logf("ProxyStatus: EnvEnabled=%v SystemEnabled=%v SystemServer=%q", st.EnvEnabled, st.SystemEnabled, st.SystemServer)

	adapters, err := ListAdapters()
	if err != nil {
		t.Fatalf("ListAdapters failed: %v", err)
	}
	if len(adapters) == 0 {
		t.Log("Warning: no non-loopback adapters returned")
	}
	for _, a := range adapters {
		t.Logf("Adapter: %q (%s) Up=%v DHCP=%v DNS=%v", a.Name, a.Status, a.IsUp, a.IsDHCP, a.DNSServers)
	}

	t.Logf("IsAdmin: %v", IsAdmin())
}
