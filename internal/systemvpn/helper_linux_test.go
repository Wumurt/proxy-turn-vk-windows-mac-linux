package systemvpn

import (
	"encoding/json"
	"net/netip"
	"testing"
)

func TestOwnershipPersistsSplitRoutesAndAcceptsLegacyLAN(t *testing.T) {
	plan := &SplitConfig{Default: "direct", Rules: []SplitRule{
		{Prefix: netip.MustParsePrefix("192.0.2.1/32"), Policy: "proxy"},
	}}
	raw, err := json.Marshal(ownership{UID: "1000", Split: plan})
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeOwnership(raw)
	if err != nil || got.UID != "1000" || got.Split == nil || len(got.Split.Rules) != 1 {
		t.Fatalf("decoded state: %+v, %v", got, err)
	}
	old, err := decodeOwnership([]byte(`{"Prefix":"192.168.1.0/24","Device":"eth0","Index":1}`))
	if err != nil || old.LAN == nil || old.LAN.Prefix.String() != "192.168.1.0/24" {
		t.Fatalf("legacy LAN: %+v, %v", old, err)
	}
}
