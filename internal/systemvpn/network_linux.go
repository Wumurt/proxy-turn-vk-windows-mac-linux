package systemvpn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	ipTool      = "/usr/sbin/ip"
	nftTool     = "/usr/sbin/nft"
	wgTool      = "/usr/bin/wg"
	resolveTool = "/usr/bin/resolvectl"
	firewall    = "windtt_vpn"
	routeTable  = "28081"
	bypassPref  = "28080"
	vpnPref     = "28081"
)

type command struct {
	path  string
	args  []string
	input string
}

func call(path string, args ...string) command {
	return command{path: path, args: args}
}

type network struct {
	run     func(command) ([]byte, error)
	claim   func(*lanRoute, *SplitConfig) error
	release func() error
	undo    []command
	guard   bool
	owned   bool
	split   *SplitConfig
}

func runCommand(spec command) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, spec.path, spec.args...)
	cmd.Env = []string{"PATH=/usr/bin:/usr/sbin", "LC_ALL=C"}
	cmd.Stdin = strings.NewReader(spec.input)
	output, err := cmd.CombinedOutput()
	if err != nil {
		if spec.path == wgTool {
			// A rejected WireGuard configuration may contain a private key.
			return nil, fmt.Errorf("wg setconf: %w", err)
		}
		return nil, fmt.Errorf("%s %s: %w: %s", spec.path, strings.Join(spec.args, " "), err, strings.TrimSpace(string(output)))
	}
	return output, nil
}

func (n *network) available(withLAN, withSplit bool) error {
	var links []struct {
		Name string `json:"ifname"`
	}
	output, err := n.run(call(ipTool, "-j", "link", "show"))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(output, &links); err != nil {
		return err
	}
	for _, link := range links {
		if link.Name == Interface {
			return errors.New("имя интерфейса системного VPN уже используется")
		}
	}
	var rules struct {
		Entries []struct {
			Table struct {
				Family string
				Name   string
			}
		} `json:"nftables"`
	}
	output, err = n.run(call(nftTool, "-j", "list", "tables"))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(output, &rules); err != nil {
		return err
	}
	for _, entry := range rules.Entries {
		if entry.Table.Family == "inet" && entry.Table.Name == firewall {
			return errors.New("имя таблицы nftables системного VPN уже используется")
		}
	}
	var entries []struct {
		Priority json.RawMessage
		Table    json.RawMessage
	}
	for _, family := range []string{"-4", "-6"} {
		for _, args := range [][]string{{"rule", "show"}, {"route", "show", "table", "all"}} {
			output, err := n.run(call(ipTool, append([]string{"-j", "-N", family}, args...)...))
			if err != nil {
				return err
			}
			entries = nil
			if err := json.Unmarshal(output, &entries); err != nil {
				return err
			}
			for _, entry := range entries {
				priority := strings.Trim(string(entry.Priority), "\"")
				table := strings.Trim(string(entry.Table), "\"")
				if priority == bypassPref || priority == vpnPref || table == routeTable ||
					(withLAN && (priority == lanPref || table == lanTable)) || (withSplit && isSplitPriority(priority)) {
					return errors.New("таблица или приоритеты системного VPN уже используются")
				}
			}
		}
	}
	return nil
}

func (n *network) install(apply, undo command) error {
	if _, err := n.run(apply); err != nil {
		return err
	}
	n.undo = append(n.undo, undo)
	return nil
}

func (n *network) protect(allowLAN string, split *SplitConfig) (err error) {
	if n.guard {
		return nil
	}
	if len(n.undo) != 0 {
		return errors.New("сначала отключите прежнюю системную маршрутизацию")
	}
	if err := split.validate(); err != nil {
		return err
	}
	var lan *lanRoute
	if allowLAN != "" {
		lan, err = n.findLAN(allowLAN)
		if err != nil {
			return err
		}
	}
	if err := n.available(lan != nil, split != nil); err != nil {
		return err
	}
	if n.claim != nil {
		if err := n.claim(lan, split); err != nil {
			return err
		}
		n.owned = true
	}

	// Blocking first and removing the firewall last keeps traffic off the
	// physical path during both configuration and partial rollback.
	defer func() {
		if err != nil {
			err = errors.Join(err, n.stop())
		}
	}()
	mark := strconv.Itoa(socketMark)
	rules := fmt.Sprintf(
		"create table inet %s\n"+
			"add chain inet %[1]s output { type filter hook output priority filter; policy accept; }\n"+
			"add rule inet %[1]s output oifname \"lo\" accept\n"+
			"add rule inet %[1]s output meta mark %[2]s accept\n"+
			"add rule inet %[1]s output udp sport 68 udp dport 67 ip daddr 255.255.255.255 accept\n"+
			"add rule inet %[1]s output ip6 hoplimit 255 icmpv6 type { nd-router-solicit, nd-neighbor-solicit, nd-neighbor-advert } accept\n",
		firewall, mark)
	if lan != nil {
		rules += lan.firewallRule()
	}
	if split != nil {
		rules += split.firewallRules()
	} else {
		rules += fmt.Sprintf("add rule inet %s output oifname %q meta nfproto ipv4 accept\n", firewall, Interface)
	}
	rules += fmt.Sprintf("add rule inet %s output counter reject with icmpx type admin-prohibited\n", firewall)
	if err := n.install(command{path: nftTool, args: []string{"-f", "-"}, input: rules},
		call(nftTool, "delete", "table", "inet", firewall)); err != nil {
		return err
	}
	if err := n.install(call(ipTool, "link", "add", "dev", Interface, "type", "wireguard"),
		call(ipTool, "link", "delete", "dev", Interface)); err != nil {
		return err
	}
	// Before we have a peer, WireGuard drops packets internally. Keeping a
	// unicast route lets loose IPv4 rp_filter accept replies to marked
	// bootstrap sockets, whereas an unreachable route drops those replies.
	if _, err := n.run(call(ipTool, "link", "set", "dev", Interface, "up")); err != nil {
		return err
	}
	if err := n.install(call(ipTool, "-4", "route", "add", "default", "dev", Interface, "table", routeTable, "metric", "10"),
		call(ipTool, "-4", "route", "del", "default", "dev", Interface, "table", routeTable, "metric", "10")); err != nil {
		return err
	}
	for _, family := range []string{"-4", "-6"} {
		entries := [][]string{
			{"rule", "", "pref", bypassPref, "fwmark", mark, "lookup", "main"},
		}
		if family == "-6" {
			entries = append(entries, []string{"route", "", "unreachable", "default", "table", routeTable, "metric", "32760"})
		}
		if family == "-6" || split == nil {
			entries = append(entries, []string{"rule", "", "pref", vpnPref, "lookup", routeTable})
		}
		for _, entry := range entries {
			add, del := append([]string{family}, entry...), append([]string{family}, entry...)
			add[2], del[2] = "add", "del"
			if err := n.install(call(ipTool, add...), call(ipTool, del...)); err != nil {
				return err
			}
		}
	}
	if lan != nil {
		if err := n.install(lan.route("add"), lan.route("del")); err != nil {
			return err
		}
		if err := n.install(lan.rule("add"), lan.rule("del")); err != nil {
			return err
		}
	}
	if split != nil {
		add, del := split.ipRules("add"), split.ipRules("del")
		for i := range add {
			if err := n.install(add[i], del[i]); err != nil {
				return err
			}
		}
	}
	n.split = split
	n.guard = true
	return nil
}

