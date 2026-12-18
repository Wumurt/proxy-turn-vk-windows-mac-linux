//go:build !linux

package main

import (
	"context"
	"net/netip"
)

func clientDNSArgs() []string { return nil }
func lookupSplitIPv4(ctx context.Context, host string) ([]netip.Addr, error) {
	return lookupIPv4UsingDNS(ctx, host, "")
}
