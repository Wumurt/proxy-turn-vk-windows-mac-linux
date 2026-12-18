package systemvpn

import (
	"net/netip"
	"testing"
)

func TestLANRequiresDirectlyConnectedNetwork(t *testing.T) {
	raw := []byte(`[
		{"dst":"default","dev":"lan0","gateway":"192.168.1.1","scope":"global"},
		{"dst":"192.168.0.0/16","dev":"lan0","scope":"link","protocol":"kernel"},
		{"dst":"192.168.1.0/24","dev":"lan1","scope":"link","protocol":"kernel"},
		{"dst":"10.0.0.0/8","dev":"lan0","gateway":"192.168.1.1","scope":"link","protocol":"kernel"},
		{"dst":"128.0.0.0/1","dev":"wg0","scope":"link","protocol":"static"}
	]`)
	device, err := connectedLANDevice(netip.MustParsePrefix("192.168.1.0/24"), raw)
	if err != nil || device != "lan1" {
		t.Fatalf("LAN interface = %q, %v", device, err)
	}
	for _, invalid := range []string{"0.0.0.0/0", "2001:db8::/64", "224.0.0.0/4"} {
		if _, err := ParseLAN(invalid); err == nil {
			t.Fatalf("accepted %s as a LAN subnet", invalid)
		}
	}
	for _, routed := range []string{"192.0.0.0/8", "10.1.0.0/16", "172.20.0.0/16", "128.0.0.0/1"} {
		if _, err := connectedLANDevice(netip.MustParsePrefix(routed), raw); err == nil {
			t.Fatalf("accepted indirect or partial LAN route for %s", routed)
		}
	}
}
