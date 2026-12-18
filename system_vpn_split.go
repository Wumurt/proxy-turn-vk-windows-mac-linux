package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"time"

	"wdtt/internal/systemvpn"
)

func lookupIPv4UsingDNS(ctx context.Context, host, server string) ([]netip.Addr, error) {
	if server == "" {
		return net.DefaultResolver.LookupNetIP(ctx, "ip4", host)
	}
	dialer := net.Dialer{Timeout: 1500 * time.Millisecond}
	resolver := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return dialer.DialContext(ctx, network, net.JoinHostPort(server, "53"))
	}}
	return resolver.LookupNetIP(ctx, "ip4", host)
}

func resolveSplitRules(ctx context.Context, cfg Config, lookup func(context.Context, string) ([]netip.Addr, error)) (*systemvpn.SplitConfig, error) {
	policy := cfg.RoutingDefault
	if policy == "" {
		policy = PolicyProxy
	}
	if policy != PolicyProxy && policy != PolicyDirect {
		return nil, errors.New("для системного VPN выберите трафик по умолчанию: proxy (ЧС) или direct (БС)")
	}
	plan := &systemvpn.SplitConfig{Default: policy}
	seen := make(map[netip.Prefix]bool)
	resolved := make(map[string][]netip.Addr)
	for _, rule := range cfg.Rulesets {
		if !rule.Enable {
			continue
		}
		kind, value := parseRule(rule.Rule)
		value = strings.TrimSpace(value)
		var prefixes []netip.Prefix
		switch kind {
		case "ip":
			addr, err := netip.ParseAddr(value)
			if err != nil || !addr.Is4() {
				return nil, fmt.Errorf("системному VPN нужен IPv4-адрес: %s", rule.Rule)
			}
			prefixes = []netip.Prefix{netip.PrefixFrom(addr, 32)}
		case "cidr":
			prefix, err := netip.ParsePrefix(value)
			if err != nil || !prefix.Addr().Is4() {
				return nil, fmt.Errorf("системному VPN нужна IPv4-подсеть: %s", rule.Rule)
			}
			prefixes = []netip.Prefix{prefix.Masked()}
		case "domain", "domain-suffix":
			host := strings.TrimSuffix(strings.ToLower(value), ".")
			names := []string{host}
			if kind == "domain-suffix" && !strings.HasPrefix(host, "www.") {
				names = append(names, "www."+host)
			}
			var lastErr error
			for _, name := range names {
				ips, ok := resolved[name]
				if !ok {
					ips, lastErr = lookup(ctx, name)
					resolved[name] = ips
				}
				for _, addr := range ips {
					if addr.Is4() {
						prefixes = append(prefixes, netip.PrefixFrom(addr, 32))
					}
				}
			}
			if len(prefixes) == 0 {
				if lastErr == nil {
					lastErr = errors.New("нет IPv4-адресов")
				}
				return nil, fmt.Errorf("системная маршрутизация: %s: %w", host, lastErr)
			}
		default:
			return nil, fmt.Errorf("правило %q доступно в прокси; для системного VPN используйте domain, domain-suffix, ip или cidr", rule.Rule)
		}
		for _, prefix := range prefixes {
			if seen[prefix] {
				continue
			}
			seen[prefix] = true
			policy := rule.Policy
			if !validPolicy(policy) {
				return nil, fmt.Errorf("неизвестная политика правила %q", rule.Rule)
			}
			plan.Rules = append(plan.Rules, systemvpn.SplitRule{Prefix: prefix, Policy: policy})
			if len(plan.Rules) > systemvpn.MaxSplitRoutes {
				return nil, fmt.Errorf("системный VPN поддерживает до %d IPv4-маршрутов", systemvpn.MaxSplitRoutes)
			}
		}
	}
	return plan, nil
}
