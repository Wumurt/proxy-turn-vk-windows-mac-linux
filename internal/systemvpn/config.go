package systemvpn

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

const Interface = "windtt-wg"
const MaxRequest = 16384

// Request is exchanged over the privileged helper's stdin.
type Request struct {
	Action string       `json:"action"`
	Config string       `json:"config,omitempty"`
	DNS    []string     `json:"dns,omitempty"`
	LAN    string       `json:"lan,omitempty"`
	Split  *SplitConfig `json:"split,omitempty"`
}

type Reply struct {
	Error string `json:"error,omitempty"`
}

type config struct {
	address string
	mtu     string
	dns     []string
	wg      string
}

func parseConfig(text string, override []string) (config, error) {
	var cfg config
	if len(text) > MaxRequest || len(override) > 8 {
		return cfg, errors.New("слишком большой конфиг WireGuard")
	}
	fields := make(map[string]string)
	section := ""
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		switch line {
		case "[Interface]":
			if section != "" {
				return cfg, errors.New("повторная секция Interface")
			}
			section = "interface"
			continue
		case "[Peer]":
			if section != "interface" {
				return cfg, errors.New("ожидается один WireGuard peer")
			}
			section = "peer"
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		key = section + "." + strings.TrimSpace(key)
		switch key {
		case "interface.PrivateKey", "interface.Address", "interface.DNS", "interface.MTU",
			"peer.PublicKey", "peer.PresharedKey", "peer.AllowedIPs", "peer.Endpoint", "peer.PersistentKeepalive":
		default:
			return cfg, errors.New("неподдерживаемая настройка в конфиге WireGuard")
		}
		if !ok || fields[key] != "" || strings.TrimSpace(value) == "" {
			return cfg, errors.New("некорректная или повторная настройка WireGuard")
		}
		fields[key] = strings.TrimSpace(value)
	}

	privateKey := fields["interface.PrivateKey"]
	publicKey := fields["peer.PublicKey"]
	presharedKey := fields["peer.PresharedKey"]
	if !validKey(privateKey) || !validKey(publicKey) || (presharedKey != "" && !validKey(presharedKey)) {
		return cfg, errors.New("некорректный ключ WireGuard")
	}
	addr, err := netip.ParsePrefix(fields["interface.Address"])
	if err != nil || !addr.Addr().Is4() || !addr.Addr().IsGlobalUnicast() || addr.Bits() != 32 {
		return cfg, errors.New("ожидается один IPv4-адрес WireGuard с маской /32")
	}
	endpoint, err := netip.ParseAddrPort(fields["peer.Endpoint"])
	if err != nil || endpoint.Addr() != netip.AddrFrom4([4]byte{127, 0, 0, 1}) || endpoint.Port() == 0 {
		return cfg, errors.New("WireGuard endpoint должен указывать на локальный движок WinDTT")
	}
	if fields["peer.AllowedIPs"] != "0.0.0.0/0" {
		return cfg, errors.New("сервер должен разрешать весь IPv4-трафик (AllowedIPs = 0.0.0.0/0)")
	}
	mtu := 1280
	if value := fields["interface.MTU"]; value != "" {
		mtu, err = strconv.Atoi(value)
		if err != nil || mtu < 576 || mtu > 9000 {
			return cfg, errors.New("некорректный MTU WireGuard")
		}
	}
	keepalive := 0
	if value := fields["peer.PersistentKeepalive"]; value != "" {
		keepalive, err = strconv.Atoi(value)
		if err != nil || keepalive < 0 || keepalive > 65535 {
			return cfg, errors.New("некорректный PersistentKeepalive")
		}
	}

	dns := override
	if len(dns) == 0 && fields["interface.DNS"] != "" {
		dns = strings.Split(fields["interface.DNS"], ",")
	}
	for _, value := range dns {
		dnsAddr, err := netip.ParseAddr(strings.TrimSpace(value))
		if err != nil || !dnsAddr.Is4() || !dnsAddr.IsGlobalUnicast() {
			return cfg, errors.New("системному VPN требуются доступные через туннель IPv4 DNS-серверы")
		}
		cfg.dns = append(cfg.dns, dnsAddr.String())
	}
	if len(cfg.dns) == 0 || len(cfg.dns) > 8 {
		return cfg, errors.New("укажите от одного до восьми IPv4 DNS-серверов")
	}
	cfg.address = addr.String()
	cfg.mtu = strconv.Itoa(mtu)
	cfg.wg = fmt.Sprintf("[Interface]\nPrivateKey=%s\n[Peer]\nPublicKey=%s\nAllowedIPs=0.0.0.0/0\nEndpoint=%s\nPersistentKeepalive=%d\n",
		privateKey, publicKey, endpoint, keepalive)
	if presharedKey != "" {
		cfg.wg += "PresharedKey=" + presharedKey + "\n"
	}
	return cfg, nil
}

func validKey(key string) bool {
	raw, err := base64.StdEncoding.Strict().DecodeString(key)
	return err == nil && len(raw) == 32 && base64.StdEncoding.EncodeToString(raw) == key && rawKeyIsSet(raw)
}

func rawKeyIsSet(raw []byte) bool {
	for _, b := range raw {
		if b != 0 {
			return true
		}
	}
	return false
}
