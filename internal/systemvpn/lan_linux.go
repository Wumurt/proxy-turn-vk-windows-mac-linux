package systemvpn

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
)

const lanTable = "28079"
const lanPref = "28079"

type lanRoute struct {
	Prefix netip.Prefix
	Device string
	Index  int
}

func (n *network) findLAN(value string) (*lanRoute, error) {
	prefix, err := ParseLAN(value)
	if err != nil {
		return nil, err
	}
	raw, err := n.run(call(ipTool, "-j", "-4", "route", "show", "table", "main"))
	if err != nil {
		return nil, err
	}
	device, err := connectedLANDevice(prefix, raw)
	if err != nil {
		return nil, err
	}
	iface, err := net.InterfaceByName(device)
	if err != nil {
		return nil, err
	}
	if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagBroadcast == 0 || iface.Flags&net.FlagPointToPoint != 0 {
		return nil, errors.New("для исключения LAN нужен активный локальный интерфейс")
	}
	addresses, err := iface.Addrs()
	if err != nil {
		return nil, err
	}
	for _, address := range addresses {
		connected, err := netip.ParsePrefix(address.String())
		if err == nil && connected.Addr().Is4() && connected.Bits() > 0 &&
			connected.Bits() <= prefix.Bits() && connected.Contains(prefix.Addr()) {
			return &lanRoute{Prefix: prefix, Device: device, Index: iface.Index}, nil
		}
	}
	return nil, fmt.Errorf("подсеть %s не совпадает с IPv4-сетью интерфейса %s", prefix, device)
}

func connectedLANDevice(prefix netip.Prefix, raw []byte) (string, error) {
	var routes []struct {
		Dst      string
		Dev      string
		Scope    string
		Type     string
		Gateway  string
		Protocol string
	}
	if err := json.Unmarshal(raw, &routes); err != nil {
		return "", err
	}
	bits := -1
	device := ""
	for _, route := range routes {
		if route.Dev == "" || route.Dev == Interface || route.Scope != "link" || route.Protocol != "kernel" ||
			route.Gateway != "" || (route.Type != "" && route.Type != "unicast") {
			continue
		}
		connected, err := netip.ParsePrefix(route.Dst)
		if err != nil || !connected.Addr().Is4() || connected.Bits() <= 0 ||
			!connected.Contains(prefix.Addr()) || connected.Bits() > prefix.Bits() {
			continue
		}
		if connected.Bits() < bits {
			continue
		}
		if connected.Bits() > bits {
			device, bits = route.Dev, connected.Bits()
		} else if device != route.Dev {
			// A more specific connected route can still disambiguate this
			// network. Keep the highest matching prefix length as we scan.
			device = ""
		}
	}
	if device == "" {
		return "", fmt.Errorf("подсеть %s должна быть напрямую подключена к одному интерфейсу", prefix)
	}
	return device, nil
}

func (l *lanRoute) route(action string) command {
	return call(ipTool, "-4", "route", action, l.Prefix.String(), "dev", l.Device, "scope", "link", "table", lanTable)
}

func (l *lanRoute) rule(action string) command {
	return call(ipTool, "-4", "rule", action, "pref", lanPref, "to", l.Prefix.String(), "lookup", lanTable)
}

func (l *lanRoute) firewallRule() string {
	return fmt.Sprintf("add rule inet %s output ip daddr %s oif %d accept\n", firewall, l.Prefix, l.Index)
}
