package systemvpn

import (
	"encoding/base64"
	"strings"
	"testing"
)

func testConfig() string {
	key := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", 32)))
	return "[Interface]\nPrivateKey=" + key + "\nAddress=10.82.0.2/32\nDNS=192.0.2.53\nMTU=1280\n" +
		"[Peer]\nPublicKey=" + key + "\nAllowedIPs=0.0.0.0/0\nEndpoint=127.0.0.1:9000\nPersistentKeepalive=25"
}

func TestConfigOnlyAcceptsLoopbackFullTunnel(t *testing.T) {
	conf := testConfig()
	cfg, err := parseConfig(conf, []string{"198.51.100.53"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.address != "10.82.0.2/32" || len(cfg.dns) != 1 || cfg.dns[0] != "198.51.100.53" ||
		!strings.Contains(cfg.wg, "Endpoint=127.0.0.1:9000\n") || strings.Contains(cfg.wg, "DNS=") {
		t.Fatalf("unexpected address, DNS or endpoint: %s %v", cfg.address, cfg.dns)
	}
	for _, invalid := range []string{
		"",
		strings.Replace(conf, "127.0.0.1", "192.0.2.20", 1),
		strings.Replace(conf, "0.0.0.0/0", "10.0.0.0/8", 1),
		strings.Replace(conf, "10.82.0.2/32", "2001:db8::2/128", 1),
		conf + "\nPostUp=touch /tmp/ignored",
		conf + "\nEndpoint=127.0.0.1:9001",
	} {
		if _, err := parseConfig(invalid, nil); err == nil {
			t.Fatal("accepted invalid configuration")
		}
	}
}
