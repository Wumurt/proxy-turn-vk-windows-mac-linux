package systemvpn

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	directAppMark    = socketMark + 1
	proxyAppMark     = socketMark + 2
	directAppPref    = "28082"
	proxyAppPref     = "28078"
	splitFirstPref   = 28100
	splitDefaultPref = "28300"
)

func (s *SplitConfig) ipRules(action string) []command {
	rules := []command{
		call(ipTool, "-4", "rule", action, "pref", directAppPref, "fwmark", strconv.Itoa(directAppMark), "lookup", "main"),
		call(ipTool, "-4", "rule", action, "pref", proxyAppPref, "fwmark", strconv.Itoa(proxyAppMark), "lookup", routeTable),
	}
	for i, entry := range s.Rules {
		args := []string{"-4", "rule", action, "pref", strconv.Itoa(splitFirstPref + i), "to", entry.Prefix.String()}
		switch entry.Policy {
		case "proxy":
			args = append(args, "lookup", routeTable)
		case "direct":
			args = append(args, "lookup", "main")
		case "block":
			args = append(args, "prohibit")
		}
		rules = append(rules, call(ipTool, args...))
	}
	if s.Default == "proxy" {
		rules = append(rules, call(ipTool, "-4", "rule", action, "pref", splitDefaultPref, "lookup", routeTable))
	}
	return rules
}

func (s *SplitConfig) firewallRules() string {
	var out strings.Builder
	rule := func(match string) {
		fmt.Fprintf(&out, "add rule inet %s output %s\n", firewall, match)
	}
	reject := "reject with icmpx type admin-prohibited"
	proxyDevice := fmt.Sprintf("oifname %q", Interface)
	// Scope-marked applications take priority over destination rules.
	rule(fmt.Sprintf("meta nfproto ipv4 meta mark %d accept", directAppMark))
	rule(fmt.Sprintf("meta nfproto ipv4 meta mark %d %s accept", proxyAppMark, proxyDevice))
	rule(fmt.Sprintf("meta mark %d %s", proxyAppMark, reject))
	for _, entry := range s.Rules {
		dst := "ip daddr " + entry.Prefix.String()
		switch entry.Policy {
		case "direct":
			rule(dst + " oifname != \"" + Interface + "\" accept")
		case "proxy":
			rule(dst + " " + proxyDevice + " accept")
		}
		rule(dst + " " + reject)
	}
	if s.Default == "direct" {
		rule("meta nfproto ipv4 oifname != \"" + Interface + "\" accept")
	} else {
		rule("meta nfproto ipv4 " + proxyDevice + " accept")
	}
	return out.String()
}

func isSplitPriority(priority string) bool {
	if priority == directAppPref || priority == proxyAppPref || priority == splitDefaultPref {
		return true
	}
	number, err := strconv.Atoi(priority)
	return err == nil && number >= splitFirstPref && number < splitFirstPref+MaxSplitRoutes
}
