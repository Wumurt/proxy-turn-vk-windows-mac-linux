package main

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"reflect"
	"strings"
	"testing"

	"wdtt/internal/systemvpn"
)

func TestSystemVPNLauncherUsesSavedRoutingRules(t *testing.T) {
	launcher, err := os.ReadFile("build/linux/windtt-vpn.desktop")
	if err != nil {
		t.Fatal(err)
	}
	var args []string
	for _, line := range strings.Split(string(launcher), "\n") {
		if command, ok := strings.CutPrefix(line, "Exec=windtt "); ok {
			args = strings.Fields(command)
			break
		}
	}
	enabled, lan, split, err := systemVPNOptions(args)
	if !enabled || lan != "" || !split || err != nil {
		t.Fatalf("launcher arguments %q: VPN=%t LAN=%q split=%t err=%v", args, enabled, lan, split, err)
	}
	cfg := Config{RoutingDefault: "proxy", Rulesets: []RulesetConfig{
		{Rule: "cidr:192.168.1.0/24", Policy: "direct", Enable: true},
	}}
	plan, err := resolveSplitRules(context.Background(), cfg, nil)
	want := &systemvpn.SplitConfig{Default: "proxy", Rules: []systemvpn.SplitRule{
		{Prefix: netip.MustParsePrefix("192.168.1.0/24"), Policy: "direct"},
	}}
	if err != nil || !reflect.DeepEqual(plan, want) {
		t.Fatalf("launcher routing plan = %+v, %v; want %+v", plan, err, want)
	}
}

func TestResolveSplitRulesUsesFirstMatchingIPv4(t *testing.T) {
	cfg := Config{RoutingDefault: "direct", Rulesets: []RulesetConfig{
		{Rule: "domain-suffix:example.org", Policy: "proxy", Enable: true},
		{Rule: "ip:192.0.2.1", Policy: "block", Enable: true},
		{Rule: "cidr:198.51.100.0/24", Policy: "block", Enable: true},
		{Rule: "keyword:ignored", Policy: "direct", Enable: false},
	}}
	lookup := func(_ context.Context, host string) ([]netip.Addr, error) {
		if host == "example.org" {
			return []netip.Addr{netip.MustParseAddr("192.0.2.1")}, nil
		}
		return nil, errors.New("no www entry")
	}
	plan, err := resolveSplitRules(context.Background(), cfg, lookup)
	if err != nil {
		t.Fatal(err)
	}
	want := &systemvpn.SplitConfig{Default: "direct", Rules: []systemvpn.SplitRule{
		{Prefix: netip.MustParsePrefix("192.0.2.1/32"), Policy: "proxy"},
		{Prefix: netip.MustParsePrefix("198.51.100.0/24"), Policy: "block"},
	}}
	if !reflect.DeepEqual(plan, want) {
		t.Fatalf("plan = %+v, want %+v", plan, want)
	}
}
