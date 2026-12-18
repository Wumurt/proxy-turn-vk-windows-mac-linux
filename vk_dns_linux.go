package main

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"time"

	"wdtt/internal/systemvpn"
)

func clientDNSArgs() []string {
	servers := linuxNetworkDNSServers()
	if len(servers) == 0 {
		return []string{"-go-dns", "doh-yandex"}
	}
	return []string{"-go-dns", "operator", "-dns-fallback", strings.Join(servers, ",")}
}

func linuxNetworkDNSServers() []string {
	ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
	defer cancel()
	paths := []string{"/etc/resolv.conf"}
	if data, err := exec.CommandContext(ctx, "/usr/bin/resolvectl", "dns").Output(); err == nil {
		if servers := resolvedDNSServers(string(data)); len(servers) != 0 {
			return servers
		}
	} else {
		paths = append(paths, "/run/systemd/resolve/resolv.conf")
	}
	// A resolved stub points back at the daemon. During reconnect that can
	// depend on the very WireGuard interface we are trying to restore.
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var values []string
		for _, line := range strings.Split(string(data), "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 2 && fields[0] == "nameserver" {
				values = append(values, fields[1])
			}
		}
		if servers := usableNetworkDNS(values); len(servers) != 0 {
			return servers
		}
	}
	return nil
}

func resolvedDNSServers(data string) []string {
	var values []string
	for _, line := range strings.Split(data, "\n") {
		label, addrs, ok := strings.Cut(line, ":")
		if !ok || strings.HasSuffix(label, " ("+systemvpn.Interface+")") {
			continue
		}
		if label == "Global" || strings.HasPrefix(label, "Link ") {
			values = append(values, strings.Fields(addrs)...)
		}
	}
	return usableNetworkDNS(values)
}

func usableNetworkDNS(values []string) []string {
	seen := make(map[netip.Addr]bool)
	var servers []string
	for _, value := range values {
		addr, err := netip.ParseAddr(value)
		if err != nil {
			continue
		}
		addr = addr.Unmap()
		if seen[addr] || !addr.IsGlobalUnicast() || addr.Zone() != "" {
			continue
		}
		servers = append(servers, addr.String())
		seen[addr] = true
		if len(servers) == 4 {
			break
		}
	}
	return servers
}

func lookupSplitIPv4(ctx context.Context, host string) ([]netip.Addr, error) {
	servers := linuxNetworkDNSServers()
	if len(servers) == 0 {
		return lookupIPv4UsingDNS(ctx, host, "")
	}
	var lastErr error
	for _, server := range servers {
		ips, err := lookupIPv4UsingDNS(ctx, host, server)
		if err == nil && len(ips) > 0 {
			return ips, nil
		}
		lastErr = err
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New("DNS текущей сети не вернул IPv4-адрес")
}