func (n *network) configure(cfg config) error {
	if !n.guard {
		return errors.New("системная маршрутизация ещё не подготовлена")
	}
	wg := command{path: wgTool, args: []string{"setconf", Interface, "/dev/stdin"}, input: cfg.wg}
	dns := append([]string{"dns", Interface}, cfg.dns...)
	commands := []command{
		call(ipTool, "link", "set", "dev", Interface, "down"),
		call(ipTool, "-4", "addr", "flush", "dev", Interface),
		call(ipTool, "-4", "addr", "add", cfg.address, "dev", Interface),
		wg,
		call(ipTool, "link", "set", "dev", Interface, "mtu", cfg.mtu, "up"),
	}
	if n.split == nil || n.split.Default == "proxy" {
		commands = append(commands,
			call(resolveTool, dns...),
			call(resolveTool, "domain", Interface, "~."),
			call(resolveTool, "default-route", Interface, "yes"),
		)
	}
	// Reinstall after assigning the address, so the kernel selects the VPN
	// source instead of retaining the placeholder route's initial source.
	address, _, _ := strings.Cut(cfg.address, "/")
	commands = append(commands, call(ipTool, "-4", "route", "replace", "default", "dev", Interface,
		"src", address, "table", routeTable, "metric", "10"))
	for _, spec := range commands {
		if _, err := n.run(spec); err != nil {
			_, downErr := n.run(call(ipTool, "link", "set", "dev", Interface, "down"))
			return errors.Join(err, downErr)
		}
	}
	return nil
}

func (n *network) stop() error {
	n.guard = false
	n.split = nil
	for len(n.undo) > 0 {
		last := len(n.undo) - 1
		if _, err := n.run(n.undo[last]); err != nil && !missingRuleOrDevice(err) {
			return err
		}
		n.undo = n.undo[:last]
	}
	if n.owned {
		if err := n.release(); err != nil {
			return err
		}
		n.owned = false
	}
	return nil
}

// Only called with the process-wide lock held and a root-owned marker left by
// our previous instance. Ordinary EOF and signals use the in-memory undo list.
func (n *network) recover(lan *lanRoute, split *SplitConfig) error {
	mark := strconv.Itoa(socketMark)
	var stale []command
	if split != nil {
		stale = append(stale, split.ipRules("del")...)
	}
	if lan != nil {
		stale = append(stale, lan.rule("del"), lan.route("del"))
	}
	for _, family := range []string{"-6", "-4"} {
		stale = append(stale,
			call(ipTool, family, "rule", "del", "pref", vpnPref, "lookup", routeTable),
			call(ipTool, family, "rule", "del", "pref", bypassPref, "fwmark", mark, "lookup", "main"),
			call(ipTool, family, "route", "del", "unreachable", "default", "table", routeTable, "metric", "32760"),
		)
	}
	stale = append(stale, call(ipTool, "link", "delete", "dev", Interface),
		call(nftTool, "delete", "table", "inet", firewall))
	for _, spec := range stale {
		if _, err := n.run(spec); err != nil && !missingRuleOrDevice(err) {
			return err
		}
	}
	return n.release()
}

func missingRuleOrDevice(err error) bool {
	message := err.Error()
	return strings.Contains(message, "No such file or directory") ||
		strings.Contains(message, "No such process") ||
		strings.Contains(message, "Cannot find device") ||
		strings.Contains(message, "FIB table does not exist")
}
