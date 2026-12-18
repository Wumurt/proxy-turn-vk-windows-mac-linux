package main

import (
	"reflect"
	"testing"
)

func TestResolvedDNSAvoidsVPNAndStubs(t *testing.T) {
	got := resolvedDNSServers("Global: 127.0.0.53\n" +
		"Link 2 (eth0): 192.0.2.53 192.0.2.53 2001:db8::53 fe80::1%eth0\n" +
		"Link 7 (windtt-wg): 198.51.100.53\nLink 8 (dummy0): ::\n")
	if want := []string{"192.0.2.53", "2001:db8::53"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("underlay DNS = %v, want %v", got, want)
	}
}
