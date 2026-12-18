package systemvpn

import (
	"errors"
	"net/netip"
)

func ParseLAN(value string) (netip.Prefix, error) {
	prefix, err := netip.ParsePrefix(value)
	if err != nil || !prefix.Addr().Is4() || !prefix.Masked().Addr().IsGlobalUnicast() || prefix.Bits() == 0 {
		return netip.Prefix{}, errors.New("укажите IPv4-подсеть LAN, например 192.168.1.0/24")
	}
	return prefix.Masked(), nil
}
